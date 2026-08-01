package delivery

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/run"
)

// AbortOptions describes a delivery abort request.
type AbortOptions struct {
	Approve         bool
	Reason          string
	CleanupWorktree bool
}

// AbortResult reports a completed abort.
type AbortResult struct {
	Delivery Delivery `json:"delivery"`
	Warnings []string `json:"warnings"`
}

// Abort marks a delivery as abandoned. It never cancels the task, never
// deletes the source branch, and never discards the run's changes;
// --cleanup-worktree only removes the worktree (via the existing run
// cleanup service) when that is safe to do without losing unintegrated
// data — an integrated delivery's changes already live on the target
// branch, and an unintegrated one's still live on the source branch either
// way.
func (s *Service) Abort(ctx context.Context, ref string, opts AbortOptions) (AbortResult, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return AbortResult{}, err
	}
	if !opts.Approve {
		return AbortResult{}, fmt.Errorf("%w: pass --approve to abort this delivery", ErrApprovalRequired)
	}
	reason := strings.TrimSpace(opts.Reason)
	if reason == "" {
		return AbortResult{}, fmt.Errorf("%w: pass --reason", ErrReasonRequired)
	}

	d, err := s.repo.Find(ref)
	if err != nil {
		return AbortResult{}, err
	}
	result := AbortResult{Warnings: []string{}}

	if d.Status == StatusAborted {
		result.Warnings = append(result.Warnings, "delivery already aborted")
		result.Delivery = d
		return result, nil
	}
	if d.Status == StatusCompleted || d.Status == StatusCleaned {
		return AbortResult{}, fmt.Errorf("%w: delivery %s is %s", ErrCannotAbort, d.ID, d.Status)
	}

	if opts.CleanupWorktree {
		if _, err := s.runs.Cleanup(ctx, d.RunID, run.CleanupOptions{Approve: true}); err != nil {
			result.Warnings = append(result.Warnings, "worktree not cleaned up: "+err.Error())
		}
	}

	now := s.clock.Now().UTC()
	d.Status = StatusAborted
	d.UpdatedAt = now
	if err := s.repo.Save(d); err != nil {
		return AbortResult{}, err
	}

	dir, err := s.repo.DeliveryDir(d.ID)
	if err == nil {
		_ = AppendEvent(dir, Event{Time: now, Type: "aborted", Message: reason})
	}

	if rt, rtErr := s.runtime(); rtErr == nil {
		s.rememberOnceForDelivery(rt, &result.Warnings, memory.Fact, d.ID, memory.Input{
			Title:   "Delivery aborted",
			Content: fmt.Sprintf("Delivery %s was aborted: %s", d.ID, reason),
			Tags:    []string{"delivery", "aborted"},
			Source:  memory.SourceAgent,
		})
	}

	result.Delivery = d
	return result, nil
}
