package run

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/storage"
	"github.com/mnafies/foundry/internal/task"
)

func TestResumeRequiresApproval(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 1
	run, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), run.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, err := svc.Resume(context.Background(), run.ID, ResumeOptions{Approve: false}); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("error = %v, want ErrApprovalRequired", err)
	}
}

func TestResumeRejectsActiveRun(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	run, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Resume(context.Background(), run.ID, ResumeOptions{Approve: true}); !errors.Is(err, ErrCannotResume) {
		t.Errorf("error = %v, want ErrCannotResume (run is only prepared)", err)
	}
}

func TestResumeRetriesInSameWorktreeAndIncrementsAttempt(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 1
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	failed, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if failed.Run.Status != StatusFailed {
		t.Fatalf("Status = %s, want failed", failed.Run.Status)
	}

	fake.ExitCode = 0
	resumed, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true, Notes: "fixed the flaky bit"})
	if err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
	if resumed.Run.Status != StatusSucceeded {
		t.Errorf("Status = %s, want succeeded", resumed.Run.Status)
	}
	if resumed.Run.Git.Worktree != failed.Run.Git.Worktree || resumed.Run.Git.Branch != failed.Run.Git.Branch {
		t.Errorf("resume changed worktree/branch: %+v vs %+v", resumed.Run.Git, failed.Run.Git)
	}
	if resumed.Run.Execution.Attempt != 1 {
		t.Errorf("Attempt = %d, want 1", resumed.Run.Execution.Attempt)
	}

	dir, err := svc.Repository().RunDir(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	promptText, err := storage.ReadText(dir + "/" + PromptFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(promptText, "Resume Note") || !strings.Contains(promptText, "fixed the flaky bit") {
		t.Errorf("prompt.md missing resume note:\n%s", promptText)
	}
}

func TestResumeDoesNotCallTaskStartAgain(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 1
	prepared, tk := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("first Start() error = %v", err)
	}

	// The first start already moved the task to in_progress; resuming must
	// not call task.Service.Start a second time (it would reject an
	// already-in_progress task and produce a spurious warning every resume).
	fake.ExitCode = 0
	resumed, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true})
	if err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
	for _, w := range resumed.Warnings {
		if strings.Contains(w, "task status not updated") {
			t.Errorf("Resume() produced a spurious task-start warning: %q", w)
		}
	}

	reloaded, err := newTaskService(root).Show(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Task.Status != task.StatusInProgress {
		t.Errorf("task status = %s, want in_progress", reloaded.Task.Status)
	}
}
