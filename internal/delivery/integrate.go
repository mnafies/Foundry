package delivery

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/storage"
)

// IntegrateOptions describes a request to merge a delivery's source branch
// into its target branch.
type IntegrateOptions struct {
	Approve      bool
	Strategy     string // "no_ff" (default) or "ff_only"
	Message      string
	TargetBranch string
}

// IntegrateResult reports a completed integration.
type IntegrateResult struct {
	Delivery Delivery `json:"delivery"`
	Warnings []string `json:"warnings"`
}

// Integrate merges an approved delivery's source branch into its target
// branch, locally, with no push. It refuses unless the delivery is
// approved, the target working tree is clean, and no other Git operation
// is in progress; on any merge conflict it aborts immediately, leaving the
// target branch exactly as it found it. A source commit already reachable
// from the target branch (the real SecureLens case: manually merged before
// delivery records existed) is detected and recorded idempotently, without
// creating a second merge.
func (s *Service) Integrate(ctx context.Context, ref string, opts IntegrateOptions) (IntegrateResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return IntegrateResult{}, err
	}
	if cfg.Approval.RequireIntegrationApproval && !opts.Approve {
		return IntegrateResult{}, fmt.Errorf("%w: pass --approve to integrate this delivery", ErrApprovalRequired)
	}

	d, err := s.repo.Find(ref)
	if err != nil {
		return IntegrateResult{}, err
	}
	result := IntegrateResult{Warnings: []string{}}

	if d.Status == StatusIntegrated || d.Integration.Status == "integrated" {
		result.Warnings = append(result.Warnings, "delivery already integrated")
		result.Delivery = d
		return result, nil
	}
	if d.Status != StatusApproved {
		return IntegrateResult{}, fmt.Errorf("%w: delivery %s is %s", ErrDeliveryNotApproved, d.ID, d.Status)
	}

	held, err := s.repo.AcquireLock("dlv_"+d.ID, "integrate", os.Getpid(), s.hostname, s.clock.Now())
	if err != nil {
		return IntegrateResult{}, fmt.Errorf("%w: %v", ErrLocked, err)
	}
	defer held.Release()

	targetBranch := strings.TrimSpace(opts.TargetBranch)
	if targetBranch == "" {
		targetBranch = d.Target.Branch
	}

	if mergeInProgress, _ := storage.Exists(filepath.Join(s.root, ".git", "MERGE_HEAD")); mergeInProgress {
		return IntegrateResult{}, fmt.Errorf("%w: another Git merge is already in progress in this repository", ErrMergeConflict)
	}

	worktrees := git.NewWorktreeManager(s.gitInspector())
	if exists, err := worktrees.BranchExists(ctx, d.Source.Branch); err != nil || !exists {
		return IntegrateResult{}, fmt.Errorf("%w: %s", ErrSourceBranchMissing, d.Source.Branch)
	}
	if exists, err := worktrees.BranchExists(ctx, targetBranch); err != nil || !exists {
		return IntegrateResult{}, fmt.Errorf("%w: %s", ErrTargetBranchMissing, targetBranch)
	}

	sourceHead, err := s.branchHead(ctx, d.Source.Branch)
	if err != nil {
		return IntegrateResult{}, err
	}
	if d.Source.HeadCommit != "" && sourceHead != d.Source.HeadCommit {
		return IntegrateResult{}, fmt.Errorf("%w: source branch %s is now at %s, delivery recorded %s",
			ErrSourceHeadChanged, d.Source.Branch, sourceHead, d.Source.HeadCommit)
	}

	targetHeadBefore, err := s.branchHead(ctx, targetBranch)
	if err != nil {
		return IntegrateResult{}, err
	}

	now := s.clock.Now().UTC()

	// Idempotent already-integrated detection: a source commit already
	// reachable from the target branch needs no new merge.
	if already, err := s.isAncestor(ctx, sourceHead, targetBranch); err == nil && already {
		d.Target.PreIntegrationCommit = targetHeadBefore
		d.Target.PostIntegrationCommit = targetHeadBefore
		d.Integration = IntegrationState{
			Status: "integrated", Strategy: strategyOrDefault(opts.Strategy, cfg),
			AlreadyIntegrated: true, IntegratedAt: &now,
		}
		d.Status = StatusIntegrated
		d.UpdatedAt = now
		if err := s.repo.Save(d); err != nil {
			return IntegrateResult{}, err
		}
		dir, dirErr := s.repo.DeliveryDir(d.ID)
		if dirErr == nil {
			_ = AppendEvent(dir, Event{Time: now, Type: "integrated", Target: targetBranch, Message: "already integrated"})
		}
		result.Delivery = d
		return result, nil
	}

	strategy := strategyOrDefault(opts.Strategy, cfg)
	ffOnly := strategy == "ff_only" || strategy == "ff-only"
	message := strings.TrimSpace(opts.Message)
	if message == "" {
		message = defaultMergeMessage(d)
	}

	dir, dirErr := s.repo.DeliveryDir(d.ID)

	// checkoutBranch/mergeBranch run before any bookkeeping is written, so a
	// failed or conflicting merge leaves the delivery record, event log, and
	// target branch exactly as they were found — matching Integrate's
	// documented "leaves the target branch exactly as it found it" guarantee
	// even for its own state, not just the branch content.
	if err := s.checkoutBranch(ctx, targetBranch); err != nil {
		return IntegrateResult{}, err
	}

	merge, err := s.mergeBranch(ctx, d.Source.Branch, message, ffOnly)
	if err != nil {
		return IntegrateResult{}, err
	}

	finishedAt := s.clock.Now().UTC()
	d.Target.PreIntegrationCommit = targetHeadBefore
	d.Target.IntegrationCommit = merge.Commit
	d.Target.PostIntegrationCommit = merge.Commit
	d.Integration = IntegrationState{Status: "integrated", Strategy: strategy, MergeCommit: merge.Commit, IntegratedAt: &finishedAt}
	d.Status = StatusIntegrated
	d.UpdatedAt = finishedAt
	if err := s.repo.Save(d); err != nil {
		return IntegrateResult{}, err
	}
	if dirErr == nil {
		_ = AppendEvent(dir, Event{Time: finishedAt, Type: "integrated", Target: targetBranch, Commit: merge.Commit})
	}

	if rt, rtErr := s.runtime(); rtErr == nil {
		s.rememberOnceForDelivery(rt, &result.Warnings, memory.Fact, d.ID, memory.Input{
			Title:   "Delivery integrated",
			Content: fmt.Sprintf("Delivery %s merged %s into %s at %s.", d.ID, d.Source.Branch, targetBranch, merge.Commit),
			Tags:    []string{"delivery", "integration"},
			Source:  memory.SourceAgent,
		})
	}

	result.Delivery = d
	return result, nil
}

func strategyOrDefault(strategy string, cfg Config) string {
	strategy = strings.TrimSpace(strategy)
	if strategy == "" {
		strategy = cfg.Integration.Strategy
	}
	if strategy == "" {
		strategy = "no_ff"
	}
	return strategy
}

func defaultMergeMessage(d Delivery) string {
	return fmt.Sprintf("merge(delivery): %s\n\nDelivery: %s\nRun: %s\nTask: %s\nSource: %s",
		d.ID, d.ID, d.RunID, d.TaskID, d.Source.Branch)
}
