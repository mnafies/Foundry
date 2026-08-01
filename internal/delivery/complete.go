package delivery

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/task"
)

// CompleteOptions describes a delivery completion request.
type CompleteOptions struct {
	Approve     bool
	Accept      bool
	CompletedBy string
	Summary     string
	Evidence    []string
}

// CompleteResult reports a completed delivery completion.
type CompleteResult struct {
	Delivery Delivery `json:"delivery"`
	Warnings []string `json:"warnings"`
}

// Complete finishes a verified, reviewed delivery by calling the existing
// task completion service — it never edits task YAML directly. --accept is
// the human's explicit confirmation that acceptance criteria are met;
// Foundry never infers that from a passing verification.
func (s *Service) Complete(ctx context.Context, ref string, opts CompleteOptions) (CompleteResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return CompleteResult{}, err
	}
	if cfg.Approval.RequireCompletionApproval && !opts.Approve {
		return CompleteResult{}, fmt.Errorf("%w: pass --approve to complete this delivery", ErrApprovalRequired)
	}

	d, err := s.repo.Find(ref)
	if err != nil {
		return CompleteResult{}, err
	}
	result := CompleteResult{Warnings: []string{}}

	if d.Status == StatusCompleted {
		result.Warnings = append(result.Warnings, "delivery already completed")
		result.Delivery = d
		return result, nil
	}
	if d.Status != StatusVerified {
		return CompleteResult{}, fmt.Errorf("%w: delivery %s is %s, not verified", ErrIntegrationNotVerified, d.ID, d.Status)
	}
	if !opts.Accept {
		return CompleteResult{}, fmt.Errorf("%w: pass --accept to confirm acceptance criteria are met", ErrAcceptanceConfirmationRequired)
	}
	if cfg.Completion.RequireReviewApproved && d.Review.Status != "approved" {
		return CompleteResult{}, fmt.Errorf("%w: delivery %s review is %s", ErrReviewApprovalRequired, d.ID, d.Review.Status)
	}
	if cfg.Completion.RequireIntegrationVerified && d.Verification.Status != "verified" {
		return CompleteResult{}, fmt.Errorf("%w: delivery %s", ErrIntegrationNotVerified, d.ID)
	}
	summary := strings.TrimSpace(opts.Summary)
	if cfg.Completion.RequireCompletionSummary && summary == "" {
		return CompleteResult{}, fmt.Errorf("%w: pass --summary", ErrSummaryRequired)
	}

	entries := []string{
		fmt.Sprintf("Run %s work outcome %s", d.RunID, d.Evidence.WorkOutcome),
		fmt.Sprintf("Delivery %s review %s", d.ID, d.Review.Status),
		fmt.Sprintf("Source commit %s", d.Source.HeadCommit),
	}
	if d.Target.IntegrationCommit != "" {
		entries = append(entries, fmt.Sprintf("Integration commit %s", d.Target.IntegrationCommit))
	}
	entries = append(entries,
		fmt.Sprintf("Changed files %d", len(d.Evidence.ChangedFiles)),
		fmt.Sprintf("Recorded tests %d", len(d.Verification.Tests)+len(d.Evidence.RecordedTests)),
	)
	entries = append(entries, opts.Evidence...)

	completedBy := strings.TrimSpace(opts.CompletedBy)
	if completedBy == "" {
		completedBy = "human"
	}

	shown, err := s.tasks.Show(d.TaskID)
	if err != nil {
		return CompleteResult{}, err
	}
	if shown.Task.Status != task.StatusCompleted {
		// A human-reviewed delivery never moves its task into task-level
		// review (see Submit's doc comment: internal/task's review lifecycle
		// is agent-only), so task.Complete's own review gate can never be
		// satisfied for it. The delivery's own review approval — already
		// required above via cfg.Completion.RequireReviewApproved — is the
		// authoritative check in that case, so it is safe to bypass task's.
		if _, err := s.tasks.Complete(d.TaskID, task.CompleteOptions{
			Summary: summary, Evidence: entries, CompletedBy: completedBy, Accept: true,
			Force: d.Review.HumanReview,
		}); err != nil {
			return CompleteResult{}, err
		}
	}

	now := s.clock.Now().UTC()
	d.Completion = CompletionState{Status: "completed", CompletedAt: &now, CompletedBy: completedBy, Summary: summary}
	d.Status = StatusCompleted
	d.UpdatedAt = now
	if err := s.repo.Save(d); err != nil {
		return CompleteResult{}, err
	}

	dir, err := s.repo.DeliveryDir(d.ID)
	if err == nil {
		_ = AppendEvent(dir, Event{Time: now, Type: "completed", TaskID: d.TaskID})
	}

	if rt, rtErr := s.runtime(); rtErr == nil {
		s.rememberOnceForDelivery(rt, &result.Warnings, memory.Fact, d.ID, memory.Input{
			Title:   "Task completed through delivery",
			Content: fmt.Sprintf("Delivery %s completed task %s: %s", d.ID, d.TaskID, summary),
			Tags:    []string{"delivery", "completion"},
			Source:  memory.SourceAgent,
		})
	}

	result.Delivery = d
	return result, nil
}
