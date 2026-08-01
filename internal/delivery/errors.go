package delivery

import "errors"

// Errors reported by the delivery service.
var (
	ErrNotInitialized                 = errors.New("delivery store not initialized")
	ErrNotFound                       = errors.New("delivery not found")
	ErrAlreadyExists                  = errors.New("delivery already exists for run")
	ErrRunNotDeliverable              = errors.New("run not deliverable")
	ErrNoRepositoryChanges            = errors.New("run did not produce repository changes")
	ErrEvidenceStale                  = errors.New("run evidence stale")
	ErrTaskNotReviewable              = errors.New("task not reviewable")
	ErrReviewAlreadyRequested         = errors.New("review already requested")
	ErrReviewApprovalRequired         = errors.New("review approval required")
	ErrReviewerMismatch               = errors.New("reviewer mismatch")
	ErrReviewRejected                 = errors.New("review rejected")
	ErrDeliveryNotApproved            = errors.New("delivery not approved")
	ErrTargetWorktreeDirty            = errors.New("target worktree dirty")
	ErrSourceBranchMissing            = errors.New("source branch missing")
	ErrTargetBranchMissing            = errors.New("target branch missing")
	ErrSourceHeadChanged              = errors.New("source head changed")
	ErrTargetHeadChanged              = errors.New("target head changed")
	ErrMergeConflict                  = errors.New("merge conflict")
	ErrSourceAlreadyIntegrated        = errors.New("source already integrated")
	ErrIntegrationNotVerified         = errors.New("integration not verified")
	ErrRecordedTestsRequired          = errors.New("recorded tests required")
	ErrAcceptanceConfirmationRequired = errors.New("acceptance confirmation required")
	ErrTaskCompletionBlocked          = errors.New("task completion blocked")
	ErrCleanupUnsafe                  = errors.New("delivery cleanup unsafe")
	ErrSourceBranchNotIntegrated      = errors.New("source branch not integrated")
	ErrAlreadyCleaned                 = errors.New("delivery already cleaned")
	ErrCannotAbort                    = errors.New("delivery cannot abort")
	ErrInvalidDelivery                = errors.New("delivery store invalid")
	ErrInvalidTransition              = errors.New("invalid delivery lifecycle transition")
	ErrApprovalRequired               = errors.New("delivery approval required")
	ErrLocked                         = errors.New("delivery operation is locked")
	ErrSummaryRequired                = errors.New("summary required")
	ErrReasonRequired                 = errors.New("reason required")
)

// Code returns the stable machine-readable code for an error, for JSON
// output.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNotInitialized):
		return "delivery_store_not_initialized"
	case errors.Is(err, ErrNotFound):
		return "delivery_not_found"
	case errors.Is(err, ErrAlreadyExists):
		return "delivery_already_exists"
	case errors.Is(err, ErrRunNotDeliverable):
		return "run_not_deliverable"
	case errors.Is(err, ErrNoRepositoryChanges):
		return "no_repository_changes"
	case errors.Is(err, ErrEvidenceStale):
		return "evidence_stale"
	case errors.Is(err, ErrTaskNotReviewable):
		return "task_not_reviewable"
	case errors.Is(err, ErrReviewAlreadyRequested):
		return "review_already_requested"
	case errors.Is(err, ErrReviewApprovalRequired):
		return "review_approval_required"
	case errors.Is(err, ErrReviewerMismatch):
		return "reviewer_mismatch"
	case errors.Is(err, ErrReviewRejected):
		return "review_rejected"
	case errors.Is(err, ErrDeliveryNotApproved):
		return "delivery_not_approved"
	case errors.Is(err, ErrTargetWorktreeDirty):
		return "target_worktree_dirty"
	case errors.Is(err, ErrSourceBranchMissing):
		return "source_branch_missing"
	case errors.Is(err, ErrTargetBranchMissing):
		return "target_branch_missing"
	case errors.Is(err, ErrSourceHeadChanged):
		return "source_head_changed"
	case errors.Is(err, ErrTargetHeadChanged):
		return "target_head_changed"
	case errors.Is(err, ErrMergeConflict):
		return "merge_conflict"
	case errors.Is(err, ErrSourceAlreadyIntegrated):
		return "source_already_integrated"
	case errors.Is(err, ErrIntegrationNotVerified):
		return "integration_not_verified"
	case errors.Is(err, ErrRecordedTestsRequired):
		return "recorded_tests_required"
	case errors.Is(err, ErrAcceptanceConfirmationRequired):
		return "acceptance_confirmation_required"
	case errors.Is(err, ErrTaskCompletionBlocked):
		return "task_completion_blocked"
	case errors.Is(err, ErrCleanupUnsafe):
		return "delivery_cleanup_unsafe"
	case errors.Is(err, ErrSourceBranchNotIntegrated):
		return "source_branch_not_integrated"
	case errors.Is(err, ErrAlreadyCleaned):
		return "delivery_already_cleaned"
	case errors.Is(err, ErrCannotAbort):
		return "delivery_cannot_abort"
	case errors.Is(err, ErrInvalidDelivery):
		return "delivery_store_invalid"
	case errors.Is(err, ErrInvalidTransition):
		return "invalid_delivery_transition"
	case errors.Is(err, ErrApprovalRequired):
		return "delivery_approval_required"
	case errors.Is(err, ErrLocked):
		return "delivery_locked"
	case errors.Is(err, ErrSummaryRequired):
		return "summary_required"
	case errors.Is(err, ErrReasonRequired):
		return "reason_required"
	default:
		return "delivery_error"
	}
}
