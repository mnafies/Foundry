package task

import (
	"errors"
	"fmt"
)

// ErrInvalidTransition reports a lifecycle change that is not allowed.
var ErrInvalidTransition = errors.New("invalid task lifecycle transition")

// allowed lists every permitted status transition. Completion's review-gated
// nuance ("in_progress -> completed only when review is not required") is
// enforced in Complete, not here: this table only says a transition is
// structurally possible.
var allowed = map[Status][]Status{
	StatusDraft:      {StatusReady, StatusCancelled},
	StatusReady:      {StatusAssigned, StatusInProgress, StatusCancelled},
	StatusAssigned:   {StatusInProgress, StatusReady, StatusCancelled},
	StatusInProgress: {StatusBlocked, StatusInReview, StatusCompleted, StatusCancelled},
	StatusBlocked:    {StatusInProgress, StatusAssigned, StatusCancelled},
	StatusInReview:   {StatusInProgress, StatusCompleted},
	StatusCompleted:  {StatusArchived},
	StatusCancelled:  {StatusArchived},
	StatusArchived:   {},
}

// CanTransition reports whether a lifecycle change is allowed.
func CanTransition(from, to Status) error {
	if from == to {
		return nil
	}
	for _, candidate := range allowed[from] {
		if candidate == to {
			return nil
		}
	}
	return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, from, to)
}

// ParseStatus validates a status supplied on the command line or read from
// YAML.
func ParseStatus(value string) (Status, error) {
	for _, status := range Statuses() {
		if Status(value) == status {
			return status, nil
		}
	}
	return "", fmt.Errorf("%w: unknown status %q", ErrInvalidTask, value)
}

// ParsePriority validates a priority value.
func ParsePriority(value string) (Priority, error) {
	for _, priority := range Priorities() {
		if Priority(value) == priority {
			return priority, nil
		}
	}
	return "", fmt.Errorf("%w: unknown priority %q", ErrInvalidTask, value)
}

// ParseType validates a task type value.
func ParseType(value string) (Type, error) {
	for _, t := range Types() {
		if Type(value) == t {
			return t, nil
		}
	}
	return "", fmt.Errorf("%w: unknown task type %q", ErrInvalidTask, value)
}

// ParseRisk validates a risk value.
func ParseRisk(value string) (Risk, error) {
	for _, r := range Risks() {
		if Risk(value) == r {
			return r, nil
		}
	}
	return "", fmt.Errorf("%w: unknown risk %q", ErrInvalidTask, value)
}

// ParseComplexity validates a complexity value.
func ParseComplexity(value string) (Complexity, error) {
	for _, c := range Complexities() {
		if Complexity(value) == c {
			return c, nil
		}
	}
	return "", fmt.Errorf("%w: unknown complexity %q", ErrInvalidTask, value)
}
