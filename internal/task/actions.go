package task

import (
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/memory"
)

// StartOptions describes a request to begin work on a task.
type StartOptions struct {
	Agent string
	Force bool
}

// StartResult reports a completed start.
type StartResult struct {
	Task     Task     `json:"task"`
	Warnings []string `json:"warnings"`
}

// Start transitions a task into in_progress.
func (s *Service) Start(reference string, opts StartOptions) (StartResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return StartResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return StartResult{}, err
	}

	t, err := s.repo.Find(reference)
	if err != nil {
		return StartResult{}, err
	}
	result := StartResult{Warnings: []string{}}

	if t.Status != StatusReady && t.Status != StatusAssigned {
		return StartResult{}, fmt.Errorf("%w: %s must be ready or assigned to start, not %s", ErrInvalidTransition, t.ID, t.Status)
	}

	tasks, err := s.repo.LoadAll()
	if err != nil {
		return StartResult{}, err
	}
	if ready, reasons := Readiness(t, tasks); !ready && !opts.Force {
		return StartResult{}, fmt.Errorf("%w: %s: %s", ErrDependenciesIncomplete, t.ID, strings.Join(reasons, "; "))
	}

	if reference := strings.TrimSpace(opts.Agent); reference != "" {
		candidate, err := s.resolveAgent(reference)
		if err != nil {
			return StartResult{}, err
		}
		if !t.HasAssignee(candidate.ID) {
			return StartResult{}, fmt.Errorf("%w: %s is not assigned to %s", ErrAssigneeRequired, candidate.Name, t.ID)
		}
	}
	if cfg.Defaults.RequireAgentForStart && len(t.Assignment.AgentIDs) == 0 && !opts.Force {
		return StartResult{}, fmt.Errorf("%w: %s has no assignee", ErrAssigneeRequired, t.ID)
	}

	if err := CanTransition(t.Status, StatusInProgress); err != nil {
		return StartResult{}, err
	}

	now := s.clock.Now().UTC()
	t.Status = StatusInProgress
	t.StartedAt = &now
	t.UpdatedAt = now

	if err := Validate(t); err != nil {
		return StartResult{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return StartResult{}, err
	}
	s.syncProjectState(rt)
	result.Task = t
	return result, nil
}

// BlockOptions describes why a task is blocked.
type BlockOptions struct {
	Reason string
}

// Block transitions an active task into blocked.
func (s *Service) Block(reference string, opts BlockOptions) (Task, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Task{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return Task{}, err
	}

	t, err := s.repo.Find(reference)
	if err != nil {
		return Task{}, err
	}
	reason := strings.TrimSpace(opts.Reason)
	if reason == "" {
		return Task{}, fmt.Errorf("%w: a reason is required", ErrInvalidTask)
	}
	if err := CanTransition(t.Status, StatusBlocked); err != nil {
		return Task{}, err
	}

	now := s.clock.Now().UTC()
	previous := t.Status
	t.Blocker = Blocker{Reason: reason, BlockedAt: &now, PreviousStatus: previous}
	t.Status = StatusBlocked
	t.UpdatedAt = now

	if err := Validate(t); err != nil {
		return Task{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return Task{}, err
	}
	s.syncProjectState(rt)

	var warnings []string
	s.remember(rt, &warnings, memory.Fact, memory.Input{
		Title:   fmt.Sprintf("%s blocked", t.Title),
		Content: fmt.Sprintf("%q is blocked: %s", t.Title, reason),
		Tags:    []string{"task", "blocked"},
		Source:  memory.SourceAgent,
	})
	return t, nil
}

// UnblockOptions describes how to resume a blocked task.
type UnblockOptions struct {
	Status Status // assigned or in_progress; defaults to in_progress
}

// Unblock clears a task's blocker and resumes it.
func (s *Service) Unblock(reference string, opts UnblockOptions) (Task, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Task{}, err
	}
	t, err := s.repo.Find(reference)
	if err != nil {
		return Task{}, err
	}
	if t.Status != StatusBlocked {
		return Task{}, fmt.Errorf("%w: %s is not blocked", ErrInvalidTransition, t.ID)
	}

	target := opts.Status
	if target == "" {
		target = StatusInProgress
	}
	if target != StatusAssigned && target != StatusInProgress {
		return Task{}, fmt.Errorf("%w: unblock target must be assigned or in_progress", ErrInvalidTask)
	}
	if target == StatusInProgress && len(t.Assignment.AgentIDs) == 0 {
		return Task{}, fmt.Errorf("%w: %s has no assignee", ErrAssigneeRequired, t.ID)
	}

	tasks, err := s.repo.LoadAll()
	if err != nil {
		return Task{}, err
	}
	if ready, reasons := Readiness(t, tasks); !ready {
		return Task{}, fmt.Errorf("%w: %s: %s", ErrDependenciesIncomplete, t.ID, strings.Join(reasons, "; "))
	}

	if err := CanTransition(t.Status, target); err != nil {
		return Task{}, err
	}

	t.Status = target
	t.Blocker = Blocker{}
	t.UpdatedAt = s.clock.Now().UTC()

	if err := Validate(t); err != nil {
		return Task{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return Task{}, err
	}
	if rt, err := s.runtime(); err == nil {
		s.syncProjectState(rt)
	}
	return t, nil
}

// CompleteOptions describes a completion request.
type CompleteOptions struct {
	Summary     string
	Evidence    []string
	CompletedBy string
	Accept      bool
	Force       bool
}

// CompleteResult reports a completed completion.
type CompleteResult struct {
	Task     Task     `json:"task"`
	Warnings []string `json:"warnings"`
}

// Complete marks a task done.
func (s *Service) Complete(reference string, opts CompleteOptions) (CompleteResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return CompleteResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return CompleteResult{}, err
	}

	t, err := s.repo.Find(reference)
	if err != nil {
		return CompleteResult{}, err
	}
	result := CompleteResult{Warnings: []string{}}

	if t.Status != StatusInProgress && t.Status != StatusInReview {
		return CompleteResult{}, fmt.Errorf("%w: %s must be in_progress or in_review to complete, not %s",
			ErrInvalidTransition, t.ID, t.Status)
	}
	if t.Review.Required && t.Status != StatusInReview && !opts.Force {
		return CompleteResult{}, fmt.Errorf("%w: %s requires review; run \"foundry task review request\" first",
			ErrReviewerRequired, t.ID)
	}
	if t.Status == StatusInReview && t.Review.Status != ReviewApproved && !opts.Force {
		return CompleteResult{}, fmt.Errorf("%w: %s's review is %s, not approved", ErrReviewerRequired, t.ID, t.Review.Status)
	}

	summary := strings.TrimSpace(opts.Summary)
	if summary == "" {
		return CompleteResult{}, fmt.Errorf("%w: a completion summary is required", ErrInvalidTask)
	}
	if cfg.Completion.RequireAllAcceptanceCriteria && len(t.AcceptanceCriteria) > 0 && !opts.Accept && !opts.Force {
		return CompleteResult{}, fmt.Errorf("%w: pass --accept to confirm all acceptance criteria are met", ErrAcceptanceIncomplete)
	}

	if opts.Force {
		result.Warnings = append(result.Warnings, "completed with --force: policy checks were overridden")
	}

	now := s.clock.Now().UTC()
	t.Status = StatusCompleted
	t.CompletedAt = &now
	t.UpdatedAt = now
	t.Result = Result{
		Summary:     summary,
		Evidence:    Merge(nil, opts.Evidence),
		CompletedBy: strings.TrimSpace(opts.CompletedBy),
		CompletedAt: &now,
	}

	if err := Validate(t); err != nil {
		return CompleteResult{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return CompleteResult{}, err
	}
	s.syncProjectState(rt)
	result.Task = t

	if t.Priority == PriorityCritical || t.Priority == PriorityHigh {
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   fmt.Sprintf("%s completed", t.Title),
			Content: fmt.Sprintf("%q completed: %s", t.Title, summary),
			Tags:    []string{"task", "completed"},
			Source:  memory.SourceAgent,
		})
	}
	return result, nil
}

// CancelOptions describes a cancellation request.
type CancelOptions struct {
	Reason string
	Force  bool
}

// CancelResult reports a completed cancellation, including any active
// dependents it affected.
type CancelResult struct {
	Task              Task     `json:"task"`
	BlockedDependents []Task   `json:"blocked_dependents,omitempty"`
	Warnings          []string `json:"warnings"`
}

// Cancel ends a task's lifecycle without completing it.
func (s *Service) Cancel(reference string, opts CancelOptions) (CancelResult, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return CancelResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return CancelResult{}, err
	}

	found, err := s.repo.Find(reference)
	if err != nil {
		return CancelResult{}, err
	}

	// Find loads a single file, which never carries the derived "blocks"
	// relationship (only LoadAll populates it across the whole store); reload
	// the same task from the indexed set so Dependencies.Blocks is populated
	// before it's used below.
	tasks, err := s.repo.LoadAll()
	if err != nil {
		return CancelResult{}, err
	}
	index := byID(tasks)
	t, ok := index[found.ID]
	if !ok {
		t = found
	}

	if err := CanTransition(t.Status, StatusCancelled); err != nil {
		return CancelResult{}, err
	}

	var activeDependents []Task
	for _, dependentID := range t.Dependencies.Blocks {
		if dependent, ok := index[dependentID]; ok && dependent.Status.Active() {
			activeDependents = append(activeDependents, dependent)
		}
	}
	if len(activeDependents) > 0 && !opts.Force {
		names := make([]string, 0, len(activeDependents))
		for _, d := range activeDependents {
			names = append(names, d.Title)
		}
		return CancelResult{}, fmt.Errorf("%w: %d active task(s) depend on %s: %s; use --force",
			ErrActiveDependents, len(activeDependents), t.ID, strings.Join(names, ", "))
	}

	now := s.clock.Now().UTC()
	t.Status = StatusCancelled
	t.CancelledAt = &now
	t.UpdatedAt = now

	if err := Validate(t); err != nil {
		return CancelResult{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return CancelResult{}, err
	}
	s.syncProjectState(rt)

	result := CancelResult{Task: t, Warnings: []string{}}

	for _, dependent := range activeDependents {
		if dependent.Status == StatusBlocked {
			continue
		}
		blockedAt := now
		dependent.Blocker = Blocker{
			Reason:         fmt.Sprintf("dependency %q was cancelled", t.Title),
			BlockedAt:      &blockedAt,
			PreviousStatus: dependent.Status,
		}
		dependent.Status = StatusBlocked
		dependent.UpdatedAt = now
		if err := s.repo.Save(dependent); err != nil {
			return CancelResult{}, err
		}
		result.BlockedDependents = append(result.BlockedDependents, dependent)
	}

	reason := strings.TrimSpace(opts.Reason)
	content := fmt.Sprintf("%q was cancelled.", t.Title)
	if reason != "" {
		content += " Reason: " + reason
	}
	s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
		Title:   fmt.Sprintf("%s cancelled", t.Title),
		Content: content,
		Tags:    []string{"task", "cancelled"},
		Source:  memory.SourceAgent,
	})
	return result, nil
}
