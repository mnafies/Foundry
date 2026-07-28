// Package git inspects a repository through the Foundry executor.
//
// Every command runs as "git -C <root> …" with an explicit argument array —
// no shell, no pipelines, no cwd juggling. Inspection is best-effort: Foundry
// must keep working on a machine with no Git binary, in a repository with no
// commits, and in a clone with no remote.
package git

import (
	"context"
	"strconv"
	"strings"

	"github.com/mnafies/foundry/internal/exec"
)

// DefaultCommitLimit is how much history a resume briefing carries.
const DefaultCommitLimit = 5

// Commit is one entry of recent history.
type Commit struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
}

// Info is everything Foundry wants to know about the working repository.
type Info struct {
	// Available reports whether Git could be queried at all.
	Available bool `json:"available"`

	Branch  string   `json:"branch"`
	Remote  string   `json:"remote"`
	Clean   bool     `json:"clean"`
	Commits []Commit `json:"commits"`
}

// WorkingTree describes Clean in words, for rendering.
func (i Info) WorkingTree() string {
	switch {
	case !i.Available:
		return "unknown"
	case i.Clean:
		return "clean"
	default:
		return "dirty"
	}
}

// Inspector queries one repository.
type Inspector struct {
	exec exec.Executor
	root string
}

// NewInspector returns an Inspector for the repository rooted at root.
func NewInspector(e exec.Executor, root string) *Inspector {
	if e == nil {
		e = exec.System()
	}
	return &Inspector{exec: e, root: root}
}

// Inspect gathers repository information, degrading gracefully: a failed probe
// leaves its field empty rather than failing the whole inspection.
func (i *Inspector) Inspect(ctx context.Context, commitLimit int) Info {
	if _, err := i.exec.LookPath("git"); err != nil {
		return Info{}
	}

	info := Info{Available: true}
	if branch, err := i.Branch(ctx); err == nil {
		info.Branch = branch
	}
	if remote, err := i.Remote(ctx); err == nil {
		info.Remote = remote
	}
	if clean, err := i.Clean(ctx); err == nil {
		info.Clean = clean
	}
	if commits, err := i.RecentCommits(ctx, commitLimit); err == nil {
		info.Commits = commits
	}
	return info
}

// Branch returns the current branch name, or "HEAD" when detached.
func (i *Inspector) Branch(ctx context.Context) (string, error) {
	out, err := i.run(ctx, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	return firstLine(out), nil
}

// Remote returns the origin fetch URL, or "" when the clone has no remote.
func (i *Inspector) Remote(ctx context.Context) (string, error) {
	out, err := i.run(ctx, "config", "--get", "remote.origin.url")
	if err != nil {
		// No remote configured is an ordinary state, not an error.
		return "", nil
	}
	return firstLine(out), nil
}

// Clean reports whether the working tree has no uncommitted changes.
func (i *Inspector) Clean(ctx context.Context) (bool, error) {
	out, err := i.run(ctx, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "", nil
}

// RecentCommits returns up to limit commits from HEAD.
func (i *Inspector) RecentCommits(ctx context.Context, limit int) ([]Commit, error) {
	if limit <= 0 {
		limit = DefaultCommitLimit
	}

	// %x1f is the ASCII unit separator: safe against subjects containing any
	// printable delimiter we might otherwise pick.
	out, err := i.run(ctx, "log", "--max-count="+strconv.Itoa(limit), "--pretty=format:%h%x1f%s")
	if err != nil {
		// A repository with no commits yet is normal, not a failure.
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

// Root returns the repository root as Git sees it. Foundry discovers roots by
// walking the tree (see internal/project); this exists for cross-checking and
// for callers that specifically want Git's own answer.
func (i *Inspector) Root(ctx context.Context) (string, error) {
	out, err := i.run(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return firstLine(out), nil
}

func (i *Inspector) run(ctx context.Context, args ...string) (string, error) {
	full := append([]string{"-C", i.root}, args...)
	return i.exec.Output(ctx, "git", full...)
}

func firstLine(out string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	return strings.TrimSpace(line)
}
