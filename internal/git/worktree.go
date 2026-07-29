package git

import (
	"context"
	"fmt"
	"strings"
)

// WorktreeManager creates and removes worktrees and the branches backing
// them. It is separate from Inspector for the same reason Initializer is:
// inspection is read-only and safe anywhere, this writes.
//
// Every operation here is invoked against the main repository (the root an
// Inspector/WorktreeManager is constructed with), never inside a worktree —
// "git worktree add/remove" and branch deletion are repository-level
// operations regardless of which worktree happens to be the caller's
// current directory.
type WorktreeManager struct {
	*Inspector
}

// NewWorktreeManager returns a WorktreeManager for a repository's main
// working tree.
func NewWorktreeManager(inspector *Inspector) *WorktreeManager {
	return &WorktreeManager{Inspector: inspector}
}

// AddWorktree creates a new worktree at path, on a new branch named branch,
// starting from base (a branch name or commit-ish). Both git actions happen
// atomically as one "git worktree add" invocation, so there is never a
// moment where the branch exists without its worktree or vice versa.
func (w *WorktreeManager) AddWorktree(ctx context.Context, path, branch, base string) error {
	if _, err := w.run(ctx, "worktree", "add", "-b", branch, path, base); err != nil {
		return fmt.Errorf("git worktree add: %w", err)
	}
	return nil
}

// RemoveWorktree deletes a worktree. force is required when the worktree has
// uncommitted changes or untracked files — Foundry's own cleanup command
// decides whether that is acceptable before calling this, it is never
// implied here.
func (w *WorktreeManager) RemoveWorktree(ctx context.Context, path string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, path)
	if _, err := w.run(ctx, args...); err != nil {
		return fmt.Errorf("git worktree remove: %w", err)
	}
	return nil
}

// PruneWorktrees cleans up administrative state for worktrees whose
// directory has already been removed by other means (e.g. a manual rm -rf).
// It never removes a worktree directory itself.
func (w *WorktreeManager) PruneWorktrees(ctx context.Context) error {
	if _, err := w.run(ctx, "worktree", "prune"); err != nil {
		return fmt.Errorf("git worktree prune: %w", err)
	}
	return nil
}

// DeleteBranch removes a local branch. force allows deleting a branch whose
// commits are not merged into its upstream — callers must have already
// decided that is acceptable (see UnmergedCommits) before requesting it.
func (w *WorktreeManager) DeleteBranch(ctx context.Context, branch string, force bool) error {
	flag := "-d"
	if force {
		flag = "-D"
	}
	if _, err := w.run(ctx, "branch", flag, branch); err != nil {
		return fmt.Errorf("git branch delete: %w", err)
	}
	return nil
}

// BranchExists reports whether a local branch already exists.
func (w *WorktreeManager) BranchExists(ctx context.Context, branch string) (bool, error) {
	_, err := w.run(ctx, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	if err != nil {
		// A non-zero exit here just means "no such ref" — not a real failure.
		return false, nil
	}
	return true, nil
}

// UnmergedCommits reports whether branch has commits that are not reachable
// from base — i.e. work that would be lost if the branch were deleted
// without merging it first.
func (w *WorktreeManager) UnmergedCommits(ctx context.Context, branch, base string) (bool, error) {
	out, err := w.run(ctx, "log", base+".."+branch, "--oneline")
	if err != nil {
		// The branch or base may not resolve (already deleted, base moved);
		// treat that as "cannot prove it's safe", which callers should
		// handle by requiring --force rather than by silently proceeding.
		return true, err
	}
	return strings.TrimSpace(out) != "", nil
}

// HeadCommit returns the full commit hash HEAD points to, in whichever
// directory this Inspector is rooted at (the main repository or a
// worktree — both have their own HEAD).
func (i *Inspector) HeadCommit(ctx context.Context) (string, error) {
	out, err := i.run(ctx, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return firstLine(out), nil
}

// ChangedFiles lists files that differ between base and the current worktree
// state — both committed (base...HEAD) and uncommitted — as a single,
// deduplicated, sorted-by-first-appearance list.
func (i *Inspector) ChangedFiles(ctx context.Context, base string) ([]string, error) {
	seen := make(map[string]bool)
	var files []string

	add := func(out string) {
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || seen[line] {
				continue
			}
			seen[line] = true
			files = append(files, line)
		}
	}

	if out, err := i.run(ctx, "diff", "--name-only", base+"...HEAD"); err == nil {
		add(out)
	}
	if out, err := i.run(ctx, "status", "--porcelain"); err == nil {
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			// "XY path" or "XY old -> new" for renames; the path is what
			// matters here, not the status letters.
			_, path, found := strings.Cut(line, " ")
			if !found {
				continue
			}
			path = strings.TrimSpace(path)
			if idx := strings.Index(path, " -> "); idx >= 0 {
				path = path[idx+4:]
			}
			if path != "" && !seen[path] {
				seen[path] = true
				files = append(files, path)
			}
		}
	}
	return files, nil
}

// DiffStat renders "git diff --stat" between base and the current HEAD, for
// a human-readable evidence summary. An empty result (nothing committed yet)
// is not an error.
func (i *Inspector) DiffStat(ctx context.Context, base string) (string, error) {
	out, err := i.run(ctx, "diff", "--stat", base+"...HEAD")
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(out), nil
}

// CommitsSince returns the commits reachable from HEAD but not from base —
// the commits a run's worktree actually produced.
func (i *Inspector) CommitsSince(ctx context.Context, base string) ([]Commit, error) {
	out, err := i.run(ctx, "log", base+"..HEAD", "--pretty=format:%h%x1f%s")
	if err != nil {
		return nil, nil
	}

	var commits []Commit
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		hash, subject, found := strings.Cut(line, "\x1f")
		if !found {
			continue
		}
		commits = append(commits, Commit{Hash: hash, Subject: subject})
	}
	return commits, nil
}
