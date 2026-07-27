package git

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// scriptedHost answers Git commands from a table, so inspection is asserted
// without a real repository or the developer's Git configuration.
type scriptedHost struct {
	missing   bool
	responses map[string]string
	failures  map[string]bool
}

func (s scriptedHost) LookPath(name string) (string, error) {
	if s.missing {
		return "", errors.New("not found")
	}
	return "/fake/bin/" + name, nil
}

func (s scriptedHost) Output(_ context.Context, name string, args ...string) (string, error) {
	if name != "git" {
		return "", errors.New("unexpected binary: " + name)
	}
	key := key(args)
	if s.failures[key] {
		return "", errors.New("exit status 128")
	}
	if out, ok := s.responses[key]; ok {
		return out, nil
	}
	return "", errors.New("unscripted command: " + key)
}

// key normalises a command to its recognisable part, skipping "-C <root>".
func key(args []string) string {
	if len(args) >= 2 && args[0] == "-C" {
		args = args[2:]
	}
	return strings.Join(args, " ")
}

func fullRepo() scriptedHost {
	return scriptedHost{responses: map[string]string{
		"rev-parse --abbrev-ref HEAD":                "main",
		"config --get remote.origin.url":             "git@example.invalid:mnafies/foundry.git",
		"status --porcelain":                         "",
		"log --max-count=5 --pretty=format:%h%x1f%s": "caa8dd4\x1ffix(doctor): replace placeholder\n44758df\x1fmerge: bring doctor engine",
		"rev-parse --show-toplevel":                  "/repo",
	}}
}

func TestInspectGathersRepositoryDetails(t *testing.T) {
	info := NewInspector(fullRepo(), "/repo").Inspect(context.Background(), DefaultCommitLimit)

	if !info.Available {
		t.Fatal("Available = false with Git installed")
	}
	if info.Branch != "main" {
		t.Errorf("Branch = %q, want main", info.Branch)
	}
	if info.Remote != "git@example.invalid:mnafies/foundry.git" {
		t.Errorf("Remote = %q", info.Remote)
	}
	if !info.Clean || info.WorkingTree() != "clean" {
		t.Errorf("working tree = %q, want clean", info.WorkingTree())
	}
	if len(info.Commits) != 2 {
		t.Fatalf("got %d commits, want 2", len(info.Commits))
	}
	if info.Commits[0].Hash != "caa8dd4" || info.Commits[0].Subject != "fix(doctor): replace placeholder" {
		t.Errorf("first commit = %+v", info.Commits[0])
	}
}

func TestInspectReportsADirtyWorkingTree(t *testing.T) {
	host := fullRepo()
	host.responses["status --porcelain"] = " M cmd/root.go\n?? notes.md"

	info := NewInspector(host, "/repo").Inspect(context.Background(), DefaultCommitLimit)

	if info.Clean {
		t.Error("Clean = true with modified files")
	}
	if info.WorkingTree() != "dirty" {
		t.Errorf("WorkingTree() = %q, want dirty", info.WorkingTree())
	}
}

func TestInspectDegradesWithoutGitInstalled(t *testing.T) {
	info := NewInspector(scriptedHost{missing: true}, "/repo").Inspect(context.Background(), DefaultCommitLimit)

	if info.Available {
		t.Error("Available = true without a Git binary")
	}
	if info.WorkingTree() != "unknown" {
		t.Errorf("WorkingTree() = %q, want unknown", info.WorkingTree())
	}
}

// A fresh repository has no commits and often no remote; neither is a failure.
func TestInspectToleratesAnEmptyRepository(t *testing.T) {
	host := fullRepo()
	host.failures = map[string]bool{
		"log --max-count=5 --pretty=format:%h%x1f%s": true,
		"config --get remote.origin.url":             true,
	}

	info := NewInspector(host, "/repo").Inspect(context.Background(), DefaultCommitLimit)

	if !info.Available {
		t.Error("Available = false for an empty repository")
	}
	if len(info.Commits) != 0 {
		t.Errorf("Commits = %+v, want none", info.Commits)
	}
	if info.Remote != "" {
		t.Errorf("Remote = %q, want empty", info.Remote)
	}
	if info.Branch != "main" {
		t.Errorf("Branch = %q, want the branch still reported", info.Branch)
	}
}

func TestRecentCommitsBoundsHistory(t *testing.T) {
	host := fullRepo()
	host.responses["log --max-count=2 --pretty=format:%h%x1f%s"] = "aaa\x1fone\nbbb\x1ftwo"

	commits, err := NewInspector(host, "/repo").RecentCommits(context.Background(), 2)
	if err != nil {
		t.Fatalf("RecentCommits() error = %v", err)
	}
	if len(commits) != 2 {
		t.Errorf("got %d commits, want 2", len(commits))
	}
}
