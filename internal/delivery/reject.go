package delivery

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/task"
)

// RejectOptions describes a review rejection.
type RejectOptions struct {
	Reviewer string
	Summary  string
	Approve  bool
}

// RejectResult reports a completed rejection.
type RejectResult struct {
	Delivery Delivery `json:"delivery"`
	Warnings []string `json:"warnings"`
}

// Reject records a rejecting review: for an agent reviewer, through the
// task service (task.Service.RejectReview, which returns the task to
// in_progress); for a human reviewer, the task was never moved out of
// in_progress in the first place, so there is nothing to undo there. The
// run and its evidence are untouched either way — a rejection is a
// judgment about the work, not a reason to discard it.
func (s *Service) Reject(ctx context.Context, ref string, opts RejectOptions) (RejectResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return RejectResult{}, err
	}
	if cfg.Approval.RequireReviewApproval && !opts.Approve {
		return RejectResult{}, fmt.Errorf("%w: pass --approve to record this rejection", ErrApprovalRequired)
	}

	d, err := s.repo.Find(ref)
	if err != nil {
		return RejectResult{}, err
	}
	result := RejectResult{Warnings: []string{}}

	if d.Status == StatusChangesRequested {
		result.Warnings = append(result.Warnings, "delivery already has changes requested")
		result.Delivery = d
		return result, nil
	}
	if d.Status != StatusInReview {
		return RejectResult{}, fmt.Errorf("%w: delivery %s is %s, not in_review", ErrInvalidTransition, d.ID, d.Status)
	}

	summary := strings.TrimSpace(opts.Summary)
	if summary == "" {
		return RejectResult{}, fmt.Errorf("%w: pass --summary explaining what needs to change", ErrSummaryRequired)
	}
	reviewer := strings.TrimSpace(opts.Reviewer)
	if reviewer == "" {
		reviewer = d.Review.ReviewerID
	}

	if !d.Review.HumanReview {
		if _, err := s.tasks.RejectReview(d.TaskID, task.RejectReviewOptions{Reviewer: reviewer, Reason: summary}); err != nil {
			return RejectResult{}, err
		}
	}

	now := s.clock.Now().UTC()
	d.Review.Status = "rejected"
	d.Review.RejectedAt = &now
	d.Review.Summary = summary
	d.Status = StatusChangesRequested
	d.UpdatedAt = now
	if err := s.repo.Save(d); err != nil {
		return RejectResult{}, err
	}

	dir, err := s.repo.DeliveryDir(d.ID)
	if err != nil {
		return RejectResult{}, err
	}
	_ = AppendEvent(dir, Event{Time: now, Type: "changes_requested", ReviewerID: reviewer, TaskID: d.TaskID, Message: summary})

	rt, rtErr := s.runtime()
	if rtErr == nil {
		s.rememberOnceForDelivery(rt, &result.Warnings, memory.Fact, d.ID, memory.Input{
			Title:   "Review rejected with material reason",
			Content: fmt.Sprintf("Delivery %s (task %s) had changes requested: %s", d.ID, d.TaskID, summary),
			Tags:    []string{"delivery", "review", "rejected"},
			Source:  memory.SourceAgent,
		})
	}

	result.Delivery = d
	return result, nil
}
