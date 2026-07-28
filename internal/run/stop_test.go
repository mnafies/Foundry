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

	// Start releases its setup lock right after the run becomes visibly
	// Running on disk; Stop may briefly race that release, so retry on a
	// lock error rather than treating it as a hard failure.
	var stopResult StopResult
	var err error
	deadline := time.Now().Add(2 * time.Second)
	for {
		stopResult, err = svc.Stop(context.Background(), run.ID, StopOptions{Reason: "no longer needed", GracePeriod: 50 * time.Millisecond})
		if err == nil || !errors.Is(err, ErrLocked) || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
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
