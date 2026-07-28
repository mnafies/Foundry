package goal

import (
	"fmt"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/memory"
)

// UpdateOptions carries only the fields an operator actually supplied. A nil
// pointer means "leave this alone".
type UpdateOptions struct {
	Title           *string
	Slug            *string
	Description     *string
	Priority        *string
	OwnerAgent      *string
	ClearOwner      bool
	Milestone       *string
	Sprint          *int
	TargetDate      *string
	ClearTargetDate bool
	Status          *string

	AddSuccessCriteria    []string
	RemoveSuccessCriteria []string
	AddLabels             []string
	RemoveLabels          []string
}

// UpdateResult reports a completed update.
type UpdateResult struct {
	Goal     Goal     `json:"goal"`
	Before   Goal     `json:"-"`
	Changes  []string `json:"changes"`
	Warnings []string `json:"warnings"`
}

// Update changes a goal's record.
func (s *Service) Update(reference string, opts UpdateOptions) (UpdateResult, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return UpdateResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return UpdateResult{}, err
	}

	current, err := s.repo.Find(reference)
	if err != nil {
		return UpdateResult{}, err
	}

	result := UpdateResult{Before: current, Warnings: []string{}}
	updated := current

	if opts.Title != nil && *opts.Title != current.Title {
		title := strings.TrimSpace(*opts.Title)
		if title == "" {
			return UpdateResult{}, fmt.Errorf("%w: title cannot be empty", ErrInvalidGoal)
		}
		updated.Title = title
		result.Changes = append(result.Changes, "title")
	}
	if opts.Slug != nil && *opts.Slug != current.Slug {
		slug := strings.TrimSpace(*opts.Slug)
		if !ValidSlug(slug) {
			return UpdateResult{}, fmt.Errorf("%w: slug %q is unsafe", ErrInvalidGoal, slug)
		}
		taken, err := s.repo.SlugTaken(slug, current.ID)
		if err != nil {
			return UpdateResult{}, err
		}
		if taken {
			return UpdateResult{}, fmt.Errorf("%w: %q is already used by an open goal", ErrDuplicateSlug, slug)
		}
		updated.Slug = slug
		result.Changes = append(result.Changes, "slug")
	}
	if opts.Description != nil && *opts.Description != current.Description {
		updated.Description = strings.TrimSpace(*opts.Description)
		result.Changes = append(result.Changes, "description")
	}
	if opts.Priority != nil {
		priority, err := ParsePriority(strings.TrimSpace(*opts.Priority))
		if err != nil {
			return UpdateResult{}, err
		}
		if priority != current.Priority {
			updated.Priority = priority
			result.Changes = append(result.Changes, "priority")
		}
	}

	switch {
	case opts.ClearOwner && current.Owner.Type == OwnerAgent:
		updated.Owner = Owner{Type: OwnerHuman}
		result.Changes = append(result.Changes, "owner")
	case opts.OwnerAgent != nil && strings.TrimSpace(*opts.OwnerAgent) != "":
		owner, err := s.resolveOwner(*opts.OwnerAgent)
		if err != nil {
			return UpdateResult{}, err
		}
		if owner.ID != current.Owner.AgentID {
			updated.Owner = Owner{Type: OwnerAgent, AgentID: owner.ID}
			result.Changes = append(result.Changes, "owner")
		}
	}

	if opts.Milestone != nil && *opts.Milestone != current.Timeframe.Milestone {
		updated.Timeframe.Milestone = strings.TrimSpace(*opts.Milestone)
		result.Changes = append(result.Changes, "milestone")
	}
	if opts.Sprint != nil && *opts.Sprint != current.Timeframe.Sprint {
		updated.Timeframe.Sprint = *opts.Sprint
		result.Changes = append(result.Changes, "sprint")
	}
	switch {
	case opts.ClearTargetDate && current.Timeframe.TargetDate != nil:
		updated.Timeframe.TargetDate = nil
		result.Changes = append(result.Changes, "target_date")
	case opts.TargetDate != nil && strings.TrimSpace(*opts.TargetDate) != "":
		target, err := time.Parse("2006-01-02", strings.TrimSpace(*opts.TargetDate))
		if err != nil {
			return UpdateResult{}, fmt.Errorf("%w: target date %q is not YYYY-MM-DD", ErrInvalidGoal, *opts.TargetDate)
		}
		updated.Timeframe.TargetDate = &target
		result.Changes = append(result.Changes, "target_date")
	}

	if opts.Status != nil {
		status, err := ParseStatus(strings.TrimSpace(*opts.Status))
		if err != nil {
			return UpdateResult{}, err
		}
		if status != current.Status {
			if err := CanTransition(current.Status, status); err != nil {
				return UpdateResult{}, err
			}
			updated.Status = status
			if status == StatusAchieved || status == StatusCancelled {
				closedAt := s.clock.Now().UTC()
				updated.ClosedAt = &closedAt
			}
			result.Changes = append(result.Changes, "status")
		}
	}

	if len(opts.AddSuccessCriteria) > 0 || len(opts.RemoveSuccessCriteria) > 0 {
		next := Remove(Merge(current.SuccessCriteria, opts.AddSuccessCriteria), opts.RemoveSuccessCriteria)
		if strings.Join(next, "\x00") != strings.Join(current.SuccessCriteria, "\x00") {
			updated.SuccessCriteria = next
			result.Changes = append(result.Changes, "success_criteria")
		}
	}
	if len(opts.AddLabels) > 0 || len(opts.RemoveLabels) > 0 {
		next := Remove(Merge(current.Labels, opts.AddLabels), opts.RemoveLabels)
		if strings.Join(next, "\x00") != strings.Join(current.Labels, "\x00") {
			updated.Labels = next
			result.Changes = append(result.Changes, "labels")
		}
	}

	if len(result.Changes) == 0 {
		result.Goal = current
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

	result.Goal = updated
	if containsChange(result.Changes, "status") {
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   fmt.Sprintf("%s is now %s", updated.Title, updated.Status),
			Content: fmt.Sprintf("%q moved from %s to %s.", updated.Title, current.Status, updated.Status),
			Tags:    []string{"goal", "lifecycle"},
			Source:  memory.SourceAgent,
		})
	}
	return result, nil
}

// CloseOptions describes how to close a goal.
type CloseOptions struct {
	Status Status // achieved or cancelled
	Reason string
	Force  bool
}

// CloseResult reports a completed close, including any tasks left unfinished.
type CloseResult struct {
	Goal       Goal     `json:"goal"`
	Unfinished int      `json:"unfinished_tasks"`
	Warnings   []string `json:"warnings"`
}

// UnfinishedTasksFunc counts a goal's tasks that are neither completed nor
// cancelled. Injected rather than imported, so the goal package does not
// depend on the task package.
type UnfinishedTasksFunc func(goalID string) (int, error)

// Close ends a goal's lifecycle as achieved or cancelled.
func (s *Service) Close(reference string, opts CloseOptions, unfinished UnfinishedTasksFunc) (CloseResult, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return CloseResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return CloseResult{}, err
	}

	current, err := s.repo.Find(reference)
	if err != nil {
		return CloseResult{}, err
	}

	status := opts.Status
	if status == "" {
		status = StatusAchieved
	}
	if status != StatusAchieved && status != StatusCancelled {
		return CloseResult{}, fmt.Errorf("%w: close status must be achieved or cancelled, got %q", ErrInvalidGoal, status)
	}
	if err := CanTransition(current.Status, status); err != nil {
		return CloseResult{}, err
	}

	result := CloseResult{Warnings: []string{}}

	if status == StatusAchieved && unfinished != nil {
		count, err := unfinished(current.ID)
		if err != nil {
			return CloseResult{}, err
		}
		result.Unfinished = count
		if count > 0 && !opts.Force {
			return CloseResult{}, fmt.Errorf("%w: %d task(s) are not completed or cancelled; use --force",
				ErrUnfinishedTasks, count)
		}
		if count > 0 {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("closed with %d unfinished task(s)", count))
		}
	}

	closedAt := s.clock.Now().UTC()
	updated := current
	updated.Status = status
	updated.ClosedAt = &closedAt
	updated.UpdatedAt = closedAt

	if err := Validate(updated); err != nil {
		return CloseResult{}, err
	}
	if err := s.repo.Save(updated); err != nil {
		return CloseResult{}, err
	}
	result.Goal = updated

	reason := strings.TrimSpace(opts.Reason)
	content := fmt.Sprintf("%q was closed as %s.", updated.Title, status)
	if reason != "" {
		content += " Reason: " + reason
	}
	s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
		Title:   fmt.Sprintf("%s goal %s", updated.Title, status),
		Content: content,
		Tags:    []string{"goal", string(status)},
		Source:  memory.SourceAgent,
	})
	return result, nil
}

func containsChange(changes []string, name string) bool {
	for _, c := range changes {
		if c == name {
			return true
		}
	}
	return false
}
