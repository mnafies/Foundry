package run

import (
	"context"
	"fmt"
	"os"

	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/storage"
)

// CleanupOptions describes a request to remove a finished run's worktree.
type CleanupOptions struct {
	Approve bool

	// DeleteBranch removes the run's branch too, once its worktree is gone.
	DeleteBranch bool

	// Force allows deleting a branch with unmerged commits. Metadata, logs,
	// and evidence are never deleted regardless of Force.
	Force bool
}

// CleanupResult reports what cleanup did.
type CleanupResult struct {
	Run      Run      `json:"run"`
	Warnings []string `json:"warnings"`
}

// Cleanup removes a finished run's worktree (and, optionally, its branch),
// but never its recorded metadata, logs, or evidence — those stay for
// audit. A run must not be active to be cleaned up, and an unmerged branch
// is only ever deleted with an explicit --force.
func (s *Service) Cleanup(ctx context.Context, ref string, opts CleanupOptions) (CleanupResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return CleanupResult{}, err
	}
	if cfg.Approval.RequireCleanupApproval && !opts.Approve {
		return CleanupResult{}, fmt.Errorf("%w: pass --approve to clean up this run", ErrApprovalRequired)
	}

	run, err := s.repo.Find(ref)
	if err != nil {
		return CleanupResult{}, err
	}
	if run.Status.Active() {
		return CleanupResult{}, fmt.Errorf("%w: run %s is %s; stop it first", ErrCleanupUnsafe, run.ID, run.Status)
	}

	held, err := s.repo.AcquireLock("run-"+run.ID, "cleanup", os.Getpid(), s.hostname, s.clock.Now())
	if err != nil {
		return CleanupResult{}, fmt.Errorf("%w: %v", ErrLocked, err)
	}
	defer held.Release()

	result := CleanupResult{Warnings: []string{}}
	dir, err := s.repo.RunDir(run.ID)
	if err != nil {
		return CleanupResult{}, err
	}

	if run.Git.Worktree != "" {
		abs, err := storage.SafeJoin(s.root, run.Git.Worktree)
		if err != nil {
			return CleanupResult{}, fmt.Errorf("%w: %v", ErrUnsafeWorktreePath, err)
		}
		if exists, _ := storage.Exists(abs); exists {
			inspector := git.NewInspector(s.exec, s.root)
			worktrees := git.NewWorktreeManager(inspector)
			if err := worktrees.RemoveWorktree(ctx, abs, opts.Force); err != nil {
				return CleanupResult{}, fmt.Errorf("removing worktree: %w", err)
			}
			_ = worktrees.PruneWorktrees(ctx)
		}

		if opts.DeleteBranch && run.Git.Branch != "" {
			inspector := git.NewInspector(s.exec, s.root)
			worktrees := git.NewWorktreeManager(inspector)
			if run.Git.Branch == "main" || run.Git.Branch == run.Git.BaseBranch {
				return CleanupResult{}, fmt.Errorf("%w: refusing to delete the base branch", ErrCleanupUnsafe)
			}
			unmerged, err := worktrees.UnmergedCommits(ctx, run.Git.Branch, run.Git.BaseBranch)
			if err != nil {
				result.Warnings = append(result.Warnings, "checking for unmerged commits: "+err.Error())
			} else if unmerged && !opts.Force {
				return CleanupResult{}, fmt.Errorf("%w: branch %q has unmerged commits; pass --force to delete it anyway", ErrUnmergedBranch, run.Git.Branch)
			}
			if err := worktrees.DeleteBranch(ctx, run.Git.Branch, opts.Force); err != nil {
				result.Warnings = append(result.Warnings, "deleting branch: "+err.Error())
			}
		}
	}

	now := s.clock.Now().UTC()
	run.Status = StatusCleaned
	run.UpdatedAt = now
	if err := s.repo.Save(run); err != nil {
		return CleanupResult{}, err
	}
	_ = AppendEvent(dir, Event{Time: now, Type: "cleaned", Message: "Run cleaned up"})

	if rt, err := s.runtime(); err == nil {
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   "Run cleaned up",
			Content: fmt.Sprintf("Run %s for task %s was cleaned up (worktree removed).", run.ID, run.TaskID),
			Tags:    []string{"run", "execution", "cleanup"},
			Source:  memory.SourceAgent,
		})
	}

	result.Run = run
	return result, nil
}
