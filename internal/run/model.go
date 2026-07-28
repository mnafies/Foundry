package run

import (
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// Status is a run's lifecycle state.
type Status string

// Run statuses.
const (
	StatusPrepared  Status = "prepared"
	StatusApproved  Status = "approved"
	StatusStarting  Status = "starting"
	StatusRunning   Status = "running"
	StatusStopping  Status = "stopping"
	StatusStopped   Status = "stopped"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusTimedOut  Status = "timed_out"
	StatusCancelled Status = "cancelled"
	StatusInvalid   Status = "invalid"
	StatusCleaned   Status = "cleaned"
)

// Statuses lists every lifecycle status.
func Statuses() []Status {
	return []Status{
		StatusPrepared, StatusApproved, StatusStarting, StatusRunning, StatusStopping,
		StatusStopped, StatusSucceeded, StatusFailed, StatusTimedOut, StatusCancelled,
		StatusInvalid, StatusCleaned,
	}
}

// Active reports whether a run currently holds the project's one-active-run-
// per-task slot and its configured concurrency slot.
func (s Status) Active() bool {
	switch s {
	case StatusPrepared, StatusApproved, StatusStarting, StatusRunning, StatusStopping:
		return true
	default:
		return false
	}
}

// Terminal reports whether a run has reached an end state no further
// lifecycle command (other than cleanup) can move it from.
func (s Status) Terminal() bool {
	switch s {
	case StatusSucceeded, StatusFailed, StatusTimedOut, StatusCancelled, StatusInvalid, StatusCleaned:
		return true
	default:
		return false
	}
}

// AgentRef identifies the agent a run is assigned to.
type AgentRef struct {
	ID          string `yaml:"id" json:"id"`
	Slug        string `yaml:"slug" json:"slug"`
	Provider    string `yaml:"provider" json:"provider"`
	OrchAgentID string `yaml:"orch_agent_id,omitempty" json:"orch_agent_id,omitempty"`
}

// GitState is the run's Git isolation.
type GitState struct {
	BaseBranch string `yaml:"base_branch" json:"base_branch"`
	Branch     string `yaml:"branch" json:"branch"`
	Worktree   string `yaml:"worktree" json:"worktree"`
	BaseCommit string `yaml:"base_commit" json:"base_commit"`
	HeadCommit string `yaml:"head_commit,omitempty" json:"head_commit,omitempty"`
}

// ExecutionState is what the provider subprocess is doing or did.
type ExecutionState struct {
	Provider        string        `yaml:"provider" json:"provider"`
	Adapter         string        `yaml:"adapter" json:"adapter"`
	Command         []string      `yaml:"command" json:"command"`
	PID             *int          `yaml:"pid" json:"pid"`
	StartedAt       *time.Time    `yaml:"started_at" json:"started_at"`
	FinishedAt      *time.Time    `yaml:"finished_at" json:"finished_at"`
	ExitCode        *int          `yaml:"exit_code" json:"exit_code"`
	Timeout         time.Duration `yaml:"timeout" json:"timeout"`
	StopRequestedAt *time.Time    `yaml:"stop_requested_at" json:"stop_requested_at"`
	Attempt         int           `yaml:"attempt" json:"attempt"`

	// EnvironmentKeys names which of config.yaml's allowlisted environment
	// variables were present when the subprocess started — names only,
	// never values. The subprocess itself always received the full
	// environment regardless of this list; this field is evidence metadata,
	// not a record of what was passed.
	EnvironmentKeys []string `yaml:"environment_keys,omitempty" json:"environment_keys,omitempty"`
}

// ApprovalState records who approved what, and when.
type ApprovalState struct {
	PreparedBy       string     `yaml:"prepared_by" json:"prepared_by"`
	StartApproved    bool       `yaml:"start_approved" json:"start_approved"`
	StartApprovedAt  *time.Time `yaml:"start_approved_at" json:"start_approved_at"`
	ResumeApproved   bool       `yaml:"resume_approved" json:"resume_approved"`
	ResumeApprovedAt *time.Time `yaml:"resume_approved_at" json:"resume_approved_at"`
}

// Result is the outcome recorded once a run finishes.
type Result struct {
	Status       string   `yaml:"status" json:"status"`
	Summary      string   `yaml:"summary,omitempty" json:"summary,omitempty"`
	ChangedFiles []string `yaml:"changed_files,omitempty" json:"changed_files,omitempty"`
	Commits      []string `yaml:"commits,omitempty" json:"commits,omitempty"`
	Tests        []string `yaml:"tests,omitempty" json:"tests,omitempty"`
	Warnings     []string `yaml:"warnings,omitempty" json:"warnings,omitempty"`
	Errors       []string `yaml:"errors,omitempty" json:"errors,omitempty"`
}

// Run is one controlled execution run — the contents of run.yaml under
// .foundry/runs/runs/run_<id>/.
type Run struct {
	Version int `yaml:"version" json:"version"`

	ID     string `yaml:"id" json:"id"`
	TaskID string `yaml:"task_id" json:"task_id"`
	GoalID string `yaml:"goal_id,omitempty" json:"goal_id,omitempty"`
	PlanID string `yaml:"plan_id,omitempty" json:"plan_id,omitempty"`

	Status Status `yaml:"status" json:"status"`

	Agent     AgentRef       `yaml:"agent" json:"agent"`
	Git       GitState       `yaml:"git" json:"git"`
	Execution ExecutionState `yaml:"execution" json:"execution"`
	Approval  ApprovalState  `yaml:"approval" json:"approval"`
	Result    Result         `yaml:"result" json:"result"`

	CreatedAt time.Time `yaml:"created_at" json:"created_at"`
	UpdatedAt time.Time `yaml:"updated_at" json:"updated_at"`
}

// New builds a run record at the current schema version.
func New(id, taskID string, now time.Time) Run {
	return Run{
		Version:   schema.Version,
		ID:        id,
		TaskID:    taskID,
		Status:    StatusPrepared,
		Result:    Result{Status: "pending"},
		Approval:  ApprovalState{PreparedBy: "human"},
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}
}
