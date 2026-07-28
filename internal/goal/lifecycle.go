package goal

import (
	"errors"
	"fmt"
)

// ErrInvalidTransition reports a lifecycle change that is not allowed.
var ErrInvalidTransition = errors.New("invalid goal lifecycle transition")

// allowed lists every permitted status transition.
var allowed = map[Status][]Status{
	StatusDraft:     {StatusActive, StatusCancelled},
	StatusActive:    {StatusPaused, StatusAchieved, StatusCancelled},
	StatusPaused:    {StatusActive, StatusCancelled},
	StatusAchieved:  {StatusArchived},
	StatusCancelled: {StatusArchived},
	StatusArchived:  {},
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
	return "", fmt.Errorf("%w: unknown status %q", ErrInvalidGoal, value)
}

// ParsePriority validates a priority value.
func ParsePriority(value string) (Priority, error) {
	for _, priority := range Priorities() {
		if Priority(value) == priority {
			return priority, nil
		}
	}
	return "", fmt.Errorf("%w: unknown priority %q", ErrInvalidGoal, value)
}
