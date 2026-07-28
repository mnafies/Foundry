package run

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStopRejectsNonActiveRun(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	run, _ := prepareOne(t, root, fake)

	svc := newRunService(root, fakeRegistry(fake))
	if _, err := svc.Stop(context.Background(), run.ID, StopOptions{}); !errors.Is(err, ErrNotActive) {
		t.Errorf("error = %v, want ErrNotActive (run is only prepared)", err)
	}
}

func TestStopEndsARunningRun(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.Delay = 2 * time.Second
	run, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	done := make(chan StartResult, 1)
	go func() {
		result, err := svc.Start(context.Background(), run.ID, StartOptions{Approve: true})
		if err != nil {
			t.Errorf("Start() error = %v", err)
		}
		done <- result
	}()

	// Give Start a moment to reach Running before stopping it.
	waitForStatus(t, svc, run.ID, StatusRunning)

	stopResult, err := stopWithRetry(t, svc, run.ID)
	if err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	if stopResult.Run.Status != StatusStopped {
		t.Errorf("Status = %s, want stopped", stopResult.Run.Status)
	}

	<-done // let Start's goroutine finish observing the fake's own timer
}

func waitForStatus(t *testing.T, svc *Service, runID string, want Status) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r, err := svc.Show(runID)
		if err == nil && r.Status == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("run %s never reached status %s", runID, want)
}

// stopWithRetry calls Stop, retrying on ErrLocked: Start releases its setup
// lock right after the run becomes visibly Running on disk, and a caller
// that just observed "Running" via waitForStatus may briefly race that
// release.
func stopWithRetry(t *testing.T, svc *Service, runID string) (StopResult, error) {
	t.Helper()
	var result StopResult
	var err error
	deadline := time.Now().Add(2 * time.Second)
	for {
		result, err = svc.Stop(context.Background(), runID, StopOptions{Reason: "no longer needed", GracePeriod: 50 * time.Millisecond})
		if err == nil || !errors.Is(err, ErrLocked) || time.Now().After(deadline) {
			return result, err
		}
		time.Sleep(10 * time.Millisecond)
	}
}
