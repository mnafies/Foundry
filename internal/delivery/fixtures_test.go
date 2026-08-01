package delivery

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/clock"
	fexec "github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/runner"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/task"
)

var testTime = time.Date(2026, 7, 29, 9, 0, 0, 0, time.UTC)

var sharedIDs = id.Sequence()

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

	// Disable the main-worktree-clean requirement for run prepare: goal/
	// task/org/run-store scaffolding is written but never committed in
	// these tests.
	runRepo := run.NewRepository(resolved)
	runCfg, err := runRepo.Ensure()
	if err != nil {
		t.Fatal(err)
	}
	runCfg.Execution.AllowShellProvider = true
	runCfg.Git.RequireCleanMainWorktree = false
	if err := runRepo.SaveConfig(runCfg); err != nil {
		t.Fatal(err)
	}

	return resolved
}

func newDeliveryService(root string) *Service {
	return NewService(root, Options{Clock: clock.Fixed(testTime), IDs: sharedIDs, Exec: fexec.System()})
}

func newRunServiceForTest(root string, registry *runner.Registry) *run.Service {
	return run.NewService(root, run.Options{Clock: clock.Fixed(testTime), IDs: sharedIDs, Exec: fexec.System(), Runners: registry})
}

func newTaskServiceForTest(root string) *task.Service {
	return task.NewService(root, task.Options{Clock: clock.Fixed(testTime), IDs: sharedIDs})
}

func newGoalServiceForTest(root string) *goal.Service {
	return goal.NewService(root, goal.Options{Clock: clock.Fixed(testTime), IDs: sharedIDs})
}

func withGoal(t *testing.T, root, title string) goal.Goal {
	t.Helper()
	result, err := newGoalServiceForTest(root).Create(goal.CreateOptions{Title: title})
	if err != nil {
		t.Fatalf("goal Create() error = %v", err)
	}
	return result.Goal
}

func withAgent(t *testing.T, root string) organization.HireResult {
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
	return result
}

func withReviewer(t *testing.T, root string) organization.HireResult {
	t.Helper()
	orgService := organization.NewService(root, organization.Options{
		Clock: clock.Fixed(testTime), IDs: sharedIDs, Exec: fexec.System(),
	})
	result, err := orgService.Hire(context.Background(), organization.HireOptions{Role: role.KeyReviewer, Provider: "shell"})
	if err != nil {
		t.Fatalf("Hire(reviewer) error = %v", err)
	}
	return result
}

func fakeShellRegistry() *runner.Registry {
	return runner.NewRegistry(runner.NewFake("shell"))
}

// readyRun creates a goal, an implementer agent, a task, and a real
// controlled-execution run that genuinely succeeds (a real file change is
// written into the run's worktree, so internal/run's own evidence-aware
// classifier — not a shortcut — is what marks it succeeded). Returns the
// run and its task.
func readyRun(t *testing.T, root string) (run.Run, task.Task) {
	t.Helper()
	g := withGoal(t, root, "Goal")
	implementer := withAgent(t, root)
	taskSvc := newTaskServiceForTest(root)
	created, err := taskSvc.Create(task.CreateOptions{
		Title: "Implement the thing", Goal: g.ID, Assignees: []string{implementer.Agent.ID},
	})
	if err != nil {
		t.Fatalf("task Create() error = %v", err)
	}

	fake := runner.NewFake("shell")
	registry := runner.NewRegistry(fake)
	runSvc := newRunServiceForTest(root, registry)

	prepResult, err := runSvc.Prepare(context.Background(), created.Task.ID, run.PrepareOptions{})
	if err != nil {
		t.Fatalf("run Prepare() error = %v", err)
	}

	worktreeAbs := filepath.Join(root, prepResult.Run.Git.Worktree)
	if err := os.WriteFile(filepath.Join(worktreeAbs, "CHANGED.md"), []byte("a real change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	realGit(t, worktreeAbs, "add", "CHANGED.md")
	realGit(t, worktreeAbs, "commit", "-q", "-m", "a real change")

	fake.ExitCode = 0
	startResult, err := runSvc.Start(context.Background(), prepResult.Run.ID, run.StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("run Start() error = %v", err)
	}
	if startResult.Run.Result.Outcome != run.OutcomeSucceeded {
		t.Fatalf("test setup: run outcome = %s, want succeeded", startResult.Run.Result.Outcome)
	}

	reloadedTask, err := taskSvc.Show(created.Task.ID)
	if err != nil {
		t.Fatal(err)
	}
	return startResult.Run, reloadedTask.Task
}

// readyDelivery prepares a delivery from a genuinely succeeded run.
func readyDelivery(t *testing.T, root string) (Delivery, run.Run, task.Task) {
	t.Helper()
	r, tk := readyRun(t, root)
	svc := newDeliveryService(root)
	result, err := svc.Prepare(context.Background(), r.ID, PrepareOptions{})
	if err != nil {
		t.Fatalf("delivery Prepare() error = %v", err)
	}
	return result.Delivery, r, tk
}
