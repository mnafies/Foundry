package task

import (
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
)

// RequestReview transitions a task into in_review, requiring it already
// carries a reviewer.
func (s *Service) RequestReview(reference string) (Task, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Task{}, err
	}
	t, err := s.repo.Find(reference)
	if err != nil {
		return Task{}, err
	}
	if t.Review.ReviewerAgentID == "" {
		return Task{}, fmt.Errorf("%w: %s has no reviewer assigned", ErrReviewerRequired, t.ID)
	}
	if err := CanTransition(t.Status, StatusInReview); err != nil {
		return Task{}, err
	}

	t.Status = StatusInReview
	t.Review.Status = ReviewPending
	t.UpdatedAt = s.clock.Now().UTC()

	if err := Validate(t); err != nil {
		return Task{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return Task{}, err
	}
	return t, nil
}

// ApproveReviewOptions describes an approval.
type ApproveReviewOptions struct {
	Reviewer string
	Summary  string
}

// ApproveReview records an approving review. The task stays in_review until
// an explicit "foundry task complete".
func (s *Service) ApproveReview(reference string, opts ApproveReviewOptions) (Task, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Task{}, err
	}
	t, err := s.repo.Find(reference)
	if err != nil {
		return Task{}, err
	}
	if t.Status != StatusInReview {
		return Task{}, fmt.Errorf("%w: %s is not in review", ErrInvalidTransition, t.ID)
	}

	reviewer, err := s.resolveReviewer(t, opts.Reviewer)
	if err != nil {
		return Task{}, err
	}

	now := s.clock.Now().UTC()
	t.Review.ReviewerAgentID = reviewer.ID
	t.Review.Status = ReviewApproved
	t.Review.Summary = strings.TrimSpace(opts.Summary)
	t.Review.ReviewedAt = &now
	t.UpdatedAt = now

	if err := Validate(t); err != nil {
		return Task{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return Task{}, err
	}
	return t, nil
}

// RejectReviewOptions describes a rejection.
type RejectReviewOptions struct {
	Reviewer string
	Reason   string
}

// RejectReview returns a task to in_progress with the review's concerns
// recorded.
func (s *Service) RejectReview(reference string, opts RejectReviewOptions) (Task, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Task{}, err
	}
	t, err := s.repo.Find(reference)
	if err != nil {
		return Task{}, err
	}
	if t.Status != StatusInReview {
		return Task{}, fmt.Errorf("%w: %s is not in review", ErrInvalidTransition, t.ID)
	}

	reviewer, err := s.resolveReviewer(t, opts.Reviewer)
	if err != nil {
		return Task{}, err
	}
	reason := strings.TrimSpace(opts.Reason)
	if reason == "" {
		return Task{}, fmt.Errorf("%w: a rejection reason is required", ErrInvalidTask)
	}

	now := s.clock.Now().UTC()
	t.Review.ReviewerAgentID = reviewer.ID
	t.Review.Status = ReviewRejected
	t.Review.Summary = reason
	t.Review.ReviewedAt = &now
	t.Status = StatusInProgress
	t.UpdatedAt = now

	if err := Validate(t); err != nil {
		return Task{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return Task{}, err
	}
	return t, nil
}

// resolveReviewer validates the acting reviewer: it must resolve to an agent,
// and it must not be the task's sole implementer, so review stays a separate
// act from doing the work.
func (s *Service) resolveReviewer(t Task, reference string) (agent.Agent, error) {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		reference = t.Review.ReviewerAgentID
	}
	if reference == "" {
		return agent.Agent{}, fmt.Errorf("%w: %s has no reviewer to act as; pass --reviewer", ErrReviewerRequired, t.ID)
	}
	reviewer, err := s.resolveAgent(reference)
	if err != nil {
		return agent.Agent{}, err
	}
	if len(t.Assignment.AgentIDs) == 1 && t.Assignment.AgentIDs[0] == reviewer.ID {
		return agent.Agent{}, fmt.Errorf("%w: %s is the task's only implementer and cannot also review it",
			ErrReviewerNotEligible, reviewer.Name)
	}
	return reviewer, nil
}
