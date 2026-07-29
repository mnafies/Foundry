package run

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/clock"
	fexec "github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/runner"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/task"
)

var testTime = time.Date(2026, 7, 28, 9, 0, 0, 0, time.UTC)

var sharedIDs = id.Sequence()

// realGit shells out to the actual git binary during test setup, so a run
// package test operates against a genuine repository — worktree add/remove,
// HEAD resolution and diff stats are real Git behaviour, not a fake.
func realGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// testProject builds a real Git repository with one commit on main, and a
// Foundry runtime rooted in it.
func testProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	realGit(t, resolved, "init", "-q", "-b", "main")
	realGit(t, resolved, "config", "user.email", "test@example.com")
	realGit(t, resolved, "config", "user.name", "Foundry Test")
	if err := os.WriteFile(filepath.Join(resolved, "README.md"), []byte("test project\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	realGit(t, resolved, "add", "README.md")
	realGit(t, resolved, "commit", "-q", "-m", "initial commit")

	if _, err := runtime.Init(context.Background(), resolved, runtime.Options{
		Clock: clock.Fixed(testTime), IDs: sharedIDs, Exec: fexec.System(),
	}); err != nil {
		t.Fatal(err)
	}

	// Tests drive a Fake runner registered as the "shell" provider (real AI
	// providers require a real CLI to hire without --allow-unavailable).
	// Enabling the shell provider here, once, means every test can hire
	// through it without repeating this.
	repo := NewRepository(resolved)
	cfg, err := repo.Ensure()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Execution.AllowShellProvider = true
	// Goal/task/org/run-store scaffolding is written but never committed in
	// these tests, so the main worktree is never "clean" by Git's own
	// definition; that guard is exercised in its own dedicated test with a
	// real dirty worktree instead.
	cfg.Git.RequireCleanMainWorktree = false
	if err := repo.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	return resolved
}

func newRunService(root string, registry *runner.Registry) *Service {
	return NewService(root, Options{
		Clock:   clock.Fixed(testTime),
		IDs:     sharedIDs,
		Exec:    fexec.System(),
		Runners: registry,
	})
}

func newTaskService(root string) *task.Service {
	return task.NewService(root, task.Options{Clock: clock.Fixed(testTime), IDs: sharedIDs})
}

func newGoalService(root string) *goal.Service {
	return goal.NewService(root, goal.Options{Clock: clock.Fixed(testTime), IDs: sharedIDs})
}

func withGoal(t *testing.T, root, title string) goal.Goal {
	t.Helper()
	result, err := newGoalService(root).Create(goal.CreateOptions{Title: title})
	if err != nil {
		t.Fatalf("goal Create() error = %v", err)
	}
	return result.Goal
}

// withAgent hires one agent through the shell provider (never detected, so
// it hires without needing a real CLI installed) and returns it.
func withAgent(t *testing.T, root string) agent.Agent {
	t.Helper()
	orgService := organization.NewService(root, organization.Options{
		Clock: clock.Fixed(testTime), IDs: sharedIDs, Exec: fexec.System(),
	})
	if _, err := orgService.Init(context.Background(), organization.InitOptions{}); err != nil {
		t.Fatalf("org Init() error = %v", err)
	}
	result, err := orgService.Hire(context.Background(), organization.HireOptions{Role: role.KeyBackend, Provider: "shell"})
	if err != nil {
		t.Fatalf("Hire() error = %v", err)
	}
	return result.Agent
}

// withReadyTask creates a goal, hires an agent, creates a task assigned to
// that agent, and marks it ready to start — the state Prepare requires.
func withReadyTask(t *testing.T, root string) (task.Task, agent.Agent) {
	t.Helper()
	g := withGoal(t, root, "Goal")
	a := withAgent(t, root)
	taskSvc := newTaskService(root)
	result, err := taskSvc.Create(task.CreateOptions{
		Title: "Implement the thing", Goal: g.ID, NoReview: true, Assignees: []string{a.ID},
	})
	if err != nil {
		t.Fatalf("task Create() error = %v", err)
	}
	return result.Task, a
}

// fakeRegistry returns a Registry over a single Fake runner named "shell",
// matching the shell-provider agent withReadyTask/withAgent hires.
func fakeRegistry(fake *runner.Fake) *runner.Registry {
	return runner.NewRegistry(fake)
}

// writeWorktreeChange writes and commits a file inside a prepared run's
// worktree, standing in for what a provider would have done — used by
// tests that need a genuine repository change for the evidence-aware
// classifier to find, since a Fake runner's process never touches files
// itself.
func writeWorktreeChange(t *testing.T, root string, run Run) {
	t.Helper()
	worktreeAbs := filepath.Join(root, run.Git.Worktree)
	if err := os.WriteFile(filepath.Join(worktreeAbs, "CHANGED.md"), []byte("provider change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	realGit(t, worktreeAbs, "add", "CHANGED.md")
	realGit(t, worktreeAbs, "commit", "-q", "-m", "provider change")
}
