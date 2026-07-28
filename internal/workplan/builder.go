package workplan

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/orchsync"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/task"
	"github.com/mnafies/foundry/internal/work"
)

// Service is the planning application layer.
type Service struct {
	root  string
	plans *Repository
	goals *goal.Repository
	tasks *task.Repository
	clock clock.Clock
	ids   id.Generator
}

// Options injects everything the service depends on.
type Options struct {
	Clock clock.Clock
	IDs   id.Generator
}

// NewService builds the service for a project root.
func NewService(root string, opts Options) *Service {
	return &Service{
		root:  root,
		plans: NewRepository(root),
		goals: goal.NewRepository(root),
		tasks: task.NewRepository(root),
		clock: clock.Or(opts.Clock),
		ids:   id.Or(opts.IDs),
	}
}

// Repository exposes the plan repository, for callers that need paths.
func (s *Service) Repository() *Repository { return s.plans }

// CreateOptions describes a plan request.
type CreateOptions struct {
	Goal              string
	Name              string
	Strategy          string
	IncludeUnassigned *bool
	IncludeBlocked    *bool
	RequireOrch       bool
}

// Create builds and persists a new execution plan for a goal.
func (s *Service) Create(ctx context.Context, opts CreateOptions) (Plan, error) {
	cfg, err := s.plans.Ensure()
	if err != nil {
		return Plan{}, err
	}

	g, err := s.goals.Find(opts.Goal)
	if err != nil {
		return Plan{}, err
	}

	strategyValue := strings.TrimSpace(opts.Strategy)
	if strategyValue == "" {
		strategyValue = cfg.Planning.DefaultStrategy
	}
	strategy, err := ParseStrategy(strategyValue)
	if err != nil {
		return Plan{}, err
	}

	includeUnassigned := cfg.Planning.IncludeUnassigned
	if opts.IncludeUnassigned != nil {
		includeUnassigned = *opts.IncludeUnassigned
	}
	includeBlocked := cfg.Planning.IncludeBlocked
	if opts.IncludeBlocked != nil {
		includeBlocked = *opts.IncludeBlocked
	}

	allTasks, err := s.tasks.LoadAll()
	if err != nil {
		return Plan{}, err
	}
	goalTasks, err := s.tasks.ByGoal(g.ID)
	if err != nil {
		return Plan{}, err
	}

	var orgSnapshot organization.Snapshot
	orgInitialized := false
	if cfg.Planning.RequireValidOrganization || true {
		orgService := organization.NewService(s.root, organization.Options{})
		if ok, _ := orgService.Initialized(); ok {
			if snap, err := orgService.Load(); err == nil {
				orgSnapshot = snap
				orgInitialized = true
			}
		}
	}

	var mappings orchsync.Mappings
	orchInitialized := false
	orchService := orchsync.NewService(s.root, orchsync.Options{})
	if ok, _ := orchService.Repository().Initialized(); ok {
		if loaded, err := orchService.Repository().LoadMappings(); err == nil {
			mappings = loaded
			orchInitialized = true
		}
	}

	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = g.Title + " Execution Plan"
	}

	now := s.clock.Now()
	p := New(s.ids.NewID(id.PrefixPlan), name, g.ID, strategy, now)
	p.Source = Source{
		GoalFingerprint:         goalFingerprint(g),
		TaskFingerprint:         taskFingerprint(goalTasks),
		OrganizationFingerprint: organizationFingerprint(orgSnapshot.Agents),
		OrchMappingFingerprint:  orchMappingFingerprint(mappings),
	}

	scope := make([]task.Task, 0, len(goalTasks))
	for _, t := range goalTasks {
		switch t.Status {
		case task.StatusCompleted, task.StatusCancelled, task.StatusArchived:
			continue
		case task.StatusBlocked:
			if !includeBlocked {
				continue
			}
		}
		if len(t.Assignment.AgentIDs) == 0 && !includeUnassigned {
			continue
		}
		scope = append(scope, t)
	}

	b := &build{
		service:         s,
		plan:            &p,
		scope:           scope,
		allTasks:        allTasks,
		org:             orgSnapshot,
		orgInitialized:  orgInitialized,
		mappings:        mappings,
		orchInitialized: orchInitialized,
		requireOrch:     opts.RequireOrch,
		cfg:             cfg,
	}
	b.run()

	p.Summary = summarize(scope)
	if len(p.Conflicts) > 0 {
		p.Status = StatusInvalid
	} else {
		p.Status = StatusReady
	}

	if err := s.plans.Save(p); err != nil {
		return Plan{}, err
	}
	return p, nil
}

// summarize counts each task exactly once, on two independent axes: its
// lifecycle status (Ready/Blocked) and whether it has an assignee at all
// (Assigned/Unassigned, and the relationship count TaskAgentAssignments).
// Assigned is derived from Task.Assignment.AgentIDs directly — never from
// status — so it means what the documented semantics promise ("a task with
// at least one assignee"), regardless of which status an assigned task
// happens to be in. A reviewer, a wave placement, or an ORCH mapping is
// never counted here: only an actual assignee is an assignment.
func summarize(scope []task.Task) Summary {
	summary := Summary{TotalTasks: len(scope)}
	for _, t := range scope {
		switch t.Status {
		case task.StatusReady:
			summary.Ready++
		case task.StatusBlocked:
			summary.Blocked++
		}

		if len(t.Assignment.AgentIDs) > 0 {
			summary.Assigned++
			summary.TaskAgentAssignments += len(t.Assignment.AgentIDs)
		} else {
			summary.Unassigned++
		}

		if t.Review.Required {
			summary.ReviewTasks++
		}
	}
	return summary
}

// build carries the working state of one Create call.
type build struct {
	service         *Service
	plan            *Plan
	scope           []task.Task
	allTasks        []task.Task
	org             organization.Snapshot
	orgInitialized  bool
	mappings        orchsync.Mappings
	orchInitialized bool
	requireOrch     bool
	cfg             work.Config
}

func (b *build) conflict(format string, args ...any) {
	b.plan.Conflicts = append(b.plan.Conflicts, fmt.Sprintf(format, args...))
}

func (b *build) warn(format string, args ...any) {
	b.plan.Warnings = append(b.plan.Warnings, fmt.Sprintf(format, args...))
}

func (b *build) run() {
	scopeIDs := make(map[string]bool, len(b.scope))
	for _, t := range b.scope {
		scopeIDs[t.ID] = true
	}
	byID := make(map[string]task.Task, len(b.allTasks))
	for _, t := range b.allTasks {
		byID[t.ID] = t
	}

	// Missing dependency references, anywhere in the whole store.
	for _, t := range b.scope {
		for _, dep := range t.Dependencies.Requires {
			if _, ok := byID[dep]; !ok {
				b.conflict("%s requires unknown task %s", t.Title, dep)
			}
		}
	}

	// Cycle detection, restricted to the scoped subgraph.
	if cycle := task.DetectCycle(b.scope); cycle != "" {
		b.conflict("dependency cycle: %s", cycle)
	}

	b.checkAssignmentsAndReview(byID)
	b.checkCapacity()
	if b.requireOrch {
		b.checkOrch()
	}
	b.checkTimeframe()

	if len(b.plan.Conflicts) == 0 {
		b.plan.Waves = computeWaves(b.scope, byID, b.plan.Strategy, b.org)
	}
}

func (b *build) checkAssignmentsAndReview(byID map[string]task.Task) {
	for _, t := range b.scope {
		for _, agentID := range t.Assignment.AgentIDs {
			if !b.orgInitialized {
				b.conflict("%s is assigned to %s, but no organization exists", t.Title, agentID)
				continue
			}
			a, ok := b.org.Roster().ByID(agentID)
			if !ok || !a.Employed() {
				b.conflict("%s is assigned to an invalid agent %s", t.Title, agentID)
				continue
			}
			if recommended := task.RecommendedRole(t.Type); recommended != "" && a.Role != recommended {
				b.warn("%s (%s) usually suits %s better than %s", recommended, t.Type, t.Title, a.Role)
			}
		}
		if t.Review.Required && t.Review.ReviewerAgentID == "" {
			b.conflict("%s requires review but has no reviewer assigned", t.Title)
		}
		if t.Review.ReviewerAgentID != "" && len(t.Assignment.AgentIDs) == 1 && t.Assignment.AgentIDs[0] == t.Review.ReviewerAgentID {
			b.conflict("%s's reviewer is also its only implementer", t.Title)
		}
		if t.Execution.ProviderPreference != "" {
			if _, err := agent.ParseProvider(t.Execution.ProviderPreference); err != nil {
				b.conflict("%s specifies an unsupported provider %q", t.Title, t.Execution.ProviderPreference)
			}
		}
		if t.Department != "" && b.orgInitialized {
			if !departmentHasActiveAgent(b.org, t.Department) {
				b.warn("%s department has no active agent for %s", t.Department, t.Title)
			}
		}
	}
}

func departmentHasActiveAgent(snapshot organization.Snapshot, department string) bool {
	for _, a := range snapshot.Agents {
		if a.Department == department && a.Status == agent.StatusActive {
			return true
		}
	}
	return false
}

func (b *build) checkCapacity() {
	counts := make(map[string]int)
	for _, t := range b.scope {
		if !t.Status.Active() {
			continue
		}
		for _, a := range t.Assignment.AgentIDs {
			counts[a]++
		}
	}
	limit := b.cfg.Limits.MaximumActiveTasksPerAgent
	if limit <= 0 {
		limit = 3
	}
	for agentID, count := range counts {
		if count > limit {
			name := agentID
			if b.orgInitialized {
				if a, ok := b.org.Roster().ByID(agentID); ok {
					name = a.Name
				}
			}
			b.conflict("%s would carry %d tasks from this plan, over the configured limit of %d", name, count, limit)
		}
	}
}

func (b *build) checkOrch() {
	if !b.orchInitialized {
		b.conflict("ORCH mapping is required but ORCH is not integrated with this project")
		return
	}
	for _, t := range b.scope {
		for _, agentID := range t.Assignment.AgentIDs {
			if _, ok := b.mappings.AgentFor(agentID); !ok {
				b.conflict("%s's assignee %s has no ORCH mapping", t.Title, agentID)
			}
		}
	}
}

func (b *build) checkTimeframe() {
	goalRecord, err := b.service.goals.Load(b.plan.GoalID)
	if err != nil {
		return
	}
	if goalRecord.Timeframe.TargetDate == nil {
		return
	}
	if goalRecord.Timeframe.TargetDate.Before(time.Now().UTC()) && len(b.scope) > 0 {
		b.warn("goal target date %s has passed with %d task(s) still in this plan",
			goalRecord.Timeframe.TargetDate.Format("2006-01-02"), len(b.scope))
	}
}

// computeWaves assigns each scoped task to a wave number: one more than the
// greatest wave among its in-scope dependencies, or wave 1 if none. Ordering
// within a wave follows the requested strategy.
func computeWaves(scope []task.Task, byID map[string]task.Task, strategy Strategy, org organization.Snapshot) []Wave {
	scopeIDs := make(map[string]bool, len(scope))
	for _, t := range scope {
		scopeIDs[t.ID] = true
	}

	waveOf := make(map[string]int, len(scope))
	var resolve func(id string) int
	resolve = func(taskID string) int {
		if w, ok := waveOf[taskID]; ok {
			return w
		}
		t, ok := byID[taskID]
		if !ok {
			return 0
		}
		max := 0
		for _, dep := range t.Dependencies.Requires {
			if !scopeIDs[dep] {
				continue
			}
			if w := resolve(dep); w > max {
				max = w
			}
		}
		w := max + 1
		waveOf[taskID] = w
		return w
	}
	for _, t := range scope {
		resolve(t.ID)
	}

	grouped := make(map[int][]task.Task)
	maxWave := 0
	for _, t := range scope {
		w := waveOf[t.ID]
		grouped[w] = append(grouped[w], t)
		if w > maxWave {
			maxWave = w
		}
	}

	waves := make([]Wave, 0, maxWave)
	agentLoad := make(map[string]int)
	for n := 1; n <= maxWave; n++ {
		tasks := grouped[n]
		orderTasks(tasks, strategy, agentLoad)

		wave := Wave{Number: n}
		for _, t := range tasks {
			for _, a := range t.Assignment.AgentIDs {
				agentLoad[a]++
			}
			reason := "No incomplete dependencies"
			if len(t.Dependencies.Requires) > 0 {
				reason = fmt.Sprintf("Depends on wave %d", n-1)
			}
			provider := t.Execution.ProviderPreference
			wave.Tasks = append(wave.Tasks, WaveTask{
				TaskID: t.ID, Title: t.Title, AssignedAgents: t.Assignment.AgentIDs,
				Provider: provider, Reason: reason,
			})
		}
		waves = append(waves, wave)
	}
	return waves
}

func orderTasks(tasks []task.Task, strategy Strategy, agentLoad map[string]int) {
	switch strategy {
	case StrategyPriorityFirst:
		sort.SliceStable(tasks, func(i, j int) bool {
			if planPriorityRank(tasks[i].Priority) != planPriorityRank(tasks[j].Priority) {
				return planPriorityRank(tasks[i].Priority) < planPriorityRank(tasks[j].Priority)
			}
			return tasks[i].Title < tasks[j].Title
		})
	case StrategyBalanced:
		sort.SliceStable(tasks, func(i, j int) bool {
			li, lj := loadFor(tasks[i], agentLoad), loadFor(tasks[j], agentLoad)
			if li != lj {
				return li < lj
			}
			if planPriorityRank(tasks[i].Priority) != planPriorityRank(tasks[j].Priority) {
				return planPriorityRank(tasks[i].Priority) < planPriorityRank(tasks[j].Priority)
			}
			return tasks[i].Title < tasks[j].Title
		})
	default: // dependency-first
		sort.SliceStable(tasks, func(i, j int) bool {
			return tasks[i].Title < tasks[j].Title
		})
	}
}

func loadFor(t task.Task, agentLoad map[string]int) int {
	max := 0
	for _, a := range t.Assignment.AgentIDs {
		if agentLoad[a] > max {
			max = agentLoad[a]
		}
	}
	return max
}

func planPriorityRank(p task.Priority) int {
	switch p {
	case task.PriorityCritical:
		return 0
	case task.PriorityHigh:
		return 1
	case task.PriorityMedium:
		return 2
	case task.PriorityLow:
		return 3
	default:
		return 4
	}
}

// runtimeFor exposes the underlying runtime, for callers needing project
// metadata (e.g. export).
func (s *Service) runtimeFor() (*runtime.Runtime, error) {
	return runtime.Open(s.root, runtime.LoadOptions{Clock: s.clock, IDs: s.ids})
}
