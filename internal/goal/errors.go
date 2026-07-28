package goal

import "errors"

// Errors reported by the goal service.
var (
	ErrNotFound         = errors.New("goal not found")
	ErrDuplicateSlug    = errors.New("duplicate goal slug")
	ErrInvalidGoal      = errors.New("invalid goal")
	ErrOwnerNotFound    = errors.New("owner agent not found")
	ErrUnfinishedTasks  = errors.New("goal has unfinished tasks")
	ErrCapacityReached  = errors.New("maximum open goal capacity reached")
	ErrValidationFailed = errors.New("goal store is invalid")
)

// Code returns the stable machine-readable code for an error, for JSON
// output.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNotFound):
		return "goal_not_found"
	case errors.Is(err, ErrDuplicateSlug):
		return "duplicate_goal_slug"
	case errors.Is(err, ErrInvalidGoal):
		return "invalid_goal"
	case errors.Is(err, ErrOwnerNotFound):
		return "owner_not_found"
	case errors.Is(err, ErrUnfinishedTasks):
		return "goal_has_unfinished_tasks"
	case errors.Is(err, ErrCapacityReached):
		return "goal_capacity_reached"
	case errors.Is(err, ErrInvalidTransition):
		return "invalid_goal_transition"
	case errors.Is(err, ErrValidationFailed):
		return "goal_store_invalid"
	default:
		return "goal_error"
	}
}
