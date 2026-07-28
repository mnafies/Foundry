// Package work owns the shared plumbing goals, tasks and execution plans all
// sit on: where their files live under .foundry/work/, and the policy
// defaults and limits every one of them is checked against.
//
// It intentionally knows nothing about goals, tasks or plans themselves —
// those are internal/goal, internal/task and internal/workplan. This package
// is infrastructure, not a fourth domain.
package work

import "github.com/mnafies/foundry/internal/schema"

// Config is .foundry/work/config.yaml.
type Config struct {
	Version    int              `yaml:"version" json:"version"`
	Defaults   Defaults         `yaml:"defaults" json:"defaults"`
	Limits     Limits           `yaml:"limits" json:"limits"`
	Planning   PlanningConfig   `yaml:"planning" json:"planning"`
	Completion CompletionConfig `yaml:"completion" json:"completion"`
}

// Defaults are applied when a goal or task does not specify a value.
type Defaults struct {
	Priority                   string `yaml:"priority" json:"priority"`
	TaskType                   string `yaml:"task_type" json:"task_type"`
	RequireAcceptanceCriteria  bool   `yaml:"require_acceptance_criteria" json:"require_acceptance_criteria"`
	RequireAgentForStart       bool   `yaml:"require_agent_for_start" json:"require_agent_for_start"`
	RequireReviewForCompletion bool   `yaml:"require_review_for_completion" json:"require_review_for_completion"`
}

// Limits bound how much a project can hold, so a runaway agent or a hand-edit
// cannot turn work management into an unbounded log.
type Limits struct {
	MaximumOpenGoals           int `yaml:"maximum_open_goals" json:"maximum_open_goals"`
	MaximumTasks               int `yaml:"maximum_tasks" json:"maximum_tasks"`
	MaximumDependenciesPerTask int `yaml:"maximum_dependencies_per_task" json:"maximum_dependencies_per_task"`
	MaximumAssigneesPerTask    int `yaml:"maximum_assignees_per_task" json:"maximum_assignees_per_task"`
	MaximumActiveTasksPerAgent int `yaml:"maximum_active_tasks_per_agent" json:"maximum_active_tasks_per_agent"`
}

// PlanningConfig controls how "foundry plan create" behaves by default.
type PlanningConfig struct {
	DefaultStrategy          string `yaml:"default_strategy" json:"default_strategy"`
	IncludeUnassigned        bool   `yaml:"include_unassigned" json:"include_unassigned"`
	IncludeBlocked           bool   `yaml:"include_blocked" json:"include_blocked"`
	RequireValidOrganization bool   `yaml:"require_valid_organization" json:"require_valid_organization"`
	RequireValidOrchMapping  bool   `yaml:"require_valid_orch_mapping" json:"require_valid_orch_mapping"`
}

// CompletionConfig controls what "foundry task complete" enforces.
type CompletionConfig struct {
	RequireAllAcceptanceCriteria              bool `yaml:"require_all_acceptance_criteria" json:"require_all_acceptance_criteria"`
	RequireReviewTaskWhenPolicyRequiresReview bool `yaml:"require_review_task_when_policy_requires_review" json:"require_review_task_when_policy_requires_review"`
}

// Hard caps no project configuration may exceed, regardless of what an
// operator or a hand-edited config.yaml requests.
const (
	HardCapDependenciesPerTask = 500
	HardCapAssigneesPerTask    = 20
	HardCapGoals               = 1000
	HardCapTasks               = 50000
	HardCapPlans               = 10000
)

// DefaultConfig is the configuration a freshly initialized project starts
// with.
func DefaultConfig() Config {
	return Config{
		Version: schema.Version,
		Defaults: Defaults{
			Priority:                   "medium",
			TaskType:                   "feature",
			RequireAcceptanceCriteria:  true,
			RequireAgentForStart:       true,
			RequireReviewForCompletion: true,
		},
		Limits: Limits{
			MaximumOpenGoals:           100,
			MaximumTasks:               5000,
			MaximumDependenciesPerTask: 100,
			MaximumAssigneesPerTask:    5,
			MaximumActiveTasksPerAgent: 3,
		},
		Planning: PlanningConfig{
			DefaultStrategy:          "dependency-first",
			IncludeUnassigned:        true,
			IncludeBlocked:           false,
			RequireValidOrganization: true,
			RequireValidOrchMapping:  false,
		},
		Completion: CompletionConfig{
			RequireAllAcceptanceCriteria:              true,
			RequireReviewTaskWhenPolicyRequiresReview: true,
		},
	}
}
