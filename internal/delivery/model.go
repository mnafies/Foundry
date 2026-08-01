// Package delivery coordinates the reviewed path from a controlled
// execution run to an integrated, completed, cleaned-up task: submit for
// review, approve or reject, merge locally, verify, complete the task, and
// clean up — without owning any of that state itself.
//
// Delivery is an orchestration layer, not a new source of truth. Run
// lifecycle, work outcome, and evidence stay in internal/run; task
// lifecycle, review, and completion stay in internal/task; goal progress
// stays derived from tasks. A delivery record exists to coordinate gates
// and approvals across those domains and to leave a durable audit trail of
// the review-and-integration decisions a human made — nothing here is
// authoritative over a run's or task's own fields.
package delivery

import (
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// Status is a delivery's lifecycle state — distinct from the run's own
// lifecycle Status, the run's work Outcome, and the task's own Status and
// review Status. A delivery being "cleaned" says nothing about whether the
// run succeeded; a run's Outcome being "succeeded" says nothing about
// whether a human ever reviewed it. Each domain's status is read from its
// own authoritative source and displayed alongside the others, never
// collapsed into one overloaded value.
type Status string

// Delivery statuses.
const (
	StatusPrepared          Status = "prepared"
	StatusSubmitted         Status = "submitted"
	StatusInReview          Status = "in_review"
	StatusChangesRequested  Status = "changes_requested"
	StatusApproved          Status = "approved"
	StatusIntegrating       Status = "integrating"
	StatusIntegrated        Status = "integrated"
	StatusVerifying         Status = "verifying"
	StatusVerified          Status = "verified"
	StatusCompletionPending Status = "completion_pending"
	StatusCompleted         Status = "completed"
	StatusCleanupPending    Status = "cleanup_pending"
	StatusCleaned           Status = "cleaned"
	StatusAborted           Status = "aborted"
	StatusInvalid           Status = "invalid"
)

// Statuses lists every delivery lifecycle status.
func Statuses() []Status {
	return []Status{
		StatusPrepared, StatusSubmitted, StatusInReview, StatusChangesRequested,
		StatusApproved, StatusIntegrating, StatusIntegrated, StatusVerifying, StatusVerified,
		StatusCompletionPending, StatusCompleted, StatusCleanupPending, StatusCleaned,
		StatusAborted, StatusInvalid,
	}
}

// Terminal reports whether a delivery has reached an end state.
func (s Status) Terminal() bool {
	switch s {
	case StatusCleaned, StatusAborted, StatusInvalid:
		return true
	default:
		return false
	}
}

// Active reports whether a delivery is still in flight — the analogue of
// run.Status.Active(), used the same way: to bound one delivery per run and
// to exclude finished deliveries from "in progress" aggregates.
func (s Status) Active() bool {
	switch s {
	case StatusPrepared, StatusSubmitted, StatusInReview, StatusChangesRequested,
		StatusApproved, StatusIntegrating, StatusIntegrated, StatusVerifying, StatusVerified,
		StatusCompletionPending, StatusCompleted, StatusCleanupPending:
		return true
	default:
		return false
	}
}

// SourceRef identifies the run branch a delivery is integrating.
type SourceRef struct {
	Branch     string `yaml:"branch" json:"branch"`
	BaseCommit string `yaml:"base_commit" json:"base_commit"`
	HeadCommit string `yaml:"head_commit" json:"head_commit"`
}

// TargetRef identifies the branch a delivery integrates into and the
// commits observed there at each stage.
type TargetRef struct {
	Branch                string `yaml:"branch" json:"branch"`
	PreIntegrationCommit  string `yaml:"pre_integration_commit,omitempty" json:"pre_integration_commit,omitempty"`
	IntegrationCommit     string `yaml:"integration_commit,omitempty" json:"integration_commit,omitempty"`
	PostIntegrationCommit string `yaml:"post_integration_commit,omitempty" json:"post_integration_commit,omitempty"`
}

// ReviewState mirrors the review decision recorded on the task, plus
// delivery-specific bookkeeping (when review was requested at the delivery
// level, and whether the reviewer was a human rather than an agent — the
// task's own review subsystem only models agent reviewers).
type ReviewState struct {
	Required    bool       `yaml:"required" json:"required"`
	Status      string     `yaml:"status" json:"status"` // pending, approved, rejected
	ReviewerID  string     `yaml:"reviewer_id,omitempty" json:"reviewer_id,omitempty"`
	HumanReview bool       `yaml:"human_review,omitempty" json:"human_review,omitempty"`
	RequestedAt *time.Time `yaml:"requested_at" json:"requested_at"`
	ApprovedAt  *time.Time `yaml:"approved_at" json:"approved_at"`
	RejectedAt  *time.Time `yaml:"rejected_at" json:"rejected_at"`
	Summary     string     `yaml:"summary,omitempty" json:"summary,omitempty"`
	// RunID optionally references a real AI review-execution run backing
	// this decision. Absent unless a real review run exists — approval
	// itself is always a human assertion, never fabricated AI review
	// evidence.
	RunID string `yaml:"run_id,omitempty" json:"run_id,omitempty"`
}

// IntegrationState records what happened when a delivery's source branch
// was merged into its target branch.
type IntegrationState struct {
	Status            string     `yaml:"status" json:"status"` // pending, integrated
	Strategy          string     `yaml:"strategy" json:"strategy"`
	MergeCommit       string     `yaml:"merge_commit,omitempty" json:"merge_commit,omitempty"`
	AlreadyIntegrated bool       `yaml:"already_integrated,omitempty" json:"already_integrated,omitempty"`
	IntegratedAt      *time.Time `yaml:"integrated_at" json:"integrated_at"`
}

// VerificationState records the outcome of delivery verify.
type VerificationState struct {
	Status     string     `yaml:"status" json:"status"` // pending, verified
	DiffCheck  string     `yaml:"diff_check" json:"diff_check"`
	Tests      []string   `yaml:"tests,omitempty" json:"tests,omitempty"`
	Adopted    bool       `yaml:"adopted,omitempty" json:"adopted,omitempty"`
	VerifiedAt *time.Time `yaml:"verified_at" json:"verified_at"`
}

// CompletionState mirrors the task completion this delivery coordinated.
type CompletionState struct {
	Status      string     `yaml:"status" json:"status"` // pending, completed
	CompletedAt *time.Time `yaml:"completed_at" json:"completed_at"`
	CompletedBy string     `yaml:"completed_by,omitempty" json:"completed_by,omitempty"`
	Summary     string     `yaml:"summary,omitempty" json:"summary,omitempty"`
}

// CleanupState mirrors the run cleanup this delivery coordinated.
type CleanupState struct {
	Status          string     `yaml:"status" json:"status"` // pending, cleaned
	WorktreeRemoved bool       `yaml:"worktree_removed" json:"worktree_removed"`
	BranchDeleted   bool       `yaml:"branch_deleted" json:"branch_deleted"`
	CleanedAt       *time.Time `yaml:"cleaned_at" json:"cleaned_at"`
}

// Evidence is the bounded evidence package captured at prepare time (and
// refreshed on request) — enough to judge the delivery without re-deriving
// it from the run, but never an unbounded copy of logs.
type Evidence struct {
	Provider  string `yaml:"provider,omitempty" json:"provider,omitempty"`
	AgentSlug string `yaml:"agent_slug,omitempty" json:"agent_slug,omitempty"`

	ChangedFiles []string `yaml:"changed_files,omitempty" json:"changed_files,omitempty"`
	DiffStat     string   `yaml:"diff_stat,omitempty" json:"diff_stat,omitempty"`
	Commits      []string `yaml:"commits,omitempty" json:"commits,omitempty"`

	RecordedTests []string `yaml:"recorded_tests,omitempty" json:"recorded_tests,omitempty"`

	ProcessExitCode *int   `yaml:"process_exit_code" json:"process_exit_code"`
	WorkOutcome     string `yaml:"work_outcome" json:"work_outcome"`
	Acceptance      string `yaml:"acceptance" json:"acceptance"`

	ReviewRequired     bool     `yaml:"review_required" json:"review_required"`
	AcceptanceCriteria []string `yaml:"acceptance_criteria,omitempty" json:"acceptance_criteria,omitempty"`

	StdoutLogPath string `yaml:"stdout_log_path,omitempty" json:"stdout_log_path,omitempty"`
	StderrLogPath string `yaml:"stderr_log_path,omitempty" json:"stderr_log_path,omitempty"`

	CapturedAt time.Time `yaml:"captured_at" json:"captured_at"`
}

// Delivery is one coordinated review-and-integration record — the contents
// of delivery.yaml under .foundry/deliveries/deliveries/dlv_<id>/.
type Delivery struct {
	Version int `yaml:"version" json:"version"`

	ID     string `yaml:"id" json:"id"`
	RunID  string `yaml:"run_id" json:"run_id"`
	TaskID string `yaml:"task_id" json:"task_id"`
	GoalID string `yaml:"goal_id,omitempty" json:"goal_id,omitempty"`
	PlanID string `yaml:"plan_id,omitempty" json:"plan_id,omitempty"`

	Status Status `yaml:"status" json:"status"`

	Source SourceRef `yaml:"source" json:"source"`
	Target TargetRef `yaml:"target" json:"target"`

	Review       ReviewState       `yaml:"review" json:"review"`
	Integration  IntegrationState  `yaml:"integration" json:"integration"`
	Verification VerificationState `yaml:"verification" json:"verification"`
	Completion   CompletionState   `yaml:"completion" json:"completion"`
	Cleanup      CleanupState      `yaml:"cleanup" json:"cleanup"`

	Evidence Evidence `yaml:"evidence" json:"evidence"`

	// Adopted marks a delivery reconstructed from a run that was already
	// integrated/completed/cleaned before delivery records existed —
	// audit-only, never re-performs the actions it records.
	Adopted bool `yaml:"adopted,omitempty" json:"adopted,omitempty"`

	CreatedAt time.Time `yaml:"created_at" json:"created_at"`
	UpdatedAt time.Time `yaml:"updated_at" json:"updated_at"`
}

// New builds a delivery record at the current schema version.
func New(id, runID, taskID string, now time.Time) Delivery {
	now = now.UTC()
	return Delivery{
		Version:      schema.Version,
		ID:           id,
		RunID:        runID,
		TaskID:       taskID,
		Status:       StatusPrepared,
		Review:       ReviewState{Status: "pending"},
		Integration:  IntegrationState{Status: "pending"},
		Verification: VerificationState{Status: "pending"},
		Completion:   CompletionState{Status: "pending"},
		Cleanup:      CleanupState{Status: "pending"},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}
