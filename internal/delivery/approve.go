package delivery

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/task"
)

// ApproveOptions describes a review approval.
type ApproveOptions struct {
	Reviewer string
	Summary  string
	Approve  bool
}

// ApproveResult reports a completed approval.
type ApproveResult struct {
	Delivery Delivery `json:"delivery"`
	Warnings []string `json:"warnings"`
}

// Approve records an approving review. For an agent reviewer, this calls
// the existing task review service (task.Service.ApproveReview) — the
// task's own Review.Status becomes approved, but its Status stays
// in_review until an explicit "foundry delivery complete". For a human
// reviewer, the approval is recorded only in the delivery's own
// review.yaml — it is always a human assertion that review happened, never
// a claim that a provider executed a review.
func (s *Service) Approve(ctx context.Context, ref string, opts ApproveOptions) (ApproveResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return ApproveResult{}, err
	}
	if cfg.Approval.RequireReviewApproval && !opts.Approve {
		return ApproveResult{}, fmt.Errorf("%w: pass --approve to record this review", ErrApprovalRequired)
	}

	d, err := s.repo.Find(ref)
	if err != nil {
		return ApproveResult{}, err
	}
	result := ApproveResult{Warnings: []string{}}

	if d.Status == StatusApproved {
		result.Warnings = append(result.Warnings, "delivery already approved")
		result.Delivery = d
		return result, nil
	}
	if d.Status != StatusInReview {
		return ApproveResult{}, fmt.Errorf("%w: delivery %s is %s, not in_review", ErrInvalidTransition, d.ID, d.Status)
	}

	reviewer := strings.TrimSpace(opts.Reviewer)
	if reviewer == "" {
		reviewer = d.Review.ReviewerID
	}
	if reviewer == "" {
		return ApproveResult{}, fmt.Errorf("%w: pass --reviewer", ErrReviewerMismatch)
	}
	if cfg.Review.RequireAssignedReviewer && d.Review.ReviewerID != "" && reviewer != d.Review.ReviewerID {
		return ApproveResult{}, fmt.Errorf("%w: delivery %s was submitted to %q, not %q", ErrReviewerMismatch, d.ID, d.Review.ReviewerID, reviewer)
	}
	summary := strings.TrimSpace(opts.Summary)
	if cfg.Review.RequireSummary && summary == "" {
		return ApproveResult{}, fmt.Errorf("%w: pass --summary", ErrSummaryRequired)
	}

	humanReview := d.Review.HumanReview || reviewer == "human"
	if humanReview && !cfg.Review.AllowHumanReviewer {
		return ApproveResult{}, fmt.Errorf("%w: human reviewers are disabled by config", ErrReviewerMismatch)
	}

	if !humanReview {
		if _, err := s.tasks.ApproveReview(d.TaskID, task.ApproveReviewOptions{Reviewer: reviewer, Summary: summary}); err != nil {
			return ApproveResult{}, err
		}
	}

	now := s.clock.Now().UTC()
	d.Review.Status = "approved"
	d.Review.ReviewerID = reviewer
	d.Review.HumanReview = humanReview
	d.Review.Summary = summary
	d.Review.ApprovedAt = &now
	d.Status = StatusApproved
	d.UpdatedAt = now
	if err := s.repo.Save(d); err != nil {
		return ApproveResult{}, err
	}

	dir, err := s.repo.DeliveryDir(d.ID)
	if err != nil {
		return ApproveResult{}, err
	}
	_ = AppendEvent(dir, Event{Time: now, Type: "approved", ReviewerID: reviewer, TaskID: d.TaskID})

	result.Delivery = d
	return result, nil
}
