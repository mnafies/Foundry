package goal

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/mnafies/foundry/internal/schema"
)

// Validate checks a goal record read from disk or assembled in memory.
func Validate(g Goal) error {
	if err := schema.Check("goal", g.Version); err != nil {
		return err
	}
	switch {
	case strings.TrimSpace(g.ID) == "":
		return fmt.Errorf("%w: id is required", ErrInvalidGoal)
	case strings.TrimSpace(g.Slug) == "" || !ValidSlug(g.Slug):
		return fmt.Errorf("%w: %s: slug %q is empty or unsafe", ErrInvalidGoal, g.ID, g.Slug)
	case strings.TrimSpace(g.Title) == "":
		return fmt.Errorf("%w: %s: title is required", ErrInvalidGoal, g.ID)
	case len([]rune(g.Title)) > MaxTitleLen:
		return fmt.Errorf("%w: %s: title exceeds %d characters", ErrInvalidGoal, g.ID, MaxTitleLen)
	case len([]rune(g.Description)) > MaxDescriptionLen:
		return fmt.Errorf("%w: %s: description exceeds %d characters", ErrInvalidGoal, g.ID, MaxDescriptionLen)
	}

	if _, err := ParseStatus(string(g.Status)); err != nil {
		return fmt.Errorf("%s: %w", g.ID, err)
	}
	if _, err := ParsePriority(string(g.Priority)); err != nil {
		return fmt.Errorf("%s: %w", g.ID, err)
	}
	if g.Owner.Type != "" && g.Owner.Type != OwnerHuman && g.Owner.Type != OwnerAgent {
		return fmt.Errorf("%w: %s: unknown owner type %q", ErrInvalidGoal, g.ID, g.Owner.Type)
	}
	if len(g.SuccessCriteria) > MaxSuccessCriteria {
		return fmt.Errorf("%w: %s: more than %d success criteria", ErrInvalidGoal, g.ID, MaxSuccessCriteria)
	}
	if len(g.Labels) > MaxLabels {
		return fmt.Errorf("%w: %s: more than %d labels", ErrInvalidGoal, g.ID, MaxLabels)
	}
	for _, label := range g.Labels {
		if len([]rune(label)) > MaxLabelLen {
			return fmt.Errorf("%w: %s: label %q exceeds %d characters", ErrInvalidGoal, g.ID, label, MaxLabelLen)
		}
	}
	if err := checkNoControlChars(g.ID, "description", g.Description); err != nil {
		return err
	}
	if g.CreatedAt.IsZero() {
		return fmt.Errorf("%w: %s: missing created_at", ErrInvalidGoal, g.ID)
	}
	if g.UpdatedAt.IsZero() {
		return fmt.Errorf("%w: %s: missing updated_at", ErrInvalidGoal, g.ID)
	}
	if g.UpdatedAt.Before(g.CreatedAt) {
		return fmt.Errorf("%w: %s: updated_at precedes created_at", ErrInvalidGoal, g.ID)
	}
	if (g.Status == StatusAchieved || g.Status == StatusCancelled) && g.ClosedAt == nil {
		return fmt.Errorf("%w: %s: %s goal is missing closed_at", ErrInvalidGoal, g.ID, g.Status)
	}
	return nil
}

func checkNoControlChars(id, field, value string) error {
	for _, r := range value {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return fmt.Errorf("%w: %s: %s contains a control character", ErrInvalidGoal, id, field)
		}
	}
	return nil
}
