package task

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/mnafies/foundry/internal/schema"
)

// Validate checks a task record read from disk or assembled in memory.
func Validate(t Task) error {
	if err := schema.Check("task", t.Version); err != nil {
		return err
	}
	switch {
	case strings.TrimSpace(t.ID) == "":
		return fmt.Errorf("%w: id is required", ErrInvalidTask)
	case strings.TrimSpace(t.Slug) == "" || !ValidSlug(t.Slug):
		return fmt.Errorf("%w: %s: slug %q is empty or unsafe", ErrInvalidTask, t.ID, t.Slug)
	case strings.TrimSpace(t.Title) == "":
		return fmt.Errorf("%w: %s: title is required", ErrInvalidTask, t.ID)
	case len([]rune(t.Title)) > MaxTitleLen:
		return fmt.Errorf("%w: %s: title exceeds %d characters", ErrInvalidTask, t.ID, MaxTitleLen)
	case len([]rune(t.Description)) > MaxDescriptionLen:
		return fmt.Errorf("%w: %s: description exceeds %d characters", ErrInvalidTask, t.ID, MaxDescriptionLen)
	}

	if _, err := ParseType(string(t.Type)); err != nil {
		return fmt.Errorf("%s: %w", t.ID, err)
	}
	if _, err := ParseStatus(string(t.Status)); err != nil {
		return fmt.Errorf("%s: %w", t.ID, err)
	}
	if _, err := ParsePriority(string(t.Priority)); err != nil {
		return fmt.Errorf("%s: %w", t.ID, err)
	}
	if _, err := ParseRisk(string(t.Execution.Risk)); err != nil {
		return fmt.Errorf("%s: %w", t.ID, err)
	}
	if _, err := ParseComplexity(string(t.Execution.EstimatedComplexity)); err != nil {
		return fmt.Errorf("%s: %w", t.ID, err)
	}
	if t.HasDependency(t.ID) {
		return fmt.Errorf("%w: %s", ErrSelfDependency, t.ID)
	}
	if len(t.Dependencies.Requires) > HardCapDependencies {
		return fmt.Errorf("%w: %s: more than %d dependencies", ErrInvalidTask, t.ID, HardCapDependencies)
	}
	if len(t.Assignment.AgentIDs) > HardCapAssigneesPerTask {
		return fmt.Errorf("%w: %s: more than %d assignees", ErrInvalidTask, t.ID, HardCapAssigneesPerTask)
	}
	if len(t.AcceptanceCriteria) > MaxAcceptanceCriteria {
		return fmt.Errorf("%w: %s: more than %d acceptance criteria", ErrInvalidTask, t.ID, MaxAcceptanceCriteria)
	}
	if len(t.Result.Evidence) > MaxEvidenceEntries {
		return fmt.Errorf("%w: %s: more than %d evidence entries", ErrInvalidTask, t.ID, MaxEvidenceEntries)
	}
	if len(t.Labels) > MaxLabels {
		return fmt.Errorf("%w: %s: more than %d labels", ErrInvalidTask, t.ID, MaxLabels)
	}

	switch t.Review.Status {
	case ReviewNone, ReviewPending, ReviewApproved, ReviewRejected:
	default:
		return fmt.Errorf("%w: %s: unknown review status %q", ErrInvalidTask, t.ID, t.Review.Status)
	}

	if err := checkNoControlChars(t.ID, "description", t.Description); err != nil {
		return err
	}
	if t.CreatedAt.IsZero() {
		return fmt.Errorf("%w: %s: missing created_at", ErrInvalidTask, t.ID)
	}
	if t.UpdatedAt.IsZero() {
		return fmt.Errorf("%w: %s: missing updated_at", ErrInvalidTask, t.ID)
	}
	if t.UpdatedAt.Before(t.CreatedAt) {
		return fmt.Errorf("%w: %s: updated_at precedes created_at", ErrInvalidTask, t.ID)
	}
	if t.Status == StatusCompleted && t.Result.Summary == "" {
		return fmt.Errorf("%w: %s: completed task is missing a result summary", ErrInvalidTask, t.ID)
	}
	if t.Status == StatusCompleted && t.CompletedAt == nil {
		return fmt.Errorf("%w: %s: completed task is missing completed_at", ErrInvalidTask, t.ID)
	}
	if t.Status == StatusBlocked && strings.TrimSpace(t.Blocker.Reason) == "" {
		return fmt.Errorf("%w: %s: blocked task is missing a reason", ErrInvalidTask, t.ID)
	}
	if t.Status == StatusCancelled && t.CancelledAt == nil {
		return fmt.Errorf("%w: %s: cancelled task is missing cancelled_at", ErrInvalidTask, t.ID)
	}
	return nil
}

func checkNoControlChars(id, field, value string) error {
	for _, r := range value {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return fmt.Errorf("%w: %s: %s contains a control character", ErrInvalidTask, id, field)
		}
	}
	return nil
}
