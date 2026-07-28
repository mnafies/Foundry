package run

import (
	"context"
	"errors"
	"testing"

	"github.com/mnafies/foundry/internal/runner"
	"github.com/mnafies/foundry/internal/task"
)

func prepareOne(t *testing.T, root string, fake *runner.Fake) (Run, task.Task) {
	t.Helper()
	tk, _ := withReadyTask(t, root)
	svc := newRunService(root, fakeRegistry(fake))
	result, err := svc.Prepare(context.Background(), tk.ID, PrepareOptions{})
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	return result.Run, tk
}

// newFakeClaudeRunner returns a Fake registered under provider ID "claude",
// so tests exercising Claude-specific behaviour (its interaction-required
// classifier) run against a fake carrying that provider's name, without
// needing a real Claude Code binary installed.
func newFakeClaudeRunner() *runner.Fake {
	return runner.NewFake("claude")
}

// prepareOneAsClaude prepares a run exactly like prepareOne, but overrides
// the resolved provider to "claude" (regardless of the agent's own
// provider) — the override PrepareOptions already supports for exactly
// this purpose.
func prepareOneAsClaude(t *testing.T, root string, fake *runner.Fake) (Run, task.Task) {
	t.Helper()
	tk, _ := withReadyTask(t, root)
	svc := newRunService(root, fakeRegistry(fake))
	result, err := svc.Prepare(context.Background(), tk.ID, PrepareOptions{Provider: "claude"})
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	return result.Run, tk
}

func TestStartRequiresApproval(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	run, _ := prepareOne(t, root, fake)

	svc := newRunService(root, fakeRegistry(fake))
	if _, err := svc.Start(context.Background(), run.ID, StartOptions{Approve: false}); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("error = %v, want ErrApprovalRequired", err)
	}
}

func TestStartSucceedsAndMovesTaskInProgress(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 0
	run, tk := prepareOne(t, root, fake)

	svc := newRunService(root, fakeRegistry(fake))
	result, err := svc.Start(context.Background(), run.ID, StartOptions{Approve: true, Foreground: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Run.Status != StatusSucceeded {
		t.Errorf("Status = %s, want succeeded", result.Run.Status)
	}
	if result.Run.Execution.PID == nil || *result.Run.Execution.PID == 0 {
		t.Errorf("PID not recorded")
	}
	if result.Run.Execution.ExitCode == nil || *result.Run.Execution.ExitCode != 0 {
		t.Errorf("ExitCode = %v, want 0", result.Run.Execution.ExitCode)
	}

	reloaded, err := newTaskService(root).Show(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Task.Status != task.StatusInProgress {
		t.Errorf("task status = %s, want in_progress", reloaded.Task.Status)
	}
}

func TestStartRecordsFailureExitCode(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 7
	run, _ := prepareOne(t, root, fake)

	svc := newRunService(root, fakeRegistry(fake))
	result, err := svc.Start(context.Background(), run.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Run.Status != StatusFailed {
		t.Errorf("Status = %s, want failed", result.Run.Status)
	}
	if result.Run.Execution.ExitCode == nil || *result.Run.Execution.ExitCode != 7 {
		t.Errorf("ExitCode = %v, want 7", result.Run.Execution.ExitCode)
	}
}

func TestStartRecordsTimeout(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.TimedOut = true
	run, _ := prepareOne(t, root, fake)

	svc := newRunService(root, fakeRegistry(fake))
	result, err := svc.Start(context.Background(), run.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Run.Status != StatusTimedOut {
		t.Errorf("Status = %s, want timed_out", result.Run.Status)
	}
}

func TestStartCapturesStdoutAndStderr(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.Stdout = "hello from the provider\n"
	fake.Stderr = "a warning\n"
	run, _ := prepareOne(t, root, fake)

	svc := newRunService(root, fakeRegistry(fake))
	if _, err := svc.Start(context.Background(), run.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	logs, err := svc.Logs(run.ID, LogsOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if logs.Stdout != fake.Stdout {
		t.Errorf("Stdout = %q, want %q", logs.Stdout, fake.Stdout)
	}
	if logs.Stderr != fake.Stderr {
		t.Errorf("Stderr = %q, want %q", logs.Stderr, fake.Stderr)
	}
}

func TestStartRejectsAlreadyTerminalRun(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	run, _ := prepareOne(t, root, fake)

	svc := newRunService(root, fakeRegistry(fake))
	if _, err := svc.Start(context.Background(), run.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("first Start() error = %v", err)
	}
	if _, err := svc.Start(context.Background(), run.ID, StartOptions{Approve: true}); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("second Start() error = %v, want ErrInvalidTransition", err)
	}
}
