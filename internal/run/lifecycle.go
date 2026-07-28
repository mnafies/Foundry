package run

import "fmt"

// allowed lists every permitted status transition, enforced centrally so no
// command path can push a run into an incoherent state.
var allowed = map[Status][]Status{
	StatusPrepared:  {StatusApproved, StatusCancelled, StatusInvalid},
	StatusApproved:  {StatusStarting, StatusCancelled, StatusInvalid},
	StatusStarting:  {StatusRunning, StatusFailed, StatusInvalid},
	StatusRunning:   {StatusStopping, StatusSucceeded, StatusFailed, StatusTimedOut},
	StatusStopping:  {StatusStopped, StatusSucceeded, StatusFailed, StatusTimedOut},
	StatusStopped:   {StatusApproved, StatusCancelled, StatusCleaned},
	StatusFailed:    {StatusApproved, StatusCleaned},
	StatusTimedOut:  {StatusApproved, StatusCleaned},
	StatusSucceeded: {StatusCleaned},
	StatusCancelled: {StatusCleaned},
	StatusInvalid:   {StatusCleaned},
	StatusCleaned:   {},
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
	return "", fmt.Errorf("%w: unknown status %q", ErrInvalidRun, value)
}
