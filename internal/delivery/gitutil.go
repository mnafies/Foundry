package delivery

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/runtime"
)

// gitRun executes one git command against the project root, exactly the
// way internal/git.Inspector does — "git -C <root> …" as an explicit
// argument array, never a shell string. Delivery needs a couple of
// operations (merge, ancestry, branch head) internal/git does not expose
// yet; this keeps them to the same safe invocation style rather than
// reaching for os/exec directly.
func (s *Service) gitRun(ctx context.Context, args ...string) (string, error) {
	full := append([]string{"-C", s.root}, args...)
	return s.exec.Output(ctx, "git", full...)
}

// branchHead resolves the current commit a branch points at.
func (s *Service) branchHead(ctx context.Context, branch string) (string, error) {
	out, err := s.gitRun(ctx, "rev-parse", "refs/heads/"+branch)
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", branch, err)
	}
	return strings.TrimSpace(out), nil
}

// currentBranch reports the branch currently checked out in the project
// root's own working tree.
func (s *Service) currentBranch(ctx context.Context) (string, error) {
	out, err := s.gitRun(ctx, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// isAncestor reports whether commit is reachable from branch — the test
// for "already integrated": a source commit that is already an ancestor of
// the target branch needs no further merge.
func (s *Service) isAncestor(ctx context.Context, commit, branch string) (bool, error) {
	_, err := s.gitRun(ctx, "merge-base", "--is-ancestor", commit, "refs/heads/"+branch)
	if err == nil {
		return true, nil
	}
	// git merge-base --is-ancestor exits 1 (not 0/2) for "no, not an
	// ancestor" — internal/exec's Output only returns bool via error, so a
	// non-nil error here means either "not an ancestor" or a real failure
	// (unknown commit, detached repo, ...); both are safely treated as
	// "not detected as already integrated" — the caller falls through to a
	// normal merge attempt, which itself will fail loudly if the commit is
	// genuinely unresolvable.
	return false, nil
}

// targetWorktreeClean reports whether the project root's working tree is
// clean outside of Foundry's own state directory (.foundry). Delivery
// lifecycle steps write their own bookkeeping (event logs, delivery
// records) into .foundry as they run, and that state is intentionally
// version-controlled; treating those writes as "dirty" would make
// Integrate/Verify permanently unable to run a second step back-to-back
// (as Finalize does), since the prior step's own bookkeeping write would
// already be sitting uncommitted when the next step checks.
func (s *Service) targetWorktreeClean(ctx context.Context) (bool, error) {
	out, err := s.gitRun(ctx, "status", "--porcelain")
	if err != nil {
		return false, fmt.Errorf("checking the project worktree is clean: %w", err)
	}
	foundryPrefix := filepath.ToSlash(runtime.DirName) + "/"
	for line := range strings.SplitSeq(out, "\n") {
		// internal/exec's Output trims the whole command's combined output,
		// which eats the meaningful leading space of --porcelain's first
		// line (" M path" can arrive as "M path") — so the status code's
		// exact column width can't be trusted; only that it ends at the
		// first space is guaranteed.
		line = strings.TrimLeft(line, " ")
		if line == "" {
			continue
		}
		_, rest, found := strings.Cut(line, " ")
		if !found {
			return false, nil
		}
		path := strings.TrimLeft(rest, " ")
		path = strings.Trim(path, `"`)
		if idx := strings.Index(path, " -> "); idx >= 0 {
			path = path[idx+len(" -> "):]
		}
		if !strings.HasPrefix(filepath.ToSlash(path), foundryPrefix) {
			return false, nil
		}
	}
	return true, nil
}

// checkoutBranch safely switches the project root's own working tree to
// branch — refusing if the tree is not clean (outside Foundry's own state
// directory), so this never discards a human's in-progress edits.
func (s *Service) checkoutBranch(ctx context.Context, branch string) error {
	clean, err := s.targetWorktreeClean(ctx)
	if err != nil {
		return err
	}
	if !clean {
		return ErrTargetWorktreeDirty
	}
	current, err := s.currentBranch(ctx)
	if err == nil && current == branch {
		return nil
	}
	if _, err := s.gitRun(ctx, "checkout", branch); err != nil {
		return fmt.Errorf("checking out %s: %w", branch, err)
	}
	return nil
}

// mergeResult is what a local merge attempt produced.
type mergeResult struct {
	Commit string
}

// mergeBranch merges source into the currently checked-out branch (which
// the caller must have already made target via checkoutBranch), using an
// explicit argument array — never shell string concatenation — and a
// deterministic message. On any failure it aborts the merge immediately so
// the target branch is left exactly as clean as it was found; it never
// force-resolves a conflict and never leaves a half-finished merge state
// behind.
func (s *Service) mergeBranch(ctx context.Context, source, message string, ffOnly bool) (mergeResult, error) {
	args := []string{"merge"}
	switch {
	case ffOnly:
		args = append(args, "--ff-only")
	default:
		args = append(args, "--no-ff", "-m", message)
	}
	args = append(args, source)

	if _, err := s.gitRun(ctx, args...); err != nil {
		_, _ = s.gitRun(ctx, "merge", "--abort")
		return mergeResult{}, fmt.Errorf("%w: %v", ErrMergeConflict, err)
	}
	head, err := s.gitRun(ctx, "rev-parse", "HEAD")
	if err != nil {
		return mergeResult{}, err
	}
	return mergeResult{Commit: strings.TrimSpace(head)}, nil
}

// gitInspector returns an internal/git Inspector over the project root —
// the same abstraction internal/run uses, reused here rather than
// duplicated.
func (s *Service) gitInspector() *git.Inspector {
	return git.NewInspector(s.exec, s.root)
}
