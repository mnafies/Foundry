package run

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/storage"
	"github.com/mnafies/foundry/internal/task"
	"github.com/mnafies/foundry/internal/workplan"
)

// PrepareOptions describes a run preparation request.
type PrepareOptions struct {
	Plan       string
	Agent      string
	Provider   string
	BaseBranch string
	Timeout    time.Duration
	NoWorktree bool

	// ExpectChanges and AllowNoChanges override the task-type-derived
	// default for Expectations.RepositoryChanges. At most one should be
	// set; ExpectChanges wins if both are somehow given.
	ExpectChanges  bool
	AllowNoChanges bool
}

// PrepareResult reports a completed preparation.
type PrepareResult struct {
	Run      Run      `json:"run"`
	Warnings []string `json:"warnings"`
}

// Prepare validates a task, assembles its prompt and isolated worktree, and
// records a new run in status "prepared". It never invokes a provider and
// never changes the task's own status — preparing work is not doing it.
func (s *Service) Prepare(ctx context.Context, taskRef string, opts PrepareOptions) (PrepareResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return PrepareResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return PrepareResult{}, err
	}

	t, err := s.tasks.Find(taskRef)
	if err != nil {
		return PrepareResult{}, fmt.Errorf("%w: %q", ErrTaskNotExecutable, taskRef)
	}
	if t.Status != task.StatusReady && t.Status != task.StatusAssigned {
		return PrepareResult{}, fmt.Errorf("%w: %s must be ready or assigned, not %s", ErrTaskNotExecutable, t.ID, t.Status)
	}

	allTasks, err := s.tasks.LoadAll()
	if err != nil {
		return PrepareResult{}, err
	}
	if ready, reasons := task.Readiness(t, allTasks); !ready {
		return PrepareResult{}, fmt.Errorf("%w: %s: %s", ErrDependenciesIncomplete, t.ID, strings.Join(reasons, "; "))
	}

	if active, ok, err := s.repo.ActiveForTask(t.ID); err != nil {
		return PrepareResult{}, err
	} else if ok {
		return PrepareResult{}, fmt.Errorf("%w: %s already has active run %s", ErrTaskHasActiveRun, t.ID, active.ID)
	}

	activeCount, err := s.repo.ActiveCount()
	if err != nil {
		return PrepareResult{}, err
	}
	if activeCount >= cfg.Execution.MaximumConcurrentRuns {
		return PrepareResult{}, fmt.Errorf("%w: %d of %d active runs", ErrConcurrencyLimit, activeCount, cfg.Execution.MaximumConcurrentRuns)
	}

	result := PrepareResult{Warnings: []string{}}

	agentRef, err := s.resolveAgent(t, opts.Agent)
	if err != nil {
		return PrepareResult{}, err
	}

	providerID := strings.TrimSpace(opts.Provider)
	if providerID == "" {
		providerID = agentRef.Provider
	}
	if providerID == "shell" && !cfg.Execution.AllowShellProvider {
		return PrepareResult{}, fmt.Errorf("%w: the shell provider is disabled (execution.allow_shell_provider)", ErrProviderUnavailable)
	}
	rnr, ok := s.runners.Find(providerID)
	if !ok {
		return PrepareResult{}, fmt.Errorf("%w: %q has no adapter", ErrProviderUnavailable, providerID)
	}
	capabilities, err := rnr.Inspect(ctx)
	if err != nil || !capabilities.Available {
		return PrepareResult{}, fmt.Errorf("%w: %s", ErrProviderUnavailable, providerID)
	}
	if !capabilities.SupportsNonInteractive {
		return PrepareResult{}, fmt.Errorf("%w: %s", ErrNonInteractiveUnsupported, providerID)
	}
	if !capabilities.SupportsScopedPermissions {
		return PrepareResult{}, fmt.Errorf(
			"%w: %s has no known non-interactive permission mode that allows file writes without either "+
				"prompting or disabling all permission checks; this run cannot be started safely", ErrUnsafePermissionMode, providerID)
	}
	agentRef.Provider = providerID
	agentRef.OrchAgentID = s.orchMappingFor(agentRef.ID)

	// Plan linkage (optional): only when --plan was given.
	var planID, goalID string
	if strings.TrimSpace(opts.Plan) != "" {
		planID, goalID, err = s.linkPlan(t, opts.Plan, &result.Warnings)
		if err != nil {
			return PrepareResult{}, err
		}
	} else {
		goalID = t.GoalID
	}

	baseBranch := strings.TrimSpace(opts.BaseBranch)
	if baseBranch == "" {
		baseBranch = rt.Project.Repository.DefaultBranch
	}
	if baseBranch == "" {
		baseBranch = "main"
	}

	inspector := git.NewInspector(s.exec, s.root)
	if cfg.Git.RequireCleanMainWorktree {
		clean, err := inspector.Clean(ctx)
		if err != nil {
			return PrepareResult{}, fmt.Errorf("checking the main worktree is clean: %w", err)
		}
		if !clean {
			return PrepareResult{}, fmt.Errorf("%w: the main worktree has uncommitted changes; commit or stash them first", ErrWorktreeCreationFailed)
		}
	}

	worktrees := git.NewWorktreeManager(inspector)
	if exists, err := worktrees.BranchExists(ctx, baseBranch); err == nil && !exists {
		return PrepareResult{}, fmt.Errorf("%w: base branch %q does not exist", ErrWorktreeCreationFailed, baseBranch)
	}

	baseCommit, err := inspector.HeadCommit(ctx)
	if err != nil {
		return PrepareResult{}, fmt.Errorf("resolving the base commit: %w", err)
	}

	runID := s.ids.NewID(id.PrefixRun)
	branch := fmt.Sprintf("%s/%s", cfg.Git.BranchPrefix, runID)

	if existing, err := worktrees.BranchExists(ctx, branch); err == nil && existing && !cfg.Git.AllowExistingBranch {
		return PrepareResult{}, fmt.Errorf("%w: branch %q already exists", ErrWorktreeCreationFailed, branch)
	}

	worktreePath := ""
	if !opts.NoWorktree {
		root := cfg.Git.WorktreeRoot
		if root == "" {
			root = filepath.Join(".foundry", "runs", "worktrees")
		}
		abs, err := storage.SafeJoin(s.root, filepath.Join(root, runID))
		if err != nil {
			return PrepareResult{}, fmt.Errorf("%w: %v", ErrUnsafeWorktreePath, err)
		}
		if err := worktrees.AddWorktree(ctx, abs, branch, baseBranch); err != nil {
			return PrepareResult{}, fmt.Errorf("%w: %v", ErrWorktreeCreationFailed, err)
		}
		worktreePath = s.repo.Layout().Rel(abs)
	}

	now := s.clock.Now()
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = cfg.Execution.DefaultTimeout
	}

	run := New(runID, t.ID, now)
	run.GoalID = goalID
	run.PlanID = planID
	run.Agent = agentRef
	run.Git = GitState{BaseBranch: baseBranch, Branch: branch, Worktree: worktreePath, BaseCommit: baseCommit}
	run.Execution = ExecutionState{Provider: providerID, Adapter: providerID, Timeout: timeout}

	run.Expectations = defaultExpectations(t.Type)
	switch {
	case opts.ExpectChanges:
		run.Expectations.RepositoryChanges = RepositoryChangesRequired
	case opts.AllowNoChanges:
		run.Expectations.RepositoryChanges = RepositoryChangesOptional
	}

	promptText, contextText, err := s.assemblePromptAndContext(ctx, rt, t, run, cfg)
	if err != nil {
		return PrepareResult{}, err
	}

	dir, err := s.repo.RunDir(runID)
	if err != nil {
		return PrepareResult{}, err
	}
	if err := storage.WriteText(filepath.Join(dir, PromptFile), promptText); err != nil {
		return PrepareResult{}, err
	}
	if err := storage.WriteText(filepath.Join(dir, ContextFile), contextText); err != nil {
		return PrepareResult{}, err
	}

	if err := s.repo.Save(run); err != nil {
		return PrepareResult{}, err
	}
	if err := AppendEvent(dir, Event{Time: now.UTC(), Type: "prepared", Message: "Run prepared for " + t.Title}); err != nil {
		result.Warnings = append(result.Warnings, "event not recorded: "+err.Error())
	}

	result.Run = run

	// Significant: the first controlled run ever prepared in this project.
	existingRuns, _ := s.repo.LoadAll()
	if len(existingRuns) <= 1 {
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   "First controlled execution run prepared",
			Content: fmt.Sprintf("%q was prepared for controlled execution by %s via %s.", t.Title, agentRef.Slug, providerID),
			Tags:    []string{"run", "execution"},
			Source:  memory.SourceAgent,
		})
	}

	return result, nil
}

// resolveAgent selects the agent a run will be attributed to: an explicit
// --agent override, or the task's own assignee when there is exactly the
// need for one.
func (s *Service) resolveAgent(t task.Task, agentOverride string) (AgentRef, error) {
	snapshot, ok, err := s.organizationSnapshot()
	if err != nil {
		return AgentRef{}, err
	}
	if !ok {
		return AgentRef{}, fmt.Errorf("%w: no AI organization exists yet", ErrTaskNotExecutable)
	}

	reference := strings.TrimSpace(agentOverride)
	if reference == "" {
		if len(t.Assignment.AgentIDs) == 0 {
			return AgentRef{}, fmt.Errorf("%w: %s has no assignee; pass --agent", ErrTaskNotExecutable, t.ID)
		}
		reference = t.Assignment.AgentIDs[0]
	}

	found, ok := snapshot.Roster().Find(reference)
	if !ok {
		return AgentRef{}, fmt.Errorf("%w: agent %q not found", ErrTaskNotExecutable, reference)
	}
	if !found.Employed() {
		return AgentRef{}, fmt.Errorf("%w: agent %q is %s", ErrTaskNotExecutable, reference, found.Status)
	}
	return AgentRef{ID: found.ID, Slug: found.Slug, Provider: string(found.Provider)}, nil
}

// linkPlan validates --plan and returns the plan and goal IDs a run should
// record. A plan is never required by default; when one is given, it must
// be current (not stale) and must actually contain the task.
func (s *Service) linkPlan(t task.Task, planRef string, warnings *[]string) (planID, goalID string, err error) {
	planSvc := workplan.NewService(s.root, workplan.Options{Clock: s.clock, IDs: s.ids})
	p, err := planSvc.Show(planRef)
	if err != nil {
		return "", "", fmt.Errorf("%w: plan %q: %v", ErrStale, planRef, err)
	}

	stale, err := planSvc.Stale(p)
	if err == nil && stale {
		return "", "", fmt.Errorf("%w: plan %s is stale; run \"foundry plan create\" again", ErrStale, p.ID)
	}

	found := false
	for _, wave := range p.Waves {
		for _, wt := range wave.Tasks {
			if wt.TaskID == t.ID {
				found = true
			}
		}
	}
	if !found {
		*warnings = append(*warnings, fmt.Sprintf("task %s is not part of plan %s", t.ID, p.ID))
	}
	return p.ID, p.GoalID, nil
}
