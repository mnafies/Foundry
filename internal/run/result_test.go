package run

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func readResultFile(t *testing.T, svc *Service, runID string) PersistedResult {
	t.Helper()
	dir, err := svc.Repository().RunDir(runID)
	if err != nil {
		t.Fatal(err)
	}
	pr, ok, err := loadResult(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatalf("result.yaml not found for run %s", runID)
	}
	return pr
}

func TestResultYAMLPersistedOnSuccess(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	// A real success needs a real change: exit 0 alone is no longer
	// enough. Write into the worktree before Start so the classifier finds
	// it once the (fake) process "finishes".
	writeWorktreeChange(t, root, prepared)

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	pr := readResultFile(t, svc, prepared.ID)
	if pr.Outcome != OutcomeSucceeded {
		t.Errorf("Outcome = %s, want succeeded", pr.Outcome)
	}
	if pr.Process.ExitCode == nil || *pr.Process.ExitCode != 0 {
		t.Errorf("ExitCode = %v, want 0", pr.Process.ExitCode)
	}
}

func TestResultYAMLPersistedOnFailure(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 3
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	pr := readResultFile(t, svc, prepared.ID)
	if pr.Outcome != OutcomeFailed {
		t.Errorf("Outcome = %s, want failed", pr.Outcome)
	}
}

func TestResultYAMLPersistedOnTimeout(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.TimedOut = true
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	pr := readResultFile(t, svc, prepared.ID)
	if pr.Outcome != OutcomeTimedOut {
		t.Errorf("Outcome = %s, want timed_out", pr.Outcome)
	}
}

func TestResultYAMLPersistedOnStop(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.Delay = 2 * time.Second
	run, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = svc.Start(context.Background(), run.ID, StartOptions{Approve: true})
	}()
	waitForStatus(t, svc, run.ID, StatusRunning)

	if _, err := stopWithRetry(t, svc, run.ID); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}

	<-done // let Start's goroutine finish before the test (and its TempDir) tears down

	pr := readResultFile(t, svc, run.ID)
	if pr.Outcome != OutcomeStopped {
		t.Errorf("Outcome = %s, want stopped", pr.Outcome)
	}
}

func TestOldRunWithoutResultYAMLStillValidatesWithCompatibilityNote(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	dir, err := svc.Repository().RunDir(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, ResultFile)); err != nil {
		t.Fatal(err)
	}

	reports, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if len(reports) != 1 || !reports[0].Valid {
		t.Fatalf("reports = %+v, want a valid report even without result.yaml", reports)
	}
	found := false
	for _, check := range reports[0].Checks {
		if check.Name == "result persistence" {
			found = true
			if check.Passed == false {
				t.Errorf("result persistence check failed instead of warning: %+v", check)
			}
		}
	}
	if !found {
		t.Error("expected a result persistence check to be reported")
	}
}
