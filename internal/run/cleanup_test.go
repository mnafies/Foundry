package run

import (
	"context"
	"errors"
	"testing"

	"github.com/mnafies/foundry/internal/storage"
)

func TestCleanupRequiresApproval(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: false}); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("error = %v, want ErrApprovalRequired", err)
	}
}

func TestCleanupRejectsActiveRun(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true}); !errors.Is(err, ErrCleanupUnsafe) {
		t.Errorf("error = %v, want ErrCleanupUnsafe (run is still prepared/active)", err)
	}
}

func TestCleanupRemovesWorktreeKeepsMetadata(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	started, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	worktreeAbs, err := storage.SafeJoin(root, started.Run.Git.Worktree)
	if err != nil {
		t.Fatal(err)
	}

	result, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	if result.Run.Status != StatusCleaned {
		t.Errorf("Status = %s, want cleaned", result.Run.Status)
	}
	if exists, _ := storage.Exists(worktreeAbs); exists {
		t.Errorf("worktree %q still exists after cleanup", worktreeAbs)
	}

	dir, err := svc.Repository().RunDir(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if exists, _ := storage.Exists(dir); !exists {
		t.Errorf("run directory %q was removed; metadata must be kept", dir)
	}
}

func TestCleanupRefusesUnmergedBranchWithoutForce(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	started, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	worktreeAbs, err := storage.SafeJoin(root, started.Run.Git.Worktree)
	if err != nil {
		t.Fatal(err)
	}
	realGit(t, worktreeAbs, "commit", "--allow-empty", "-q", "-m", "unmerged work")

	if _, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true, DeleteBranch: true}); !errors.Is(err, ErrUnmergedBranch) {
		t.Errorf("error = %v, want ErrUnmergedBranch", err)
	}

	// Force still allows it.
	if _, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true, DeleteBranch: true, Force: true}); err != nil {
		t.Errorf("Cleanup() with --force error = %v", err)
	}
}
