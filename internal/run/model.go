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

// Outcome is what actually happened to the work a run attempted — distinct
// from Status, which is the run's lifecycle state. A process can exit zero
// (Status ends up StatusSucceeded, a lifecycle fact) while the work itself
// needs a human's attention, produced nothing, or was never verified against
// its acceptance criteria — Outcome is where that distinction lives.
type Outcome string

// Outcomes a run's work can be classified as.
const (
	OutcomeSucceeded            Outcome = "succeeded"
	OutcomeFailed               Outcome = "failed"
	OutcomeTimedOut             Outcome = "timed_out"
	OutcomeStopped              Outcome = "stopped"
	OutcomeCancelled            Outcome = "cancelled"
	OutcomeInterventionRequired Outcome = "intervention_required"
	OutcomeNoChanges            Outcome = "no_changes"
	OutcomeInvalid              Outcome = "invalid"
)

// Resumable reports whether a run with this outcome can be retried with
// "run resume".
func (o Outcome) Resumable() bool {
	switch o {
	case OutcomeFailed, OutcomeStopped, OutcomeInterventionRequired, OutcomeNoChanges:
		return true
	default:
		return false
	}
}

// CountsAsSucceeded reports whether this outcome should be counted as a
// success in aggregates (status, resume briefings). Only OutcomeSucceeded
// does — intervention_required and no_changes are exit-code-0 outcomes that
// still did not produce accepted work.
func (o Outcome) CountsAsSucceeded() bool {
	return o == OutcomeSucceeded
}

// AcceptanceStatus records whether a run's work has been checked against its
// task's acceptance criteria. Foundry never sets this to Verified on its
// own — a file changing is not the same claim as a human confirming the
// change satisfies the criteria; only an explicit review or task-complete
// step can do that.
type AcceptanceStatus string

// Acceptance statuses.
const (
	AcceptanceUnverified    AcceptanceStatus = "unverified"
	AcceptanceVerified      AcceptanceStatus = "verified"
	AcceptanceNotApplicable AcceptanceStatus = "not_applicable"
)

// Expectations records what a run was expected to produce, decided at
// prepare time from the task's type (or an explicit operator override) —
// so classifying "no changes" as a problem or as an expected outcome never
// depends on hard-coded task names.
type Expectations struct {
	// RepositoryChanges is "required" or "optional". Tasks whose type
	// implies they modify the repository (feature, bug, product docs,
	// architecture docs, testing, refactor, ...) default to "required";
	// investigation/analysis/review/validation/advisory-type tasks default
	// to "optional". An operator can override either way at prepare time.
	RepositoryChanges string `yaml:"repository_changes" json:"repository_changes"`

	// AcceptanceVerification is always "human" in this release: Foundry
	// never verifies acceptance criteria itself.
	AcceptanceVerification string `yaml:"acceptance_verification" json:"acceptance_verification"`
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
	// Status is kept for backward compatibility with runs written before
	// Outcome existed, and still holds a lifecycle-shaped string
	// ("succeeded", "failed", "stopped", "pending", ...). New code should
	// read Outcome instead — it is always populated alongside Status from
	// this release on.
	Status string `yaml:"status" json:"status"`

	// Outcome is the accurate, evidence-aware classification of what a run
	// actually accomplished — see the Outcome type's own documentation for
	// why this can differ from a zero exit code.
	Outcome Outcome `yaml:"outcome,omitempty" json:"outcome,omitempty"`

	// Acceptance records whether the work has been checked against the
	// task's acceptance criteria. Always AcceptanceUnverified unless a
	// human (or a review command) explicitly says otherwise elsewhere.
	Acceptance AcceptanceStatus `yaml:"acceptance,omitempty" json:"acceptance,omitempty"`

	// InterventionReason explains, in one sentence, why Outcome is
	// intervention_required — e.g. what the provider said it needed.
	InterventionReason string `yaml:"intervention_reason,omitempty" json:"intervention_reason,omitempty"`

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

	Agent        AgentRef       `yaml:"agent" json:"agent"`
	Git          GitState       `yaml:"git" json:"git"`
	Execution    ExecutionState `yaml:"execution" json:"execution"`
	Approval     ApprovalState  `yaml:"approval" json:"approval"`
	Result       Result         `yaml:"result" json:"result"`
	Expectations Expectations   `yaml:"expectations,omitempty" json:"expectations,omitempty"`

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
