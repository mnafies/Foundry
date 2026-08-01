package delivery

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/task"
)

// SubmitOptions describes a request to submit a delivery for review.
type SubmitOptions struct {
	Approve  bool
	Summary  string
	Reviewer string
}

// SubmitResult reports a completed submission.
type SubmitResult struct {
	Delivery Delivery `json:"delivery"`
	Warnings []string `json:"warnings"`
}

// Submit moves a prepared (or changes-requested) delivery into review. For
// an agent reviewer, it requests review through the existing task service
// (task.Service.RequestReview) — it never edits the task file directly.
// For a human reviewer, the task's own review subsystem has no path to
// model that (internal/task's review lifecycle is agent-only), so the task
// itself is left exactly as it is; the delivery's own review.yaml is the
// authoritative record of a human review's progress in that case, clearly
// marked HumanReview so every later step (approve, complete) knows not to
// look for task-level review state.
func (s *Service) Submit(ctx context.Context, ref string, opts SubmitOptions) (SubmitResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return SubmitResult{}, err
	}
	if cfg.Approval.RequireSubmitApproval && !opts.Approve {
		return SubmitResult{}, fmt.Errorf("%w: pass --approve to submit this delivery", ErrApprovalRequired)
	}

	d, err := s.repo.Find(ref)
	if err != nil {
		return SubmitResult{}, err
	}
	result := SubmitResult{Warnings: []string{}}

	if d.Status == StatusInReview || d.Status == StatusSubmitted {
		result.Warnings = append(result.Warnings, "delivery already submitted")
		result.Delivery = d
		return result, nil
	}
	if d.Status != StatusPrepared && d.Status != StatusChangesRequested {
		return SubmitResult{}, fmt.Errorf("%w: delivery %s is %s, not prepared or changes_requested", ErrInvalidTransition, d.ID, d.Status)
	}

	r, err := s.runs.Show(d.RunID)
	if err != nil {
		return SubmitResult{}, err
	}
	if r.Result.Outcome != run.OutcomeSucceeded {
		return SubmitResult{}, fmt.Errorf("%w: run %s work outcome is now %s", ErrRunNotDeliverable, r.ID, r.Result.Outcome)
	}

	shown, err := s.tasks.Show(d.TaskID)
	if err != nil {
		return SubmitResult{}, err
	}
	t := shown.Task
	if t.Status != task.StatusInProgress {
		return SubmitResult{}, fmt.Errorf("%w: task %s is %s, not in_progress", ErrTaskNotReviewable, t.ID, t.Status)
	}

	reviewer := strings.TrimSpace(opts.Reviewer)
	if reviewer == "" {
		reviewer = d.Review.ReviewerID
	}
	humanReview := reviewer == "" || reviewer == "human"
	if humanReview && !cfg.Review.AllowHumanReviewer {
		return SubmitResult{}, fmt.Errorf("%w: human reviewers are disabled by config; pass --reviewer <agent>", ErrReviewerMismatch)
	}

	if !humanReview {
		if reviewer != t.Review.ReviewerAgentID {
			ref := reviewer
			if _, err := s.tasks.Update(t.ID, task.UpdateOptions{Reviewer: &ref}); err != nil {
				return SubmitResult{}, err
			}
		}
		if _, err := s.tasks.RequestReview(t.ID); err != nil {
			return SubmitResult{}, err
		}
	}

	now := s.clock.Now().UTC()
	d.Review.ReviewerID = reviewer
	d.Review.HumanReview = humanReview
	d.Review.RequestedAt = &now
	d.Review.Status = "pending"
	d.Status = StatusInReview
	d.UpdatedAt = now
	if err := s.repo.Save(d); err != nil {
		return SubmitResult{}, err
	}

	dir, err := s.repo.DeliveryDir(d.ID)
	if err != nil {
		return SubmitResult{}, err
	}
	_ = AppendEvent(dir, Event{Time: now, Type: "submitted", ReviewerID: reviewer, TaskID: t.ID})

	result.Delivery = d
	return result, nil
}
