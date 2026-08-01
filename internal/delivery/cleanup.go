package delivery

import (
	"context"
	"fmt"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/run"
)

// CleanupOptions describes a delivery cleanup request.
type CleanupOptions struct {
	Approve      bool
	DeleteBranch bool
	Force        bool
}

// CleanupResult reports a completed cleanup.
type CleanupResult struct {
	Delivery Delivery `json:"delivery"`
	Warnings []string `json:"warnings"`
}

// Cleanup removes a completed (or aborted) delivery's run worktree by
// calling the existing run cleanup service — it never touches the
// filesystem itself. Metadata, logs, evidence, and result stay exactly
// where internal/run and internal/delivery already keep them. The source
// branch is retained by default; deleting it requires --delete-branch and
// requires the source commit to already be integrated, unless --force.
func (s *Service) Cleanup(ctx context.Context, ref string, opts CleanupOptions) (CleanupResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return CleanupResult{}, err
	}
	if cfg.Approval.RequireCleanupApproval && !opts.Approve {
		return CleanupResult{}, fmt.Errorf("%w: pass --approve to clean up this delivery", ErrApprovalRequired)
	}

	d, err := s.repo.Find(ref)
	if err != nil {
		return CleanupResult{}, err
	}
	result := CleanupResult{Warnings: []string{}}

	if d.Status == StatusCleaned {
		result.Warnings = append(result.Warnings, "delivery already cleaned")
		result.Delivery = d
		return result, nil
	}
	if d.Status != StatusCompleted && d.Status != StatusAborted {
		return CleanupResult{}, fmt.Errorf("%w: delivery %s is %s, not completed or aborted", ErrCleanupUnsafe, d.ID, d.Status)
	}
	if opts.DeleteBranch && d.Integration.Status != "integrated" && !opts.Force {
		return CleanupResult{}, fmt.Errorf("%w: source branch %s is not integrated; pass --force to delete it anyway", ErrSourceBranchNotIntegrated, d.Source.Branch)
	}

	cleaned, err := s.runs.Cleanup(ctx, d.RunID, run.CleanupOptions{
		Approve: true, DeleteBranch: opts.DeleteBranch, Force: opts.Force,
	})
	if err != nil {
		return CleanupResult{}, err
	}
	result.Warnings = append(result.Warnings, cleaned.Warnings...)

	now := s.clock.Now().UTC()
	d.Cleanup = CleanupState{Status: "cleaned", WorktreeRemoved: true, BranchDeleted: opts.DeleteBranch, CleanedAt: &now}
	d.Status = StatusCleaned
	d.UpdatedAt = now
	if err := s.repo.Save(d); err != nil {
		return CleanupResult{}, err
	}

	dir, err := s.repo.DeliveryDir(d.ID)
	if err == nil {
		branchDeleted := opts.DeleteBranch
		_ = AppendEvent(dir, Event{Time: now, Type: "cleaned", BranchDeleted: &branchDeleted})
	}

	if rt, rtErr := s.runtime(); rtErr == nil {
		s.rememberOnceForDelivery(rt, &result.Warnings, memory.Fact, d.ID, memory.Input{
			Title:   "Delivery cleaned",
			Content: fmt.Sprintf("Delivery %s (run %s) was cleaned up.", d.ID, d.RunID),
			Tags:    []string{"delivery", "cleanup"},
			Source:  memory.SourceAgent,
		})
	}

	result.Delivery = d
	return result, nil
}
