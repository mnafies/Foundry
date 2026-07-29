package run

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/runner"
	"github.com/mnafies/foundry/internal/storage"
	"github.com/mnafies/foundry/internal/task"
)

func newFakeShellRunner() *runner.Fake {
	return runner.NewFake("shell")
}

func TestPrepareCreatesWorktreeBranchAndPrompt(t *testing.T) {
	root := testProject(t)
	tk, _ := withReadyTask(t, root)
	svc := newRunService(root, fakeRegistry(newFakeShellRunner()))

	result, err := svc.Prepare(context.Background(), tk.ID, PrepareOptions{})
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	run := result.Run
	if run.Status != StatusPrepared {
		t.Errorf("Status = %s, want prepared", run.Status)
	}
	if run.Git.Worktree == "" || run.Git.Branch == "" {
		t.Fatalf("run = %+v, want worktree and branch set", run)
	}
	abs, err := storage.SafeJoin(root, run.Git.Worktree)
	if err != nil {
		t.Fatal(err)
	}
	if exists, _ := storage.Exists(abs); !exists {
		t.Errorf("worktree %q does not exist", abs)
	}
	if exists, _ := storage.Exists(filepath.Join(abs, "README.md")); !exists {
		t.Errorf("worktree does not contain the base commit's files")
	}

	dir, err := svc.Repository().RunDir(run.ID)
	if err != nil {
		t.Fatal(err)
	}
	promptText, err := storage.ReadText(filepath.Join(dir, PromptFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(promptText, "Do not push") {
		t.Errorf("prompt.md missing forbidden-actions note:\n%s", promptText)
	}
	if !strings.Contains(promptText, tk.Title) {
		t.Errorf("prompt.md missing task title:\n%s", promptText)
	}

	contextText, err := storage.ReadText(filepath.Join(dir, ContextFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(contextText, run.Git.BaseCommit) {
		t.Errorf("context.md missing base commit:\n%s", contextText)
	}

	// The task itself must be untouched by preparation.
	reloaded, err := newTaskService(root).Show(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Task.Status != tk.Status {
		t.Errorf("task status changed to %s during prepare", reloaded.Task.Status)
	}
}

func TestPrepareRejectsUnknownTask(t *testing.T) {
	root := testProject(t)
	withReadyTask(t, root) // ensure the store is initialized

	svc := newRunService(root, fakeRegistry(newFakeShellRunner()))
	if _, err := svc.Prepare(context.Background(), "task_does_not_exist", PrepareOptions{}); !errors.Is(err, ErrTaskNotExecutable) {
		t.Errorf("error = %v, want ErrTaskNotExecutable", err)
	}
}

func TestPrepareRejectsIncompleteDependencies(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	a := withAgent(t, root)
	taskSvc := newTaskService(root)

	blocker, err := taskSvc.Create(task.CreateOptions{Title: "Blocker", Goal: g.ID, NoReview: true})
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := taskSvc.Create(task.CreateOptions{
		Title: "Dependent", Goal: g.ID, NoReview: true,
		Assignees: []string{a.ID}, DependsOn: []string{blocker.Task.ID},
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := newRunService(root, fakeRegistry(newFakeShellRunner()))
	if _, err := svc.Prepare(context.Background(), dependent.Task.ID, PrepareOptions{}); !errors.Is(err, ErrDependenciesIncomplete) {
		t.Errorf("error = %v, want ErrDependenciesIncomplete", err)
	}
}

func TestPrepareRejectsUnavailableProvider(t *testing.T) {
	root := testProject(t)
	tk, _ := withReadyTask(t, root)

	fake := newFakeShellRunner()
	fake.Capable.Available = false
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Prepare(context.Background(), tk.ID, PrepareOptions{}); !errors.Is(err, ErrProviderUnavailable) {
		t.Errorf("error = %v, want ErrProviderUnavailable", err)
	}
}

func TestPrepareFailsPreflightWithoutScopedPermissions(t *testing.T) {
	root := testProject(t)
	tk, _ := withReadyTask(t, root)

	fake := newFakeShellRunner()
	fake.Capable.SupportsScopedPermissions = false
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Prepare(context.Background(), tk.ID, PrepareOptions{}); !errors.Is(err, ErrUnsafePermissionMode) {
		t.Errorf("error = %v, want ErrUnsafePermissionMode", err)
	}
}

func TestPrepareRejectsDuplicateActiveRun(t *testing.T) {
	root := testProject(t)
	tk, _ := withReadyTask(t, root)
	svc := newRunService(root, fakeRegistry(newFakeShellRunner()))

	if _, err := svc.Prepare(context.Background(), tk.ID, PrepareOptions{}); err != nil {
		t.Fatalf("first Prepare() error = %v", err)
	}
	if _, err := svc.Prepare(context.Background(), tk.ID, PrepareOptions{}); !errors.Is(err, ErrTaskHasActiveRun) {
		t.Errorf("second Prepare() error = %v, want ErrTaskHasActiveRun", err)
	}
}

func TestPrepareRejectsConcurrencyLimit(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	a := withAgent(t, root)
	taskSvc := newTaskService(root)
	svc := newRunService(root, fakeRegistry(newFakeShellRunner()))

	cfg, err := svc.Repository().Ensure()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Execution.MaximumConcurrentRuns = 1
	if err := svc.Repository().SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}

	first, err := taskSvc.Create(task.CreateOptions{Title: "First", Goal: g.ID, NoReview: true, Assignees: []string{a.ID}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := taskSvc.Create(task.CreateOptions{Title: "Second", Goal: g.ID, NoReview: true, Assignees: []string{a.ID}})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Prepare(context.Background(), first.Task.ID, PrepareOptions{}); err != nil {
		t.Fatalf("first Prepare() error = %v", err)
	}
	if _, err := svc.Prepare(context.Background(), second.Task.ID, PrepareOptions{}); !errors.Is(err, ErrConcurrencyLimit) {
		t.Errorf("second Prepare() error = %v, want ErrConcurrencyLimit", err)
	}
}

func TestPrepareNoWorktreeSkipsGit(t *testing.T) {
	root := testProject(t)
	tk, _ := withReadyTask(t, root)
	svc := newRunService(root, fakeRegistry(newFakeShellRunner()))

	result, err := svc.Prepare(context.Background(), tk.ID, PrepareOptions{NoWorktree: true})
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	if result.Run.Git.Worktree != "" {
		t.Errorf("Worktree = %q, want empty", result.Run.Git.Worktree)
	}
}
