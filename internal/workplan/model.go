// Package workplan turns a goal's tasks into a deterministic execution
// order: which tasks can run now, which must wait on others, and what stands
// in the way.
//
// A plan is a read-only snapshot taken at creation time. It never mutates a
// task, never invokes a provider, and never touches ORCH — it only reads the
// goal, task and (optionally) ORCH mapping state that already exists and
// renders a proposed order over it.
package workplan

import (
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// Status is a plan's lifecycle state.
type Status string

// Plan statuses.
const (
	StatusReady   Status = "ready"
	StatusInvalid Status = "invalid"
)

// Strategy selects how tasks are ordered within what the dependency graph
// allows.
type Strategy string

// Supported strategies. Dependencies are mandatory under all three; they
// differ only in how they order tasks the dependency graph leaves free.
const (
	StrategyDependencyFirst Strategy = "dependency-first"
	StrategyPriorityFirst   Strategy = "priority-first"
	StrategyBalanced        Strategy = "balanced"
)

// Strategies lists every supported strategy.
func Strategies() []Strategy {
	return []Strategy{StrategyDependencyFirst, StrategyPriorityFirst, StrategyBalanced}
}

// Source records the fingerprints a plan was built from, so staleness can be
// detected without re-running the whole planner.
type Source struct {
	GoalFingerprint         string `yaml:"goal_fingerprint" json:"goal_fingerprint"`
	TaskFingerprint         string `yaml:"task_fingerprint" json:"task_fingerprint"`
	OrganizationFingerprint string `yaml:"organization_fingerprint" json:"organization_fingerprint"`
	OrchMappingFingerprint  string `yaml:"orch_mapping_fingerprint" json:"orch_mapping_fingerprint"`
}

// Summary counts the tasks a plan covers.
//
// Assigned and Unassigned count tasks — a task with two assignees still
// counts once toward Assigned, never once per assignee. TaskAgentAssignments
// is the distinct relationship count (the sum of assignees across every
// task), which is only useful once multi-assignee tasks exist; it is never
// added to Assigned; the two answer different questions ("how many tasks
// have someone on them" vs "how many task-agent pairs exist"). Reviewers,
// wave membership and ORCH mappings are never counted as assignments here —
// only Task.Assignment.AgentIDs is.
//
// This struct is decoded from existing schema version 1 plan files exactly
// as before: every field already present keeps its name and YAML/JSON key,
// so an old plan on disk remains fully readable. TaskAgentAssignments is
// additive — an old file simply decodes it as zero, which is a correct
// literal absence of the field, not a wrong count of a field that does
// exist.
type Summary struct {
	TotalTasks int `yaml:"total_tasks" json:"total_tasks"`
	Ready      int `yaml:"ready" json:"ready"`
	Blocked    int `yaml:"blocked" json:"blocked"`

	// Assigned is the number of tasks with at least one assignee — not the
	// number of assignment relationships. See TaskAgentAssignments for that.
	Assigned   int `yaml:"assigned" json:"assigned"`
	Unassigned int `yaml:"unassigned" json:"unassigned"`

	// TaskAgentAssignments is the total count of (task, agent) assignment
	// relationships — equal to Assigned when every assigned task has exactly
	// one assignee, and greater than Assigned only once a task has more than
	// one. Exposed for JSON consumers that need it; the terminal renderer
	// deliberately shows only Assigned, per the documented "Assigned means
	// tasks, not relationships" semantics.
	TaskAgentAssignments int `yaml:"task_agent_assignments,omitempty" json:"task_agent_assignments,omitempty"`

	ReviewTasks             int `yaml:"review_tasks" json:"review_tasks"`
	EstimatedParallelGroups int `yaml:"estimated_parallel_groups" json:"estimated_parallel_groups"`
}

// WaveTask is one task's place within a wave.
type WaveTask struct {
	TaskID         string   `yaml:"task_id" json:"task_id"`
	Title          string   `yaml:"title" json:"title"`
	AssignedAgents []string `yaml:"assigned_agents,omitempty" json:"assigned_agents,omitempty"`
	Provider       string   `yaml:"provider,omitempty" json:"provider,omitempty"`
	Reason         string   `yaml:"reason" json:"reason"`
}

// Wave is one round of tasks that can run together.
type Wave struct {
	Number int        `yaml:"number" json:"number"`
	Tasks  []WaveTask `yaml:"tasks" json:"tasks"`
}

// Plan is an execution plan — the contents of a single file under
// .foundry/work/plans/.
type Plan struct {
	Version int `yaml:"version" json:"version"`

	ID     string `yaml:"id" json:"id"`
	Name   string `yaml:"name" json:"name"`
	GoalID string `yaml:"goal_id" json:"goal_id"`

	Status   Status   `yaml:"status" json:"status"`
	Strategy Strategy `yaml:"strategy" json:"strategy"`

	CreatedAt time.Time `yaml:"created_at" json:"created_at"`
	UpdatedAt time.Time `yaml:"updated_at" json:"updated_at"`

	Source  Source  `yaml:"source" json:"source"`
	Summary Summary `yaml:"summary" json:"summary"`
	Waves   []Wave  `yaml:"waves" json:"waves"`

	Warnings  []string `yaml:"warnings" json:"warnings"`
	Conflicts []string `yaml:"conflicts" json:"conflicts"`
}

// Ready reports whether a plan has no conflicts.
func (p Plan) Ready() bool { return len(p.Conflicts) == 0 }

// New builds an empty plan shell at the current schema version.
func New(id, name, goalID string, strategy Strategy, now time.Time) Plan {
	return Plan{
		Version:   schema.Version,
		ID:        id,
		Name:      name,
		GoalID:    goalID,
		Strategy:  strategy,
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
		Warnings:  []string{},
		Conflicts: []string{},
	}
}

// ParseStrategy validates a strategy value.
func ParseStrategy(value string) (Strategy, error) {
	for _, s := range Strategies() {
		if Strategy(value) == s {
			return s, nil
		}
	}
	return "", ErrUnsupportedStrategy
}
