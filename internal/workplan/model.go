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
type Summary struct {
	TotalTasks              int `yaml:"total_tasks" json:"total_tasks"`
	Ready                   int `yaml:"ready" json:"ready"`
	Blocked                 int `yaml:"blocked" json:"blocked"`
	Assigned                int `yaml:"assigned" json:"assigned"`
	Unassigned              int `yaml:"unassigned" json:"unassigned"`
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
