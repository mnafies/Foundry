package task

import (
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/work"
)

// Options injects everything the service depends on.
type Options struct {
	Clock clock.Clock
	IDs   id.Generator
}

// Service is the task application layer.
type Service struct {
	root  string
	repo  *Repository
	goals *goal.Repository
	clock clock.Clock
	ids   id.Generator

	loadedRT *runtime.Runtime
}

// NewService builds the service for a project root.
func NewService(root string, opts Options) *Service {
	return &Service{
		root:  root,
		repo:  NewRepository(root),
		goals: goal.NewRepository(root),
		clock: clock.Or(opts.Clock),
		ids:   id.Or(opts.IDs),
	}
}

// Repository exposes the underlying repository, for callers that need paths.
func (s *Service) Repository() *Repository { return s.repo }

// Initialized reports whether this project has work management set up.
func (s *Service) Initialized() (bool, error) { return s.repo.Initialized() }

func (s *Service) runtime() (*runtime.Runtime, error) {
	if s.loadedRT != nil {
		return s.loadedRT, nil
	}
	rt, err := runtime.Open(s.root, runtime.LoadOptions{Clock: s.clock, IDs: s.ids})
	if err != nil {
		return nil, err
	}
	s.loadedRT = rt
	return rt, nil
}

// organizationSnapshot loads the project's organization, when one exists.
func (s *Service) organizationSnapshot() (organization.Snapshot, bool, error) {
	svc := organization.NewService(s.root, organization.Options{})
	initialized, err := svc.Initialized()
	if err != nil || !initialized {
		return organization.Snapshot{}, false, err
	}
	snapshot, err := svc.Load()
	if err != nil {
		return organization.Snapshot{}, false, err
	}
	return snapshot, true, nil
}

// resolveAgent validates an agent reference against the organization.
func (s *Service) resolveAgent(reference string) (agent.Agent, error) {
	snapshot, ok, err := s.organizationSnapshot()
	if err != nil {
		return agent.Agent{}, err
	}
	if !ok {
		return agent.Agent{}, fmt.Errorf("%w: %q — no AI organization exists yet", ErrAgentUnavailable, reference)
	}
	found, ok := snapshot.Roster().Find(reference)
	if !ok {
		return agent.Agent{}, fmt.Errorf("%w: %q", ErrAgentUnavailable, reference)
	}
	if !found.Employed() || found.Status != agent.StatusActive {
		return agent.Agent{}, fmt.Errorf("%w: %q is %s", ErrAgentUnavailable, reference, found.Status)
	}
	return found, nil
}

// CreateOptions describes a new task.
type CreateOptions struct {
	Title              string
	Slug               string
	Goal               string
	Description        string
	Type               string
	Status             string
	Priority           string
	Department         string
	Assignees          []string
	DependsOn          []string
	AcceptanceCriteria []string
	Reviewer           string
	NoReview           bool
	Complexity         string
	Risk               string
	Provider           string
	Parallelizable     bool
	Labels             []string
}

// CreateResult reports a completed task creation.
type CreateResult struct {
	Task     Task     `json:"task"`
	File     string   `json:"file"`
	Warnings []string `json:"warnings"`
}

// Create adds a new task.
func (s *Service) Create(opts CreateOptions) (CreateResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return CreateResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return CreateResult{}, err
	}

	title := strings.TrimSpace(opts.Title)
	if title == "" {
		return CreateResult{}, fmt.Errorf("%w: title is required", ErrInvalidTask)
	}

	taskType := strings.TrimSpace(opts.Type)
	if taskType == "" {
		taskType = cfg.Defaults.TaskType
	}
	parsedType, err := ParseType(taskType)
	if err != nil {
		return CreateResult{}, err
	}

	slug := strings.TrimSpace(opts.Slug)
	if slug == "" {
		slug = Slugify(title)
	}
	if !ValidSlug(slug) {
		return CreateResult{}, fmt.Errorf("%w: slug %q may contain only lowercase letters, digits and hyphens",
			ErrInvalidTask, slug)
	}
	taken, err := s.repo.SlugTaken(slug, "")
	if err != nil {
		return CreateResult{}, err
	}
	if taken {
		return CreateResult{}, fmt.Errorf("%w: %q is already used by an active task; pass --slug", ErrDuplicateSlug, slug)
	}

	tasks, err := s.repo.LoadAll()
	if err != nil {
		return CreateResult{}, err
	}
	if len(tasks) >= cfg.Limits.MaximumTasks {
		return CreateResult{}, fmt.Errorf("%w: %d of %d tasks", ErrCapacityReached, len(tasks), cfg.Limits.MaximumTasks)
	}
	if len(tasks) >= work.HardCapTasks {
		return CreateResult{}, fmt.Errorf("%w: %d tasks already recorded (hard cap %d)", ErrCapacityReached, len(tasks), work.HardCapTasks)
	}

	now := s.clock.Now()
	t := New(s.ids.NewID(id.PrefixTask), slug, title, parsedType, now)
	t.Description = strings.TrimSpace(opts.Description)

	priority := strings.TrimSpace(opts.Priority)
	if priority == "" {
		priority = "medium"
	}
	parsedPriority, err := ParsePriority(priority)
	if err != nil {
		return CreateResult{}, err
	}
	t.Priority = parsedPriority

	result := CreateResult{Warnings: []string{}}

	if reference := strings.TrimSpace(opts.Goal); reference != "" {
		g, err := s.goals.Find(reference)
		if err != nil {
			return CreateResult{}, fmt.Errorf("%w: %q", ErrGoalNotFound, reference)
		}
		t.GoalID = g.ID
	}

	if dept := strings.TrimSpace(opts.Department); dept != "" {
		snapshot, ok, err := s.organizationSnapshot()
		if err != nil {
			return CreateResult{}, err
		}
		if !ok {
			return CreateResult{}, fmt.Errorf("%w: department %q — no AI organization exists yet", department.ErrNotFound, dept)
		}
		if _, ok := snapshot.Departments.BySlug(dept); !ok {
			return CreateResult{}, fmt.Errorf("%w: %q", department.ErrNotFound, dept)
		}
		t.Department = dept
	}

	if reference := strings.TrimSpace(opts.Reviewer); reference != "" {
		reviewer, err := s.resolveAgent(reference)
		if err != nil {
			return CreateResult{}, fmt.Errorf("%w: %w", ErrReviewerRequired, err)
		}
		if warning := s.reviewerEligibilityWarning(reviewer); warning != "" {
			result.Warnings = append(result.Warnings, warning)
		}
		t.Review.ReviewerAgentID = reviewer.ID
		t.Review.Required = true
		t.Review.Status = ReviewNone
	}
	if opts.NoReview {
		t.Review.Required = false
	} else if t.Review.ReviewerAgentID == "" {
		t.Review.Required = cfg.Defaults.RequireReviewForCompletion
	}

	for _, reference := range opts.Assignees {
		reference = strings.TrimSpace(reference)
		if reference == "" {
			continue
		}
		assignee, err := s.resolveAgent(reference)
		if err != nil {
			return CreateResult{}, err
		}
		if t.HasAssignee(assignee.ID) {
			continue
		}
		if len(t.Assignment.AgentIDs) >= cfg.Limits.MaximumAssigneesPerTask {
			return CreateResult{}, fmt.Errorf("%w: maximum of %d assignees", ErrInvalidTask, cfg.Limits.MaximumAssigneesPerTask)
		}
		t.Assignment.AgentIDs = append(t.Assignment.AgentIDs, assignee.ID)
	}
	if len(t.Assignment.AgentIDs) > 0 {
		assignedAt := now.UTC()
		t.Assignment.AssignedAt = &assignedAt
	}

	for _, reference := range opts.DependsOn {
		reference = strings.TrimSpace(reference)
		if reference == "" {
			continue
		}
		dep, err := s.repo.Find(reference)
		if err != nil {
			return CreateResult{}, fmt.Errorf("%w: %q", ErrDependencyNotFound, reference)
		}
		if !t.HasDependency(dep.ID) {
			t.Dependencies.Requires = append(t.Dependencies.Requires, dep.ID)
		}
	}
	if len(t.Dependencies.Requires) > cfg.Limits.MaximumDependenciesPerTask {
		return CreateResult{}, fmt.Errorf("%w: %d of %d dependencies", ErrInvalidTask,
			len(t.Dependencies.Requires), cfg.Limits.MaximumDependenciesPerTask)
	}

	t.AcceptanceCriteria = Merge(nil, opts.AcceptanceCriteria)
	if cfg.Defaults.RequireAcceptanceCriteria && len(t.AcceptanceCriteria) == 0 &&
		t.Type != TypeResearch {
		result.Warnings = append(result.Warnings, "no acceptance criteria recorded; policy requires them before completion")
	}
	t.Labels = Merge(nil, opts.Labels)

	if complexity := strings.TrimSpace(opts.Complexity); complexity != "" {
		parsed, err := ParseComplexity(complexity)
		if err != nil {
			return CreateResult{}, err
		}
		t.Execution.EstimatedComplexity = parsed
	}
	if risk := strings.TrimSpace(opts.Risk); risk != "" {
		parsed, err := ParseRisk(risk)
		if err != nil {
			return CreateResult{}, err
		}
		t.Execution.Risk = parsed
	}
	if provider := strings.TrimSpace(opts.Provider); provider != "" {
		if _, err := agent.ParseProvider(provider); err != nil {
			return CreateResult{}, err
		}
		t.Execution.ProviderPreference = provider
	}
	t.Execution.Parallelizable = opts.Parallelizable

	if recommended := RecommendedRole(t.Type); recommended != "" {
		for _, agentID := range t.Assignment.AgentIDs {
			if a, ok := lookupAgent(s, agentID); ok && a.Role != recommended {
				result.Warnings = append(result.Warnings,
					fmt.Sprintf("%s is a %s task; %s usually suits it better than %s", t.Title, t.Type, recommended, a.Role))
			}
		}
	}

	status := strings.TrimSpace(opts.Status)
	switch {
	case status != "":
		parsedStatus, err := ParseStatus(status)
		if err != nil {
			return CreateResult{}, err
		}
		t.Status = parsedStatus
	case len(t.Assignment.AgentIDs) > 0:
		t.Status = StatusAssigned
	default:
		t.Status = StatusReady
	}

	if err := Validate(t); err != nil {
		return CreateResult{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return CreateResult{}, err
	}

	result.Task = t
	result.File = s.repo.File(t)

	if t.Priority == PriorityCritical || t.Priority == PriorityHigh {
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   fmt.Sprintf("%s task created", t.Title),
			Content: fmt.Sprintf("%q was recorded as a %s-priority %s task.", t.Title, t.Priority, t.Type),
			Tags:    []string{"task", string(t.Type)},
			Source:  memory.SourceAgent,
		})
	}
	return result, nil
}

// reviewerEligibilityWarning reports a non-fatal concern about a reviewer
// choice: a role not marked review-capable in the catalog. Actual rejection
// (sole implementer reviewing their own work) is enforced at review request
// time, where the implementer roster is known.
func (s *Service) reviewerEligibilityWarning(reviewer agent.Agent) string {
	snapshot, ok, err := s.organizationSnapshot()
	if err != nil || !ok {
		return ""
	}
	position, ok := snapshot.Roles.Find(reviewer.Role)
	if ok && !position.ReviewRole {
		return fmt.Sprintf("%s holds a %s role, which is not marked review-capable", reviewer.Name, reviewer.Role)
	}
	return ""
}

func lookupAgent(s *Service, agentID string) (agent.Agent, bool) {
	snapshot, ok, err := s.organizationSnapshot()
	if err != nil || !ok {
		return agent.Agent{}, false
	}
	return snapshot.Roster().ByID(agentID)
}

// remember writes a durable memory entry, warning rather than failing on
// error.
func (s *Service) remember(rt *runtime.Runtime, warnings *[]string, category memory.Category, input memory.Input) {
	if rt == nil || rt.Memory == nil {
		return
	}
	if _, err := rt.Memory.Add(category, input); err != nil && warnings != nil {
		*warnings = append(*warnings, "memory entry not recorded: "+err.Error())
	}
}
