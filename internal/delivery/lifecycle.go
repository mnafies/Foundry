package delivery

import (
	"fmt"
	"slices"
)

// allowed lists every permitted delivery status transition, enforced
// centrally so no command path can push a delivery into an incoherent
// state.
var allowed = map[Status][]Status{
	StatusPrepared:          {StatusSubmitted, StatusInReview, StatusAborted, StatusInvalid},
	StatusSubmitted:         {StatusInReview, StatusAborted, StatusInvalid},
	StatusInReview:          {StatusApproved, StatusChangesRequested, StatusAborted, StatusInvalid},
	StatusChangesRequested:  {StatusSubmitted, StatusInReview, StatusAborted, StatusInvalid},
	StatusApproved:          {StatusIntegrating, StatusAborted, StatusInvalid},
	StatusIntegrating:       {StatusIntegrated, StatusApproved, StatusInvalid},
	StatusIntegrated:        {StatusVerifying, StatusVerified, StatusInvalid},
	StatusVerifying:         {StatusVerified, StatusIntegrated, StatusInvalid},
	StatusVerified:          {StatusCompletionPending, StatusCompleted, StatusInvalid},
	StatusCompletionPending: {StatusCompleted, StatusVerified, StatusInvalid},
	StatusCompleted:         {StatusCleanupPending, StatusCleaned, StatusInvalid},
	StatusCleanupPending:    {StatusCleaned, StatusCompleted, StatusInvalid},
	StatusCleaned:           {},
	StatusAborted:           {},
	StatusInvalid:           {},
}

// CanTransition reports whether a lifecycle change is allowed.
func CanTransition(from, to Status) error {
	if from == to || slices.Contains(allowed[from], to) {
		return nil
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
	return "", fmt.Errorf("%w: unknown status %q", ErrInvalidDelivery, value)
}
