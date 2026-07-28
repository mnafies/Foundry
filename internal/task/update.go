package task

import (
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
)

// UpdateOptions carries only the fields an operator actually supplied.
type UpdateOptions struct {
	Title           *string
	Slug            *string
	Goal            *string
	ClearGoal       bool
	Description     *string
	Type            *string
	Priority        *string
	Department      *string
	ClearDepartment bool
	Status          *string

	AddAcceptanceCriteria    []string
	RemoveAcceptanceCriteria []string

	Reviewer      *string
	ClearReviewer bool
	RequireReview bool
	NoReview      bool

	Complexity        *string
	Risk              *string
	Provider          *string
	Parallelizable    bool
	NotParallelizable bool

	AddLabels    []string
	RemoveLabels []string
}

// UpdateResult reports a completed update.
type UpdateResult struct {
	Task     Task     `json:"task"`
	Changes  []string `json:"changes"`
	Warnings []string `json:"warnings"`
}

// Update changes a task's record. Assignment is deliberately not handled
// here: it goes through Assign/Unassign, which enforce capacity.
func (s *Service) Update(reference string, opts UpdateOptions) (UpdateResult, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return UpdateResult{}, err
	}

	current, err := s.repo.Find(reference)
	if err != nil {
		return UpdateResult{}, err
	}
	updated := current
	result := UpdateResult{Warnings: []string{}}

	if opts.Title != nil && *opts.Title != current.Title {
		title := strings.TrimSpace(*opts.Title)
		if title == "" {
			return UpdateResult{}, fmt.Errorf("%w: title cannot be empty", ErrInvalidTask)
		}
		updated.Title = title
		result.Changes = append(result.Changes, "title")
	}
	if opts.Slug != nil && *opts.Slug != current.Slug {
		slug := strings.TrimSpace(*opts.Slug)
		if !ValidSlug(slug) {
			return UpdateResult{}, fmt.Errorf("%w: slug %q is unsafe", ErrInvalidTask, slug)
		}
		taken, err := s.repo.SlugTaken(slug, current.ID)
		if err != nil {
			return UpdateResult{}, err
		}
		if taken {
			return UpdateResult{}, fmt.Errorf("%w: %q is already used by an active task", ErrDuplicateSlug, slug)
		}
		updated.Slug = slug
		result.Changes = append(result.Changes, "slug")
	}

	switch {
	case opts.ClearGoal && current.GoalID != "":
		updated.GoalID = ""
		result.Changes = append(result.Changes, "goal")
	case opts.Goal != nil && strings.TrimSpace(*opts.Goal) != "":
		g, err := s.goals.Find(*opts.Goal)
		if err != nil {
			return UpdateResult{}, fmt.Errorf("%w: %q", ErrGoalNotFound, *opts.Goal)
		}
		if g.ID != current.GoalID {
			updated.GoalID = g.ID
			result.Changes = append(result.Changes, "goal")
		}
	}

	if opts.Description != nil && *opts.Description != current.Description {
		updated.Description = strings.TrimSpace(*opts.Description)
		result.Changes = append(result.Changes, "description")
	}
	if opts.Type != nil {
		parsed, err := ParseType(strings.TrimSpace(*opts.Type))
		if err != nil {
			return UpdateResult{}, err
		}
		if parsed != current.Type {
			updated.Type = parsed
			result.Changes = append(result.Changes, "type")
		}
	}
	if opts.Priority != nil {
		parsed, err := ParsePriority(strings.TrimSpace(*opts.Priority))
		if err != nil {
			return UpdateResult{}, err
		}
		if parsed != current.Priority {
			updated.Priority = parsed
			result.Changes = append(result.Changes, "priority")
		}
	}

	switch {
	case opts.ClearDepartment && current.Department != "":
		updated.Department = ""
		result.Changes = append(result.Changes, "department")
	case opts.Department != nil && strings.TrimSpace(*opts.Department) != "":
		dept := strings.TrimSpace(*opts.Department)
		snapshot, ok, err := s.organizationSnapshot()
		if err != nil {
			return UpdateResult{}, err
		}
		if !ok {
			return UpdateResult{}, fmt.Errorf("%w: %q", department.ErrNotFound, dept)
		}
		if _, ok := snapshot.Departments.BySlug(dept); !ok {
			return UpdateResult{}, fmt.Errorf("%w: %q", department.ErrNotFound, dept)
		}
		if dept != current.Department {
			updated.Department = dept
			result.Changes = append(result.Changes, "department")
		}
	}

	if opts.Status != nil {
		parsed, err := ParseStatus(strings.TrimSpace(*opts.Status))
		if err != nil {
			return UpdateResult{}, err
		}
		if parsed != current.Status {
			if err := CanTransition(current.Status, parsed); err != nil {
				return UpdateResult{}, err
			}
			updated.Status = parsed
			result.Changes = append(result.Changes, "status")
		}
	}

	if len(opts.AddAcceptanceCriteria) > 0 || len(opts.RemoveAcceptanceCriteria) > 0 {
		next := Remove(Merge(current.AcceptanceCriteria, opts.AddAcceptanceCriteria), opts.RemoveAcceptanceCriteria)
		if strings.Join(next, "\x00") != strings.Join(current.AcceptanceCriteria, "\x00") {
			updated.AcceptanceCriteria = next
			result.Changes = append(result.Changes, "acceptance_criteria")
		}
	}

	switch {
	case opts.ClearReviewer && current.Review.ReviewerAgentID != "":
		updated.Review.ReviewerAgentID = ""
		result.Changes = append(result.Changes, "reviewer")
	case opts.Reviewer != nil && strings.TrimSpace(*opts.Reviewer) != "":
		reviewer, err := s.resolveAgent(*opts.Reviewer)
		if err != nil {
			return UpdateResult{}, fmt.Errorf("%w: %w", ErrReviewerRequired, err)
		}
		if warning := s.reviewerEligibilityWarning(reviewer); warning != "" {
			result.Warnings = append(result.Warnings, warning)
		}
		if reviewer.ID != current.Review.ReviewerAgentID {
			updated.Review.ReviewerAgentID = reviewer.ID
			updated.Review.Required = true
			result.Changes = append(result.Changes, "reviewer")
		}
	}
	switch {
	case opts.NoReview && current.Review.Required:
		updated.Review.Required = false
		result.Changes = append(result.Changes, "review_required")
	case opts.RequireReview && !current.Review.Required:
		updated.Review.Required = true
		result.Changes = append(result.Changes, "review_required")
	}

	if opts.Complexity != nil {
		parsed, err := ParseComplexity(strings.TrimSpace(*opts.Complexity))
		if err != nil {
			return UpdateResult{}, err
		}
		if parsed != current.Execution.EstimatedComplexity {
			updated.Execution.EstimatedComplexity = parsed
			result.Changes = append(result.Changes, "complexity")
		}
	}
	if opts.Risk != nil {
		parsed, err := ParseRisk(strings.TrimSpace(*opts.Risk))
		if err != nil {
			return UpdateResult{}, err
		}
		if parsed != current.Execution.Risk {
			updated.Execution.Risk = parsed
			result.Changes = append(result.Changes, "risk")
		}
	}
	if opts.Provider != nil {
		provider := strings.TrimSpace(*opts.Provider)
		if provider != "" {
			if _, err := agent.ParseProvider(provider); err != nil {
				return UpdateResult{}, err
			}
		}
		if provider != current.Execution.ProviderPreference {
			updated.Execution.ProviderPreference = provider
			result.Changes = append(result.Changes, "provider")
		}
	}
	switch {
	case opts.NotParallelizable && current.Execution.Parallelizable:
		updated.Execution.Parallelizable = false
		result.Changes = append(result.Changes, "parallelizable")
	case opts.Parallelizable && !current.Execution.Parallelizable:
		updated.Execution.Parallelizable = true
		result.Changes = append(result.Changes, "parallelizable")
	}

	if len(opts.AddLabels) > 0 || len(opts.RemoveLabels) > 0 {
		next := Remove(Merge(current.Labels, opts.AddLabels), opts.RemoveLabels)
		if strings.Join(next, "\x00") != strings.Join(current.Labels, "\x00") {
			updated.Labels = next
			result.Changes = append(result.Changes, "labels")
		}
	}

	if len(result.Changes) == 0 {
		result.Task = current
		return result, nil
	}

	updated.ID = current.ID
	updated.CreatedAt = current.CreatedAt
	updated.UpdatedAt = s.clock.Now().UTC()

	if err := Validate(updated); err != nil {
		return UpdateResult{}, err
	}
	if err := s.repo.Save(updated); err != nil {
		return UpdateResult{}, err
	}
	result.Task = updated
	return result, nil
}
