package run

import (
	"os"
	"testing"
	"time"
)

func TestAcquireLockRejectsWhileHeldByLiveProcess(t *testing.T) {
	root := t.TempDir()
	repo := NewRepository(root)
	if _, err := repo.Ensure(); err != nil {
		t.Fatal(err)
	}

	held, err := repo.AcquireLock("run_1", "start", os.Getpid(), "host", time.Now())
	if err != nil {
		t.Fatalf("AcquireLock() error = %v", err)
	}
	defer held.Release()

	if _, err := repo.AcquireLock("run_1", "stop", os.Getpid(), "host", time.Now()); err == nil {
		t.Fatal("expected a second AcquireLock on the same name to fail")
	}
}

func TestAcquireLockReclaimsStaleLockFromDeadProcess(t *testing.T) {
	root := t.TempDir()
	repo := NewRepository(root)
	if _, err := repo.Ensure(); err != nil {
		t.Fatal(err)
	}

	// PID 1 << 30 does not exist as a real process; the "acquired_at" is far
	// enough in the past to count as stale.
	deadPID := 1 << 30
	stale := time.Now().Add(-StaleLockAge - time.Hour)
	if _, err := repo.AcquireLock("run_1", "start", deadPID, "host", stale); err != nil {
		t.Fatal(err)
	}

	held, err := repo.AcquireLock("run_1", "stop", os.Getpid(), "host", time.Now())
	if err != nil {
		t.Fatalf("expected the stale lock to be reclaimed, got error: %v", err)
	}
	held.Release()
}

func TestReleaseIsSafeToCallTwice(t *testing.T) {
	root := t.TempDir()
	repo := NewRepository(root)
	if _, err := repo.Ensure(); err != nil {
		t.Fatal(err)
	}
	held, err := repo.AcquireLock("run_1", "start", os.Getpid(), "host", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	held.Release()
	held.Release()
}
