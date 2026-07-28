package git

import (
	"context"
	"fmt"
	"strings"
)

// Initializer creates and populates a new repository. It is separate from
// Inspector because inspection is read-only and safe to run anywhere, while
// these operations write.
//
// Nothing here touches global Git configuration, adds a remote, or pushes.
type Initializer struct {
	*Inspector
}

// NewInitializer returns an Initializer for a directory.
func NewInitializer(inspector *Inspector) *Initializer {
	return &Initializer{Inspector: inspector}
}

// Init creates a repository on the given branch.
//
// The branch is set explicitly rather than inherited from the developer's
// init.defaultBranch, so a generated project starts on the same branch on every
// machine. Older Git releases lack "init -b"; they fall back to pointing HEAD
// at the branch directly, which has the same effect for an empty repository.
func (i *Initializer) Init(ctx context.Context, branch string) error {
	if branch == "" {
		branch = "main"
	}

	if _, err := i.run(ctx, "init", "-b", branch); err == nil {
		return nil
	}

	if _, err := i.run(ctx, "init"); err != nil {
		return fmt.Errorf("git init: %w", err)
	}
	if _, err := i.run(ctx, "symbolic-ref", "HEAD", "refs/heads/"+branch); err != nil {
		return fmt.Errorf("setting the initial branch to %s: %w", branch, err)
	}
	return nil
}

// AddAll stages every file in the working tree.
func (i *Initializer) AddAll(ctx context.Context) error {
	if _, err := i.run(ctx, "add", "-A"); err != nil {
		return fmt.Errorf("git add: %w", err)
	}
	return nil
}

// Commit records a commit with the repository's configured identity.
func (i *Initializer) Commit(ctx context.Context, message string) error {
	if _, err := i.run(ctx, "commit", "-m", message); err != nil {
		return fmt.Errorf("git commit: %w", err)
	}
	return nil
}

// CurrentBranch returns the branch the repository is on, including before the
// first commit.
//
// "rev-parse HEAD" fails on an unborn branch, which is exactly the state a
// freshly initialized repository is in, so symbolic-ref is asked first.
func (i *Initializer) CurrentBranch(ctx context.Context) (string, error) {
	out, err := i.run(ctx, "symbolic-ref", "--short", "HEAD")
	if err == nil && strings.TrimSpace(out) != "" {
		return strings.TrimSpace(out), nil
	}
	// A detached HEAD has no symbolic ref; fall back to the ordinary lookup.
	return i.Branch(ctx)
}

// HasIdentity reports whether Git can attribute a commit on this machine.
//
// "git var GIT_AUTHOR_IDENT" is the honest test: it fails exactly when Git
// would refuse to commit, including the case where a name is configured but an
// email is not.
func (i *Initializer) HasIdentity(ctx context.Context) bool {
	out, err := i.run(ctx, "var", "GIT_AUTHOR_IDENT")
	return err == nil && strings.TrimSpace(out) != ""
}
