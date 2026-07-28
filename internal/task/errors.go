package task

import "errors"

// Errors reported by the task service.
var (
	ErrNotFound               = errors.New("task not found")
	ErrDuplicateSlug          = errors.New("duplicate task slug")
	ErrInvalidTask            = errors.New("invalid task")
	ErrGoalNotFound           = errors.New("goal not found")
	ErrDependencyNotFound     = errors.New("task dependency not found")
	ErrDependencyCycle        = errors.New("task dependency cycle")
	ErrSelfDependency         = errors.New("task depends on itself")
	ErrAssigneeRequired       = errors.New("task assignee required")
	ErrAgentUnavailable       = errors.New("agent unavailable")
	ErrAgentOverCapacity      = errors.New("agent over capacity")
	ErrReviewerRequired       = errors.New("reviewer required")
	ErrReviewerNotEligible    = errors.New("reviewer not eligible")
	ErrAcceptanceIncomplete   = errors.New("acceptance criteria incomplete")
	ErrDependenciesIncomplete = errors.New("task dependencies incomplete")
	ErrTaskBlocked            = errors.New("task blocked")
	ErrActiveDependents       = errors.New("task has active dependents")
	ErrCapacityReached        = errors.New("maximum task capacity reached")
	ErrValidationFailed       = errors.New("task store is invalid")
)

// Code returns the stable machine-readable code for an error, for JSON
// output.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNotFound):
		return "task_not_found"
	case errors.Is(err, ErrDuplicateSlug):
		return "duplicate_task_slug"
	case errors.Is(err, ErrGoalNotFound):
		return "goal_not_found"
	case errors.Is(err, ErrDependencyNotFound):
		return "dependency_not_found"
	case errors.Is(err, ErrDependencyCycle):
		return "dependency_cycle"
	case errors.Is(err, ErrSelfDependency):
		return "self_dependency"
	case errors.Is(err, ErrAssigneeRequired):
		return "assignee_required"
	case errors.Is(err, ErrAgentUnavailable):
		return "agent_unavailable"
	case errors.Is(err, ErrAgentOverCapacity):
		return "agent_over_capacity"
	case errors.Is(err, ErrReviewerRequired):
		return "reviewer_required"
	case errors.Is(err, ErrReviewerNotEligible):
		return "reviewer_not_eligible"
	case errors.Is(err, ErrAcceptanceIncomplete):
		return "acceptance_incomplete"
	case errors.Is(err, ErrDependenciesIncomplete):
		return "dependencies_incomplete"
	case errors.Is(err, ErrTaskBlocked):
		return "task_blocked"
	case errors.Is(err, ErrActiveDependents):
		return "active_dependents"
	case errors.Is(err, ErrCapacityReached):
		return "task_capacity_reached"
	case errors.Is(err, ErrInvalidTransition):
		return "invalid_task_transition"
	case errors.Is(err, ErrInvalidTask):
		return "invalid_task"
	case errors.Is(err, ErrValidationFailed):
		return "task_store_invalid"
	default:
		return "task_error"
	}
}
