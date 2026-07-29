package run

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/runner"
)

// StopOptions describes a request to end a run's provider process.
type StopOptions struct {
	Reason string

	// GracePeriod overrides the configured stop grace period.
	GracePeriod time.Duration
}

// StopResult reports the outcome of a stop request.
type StopResult struct {
	Run      Run      `json:"run"`
	Warnings []string `json:"warnings"`
}

// Stop asks a run's provider process to end. Only a running or starting run
// can be stopped. Termination is graceful first (SIGTERM to the process
// group where supported), then forceful after a grace period. The task
// backing the run is left exactly as it is — stopping a run is not a
// judgment about the task, and never deletes any code the provider wrote.
func (s *Service) Stop(ctx context.Context, ref string, opts StopOptions) (StopResult, error) {
	rt, err := s.runtime()
	if err != nil {
		return StopResult{}, err
	}
	run, err := s.repo.Find(ref)
	if err != nil {
		return StopResult{}, err
	}
	if run.Status != StatusRunning && run.Status != StatusStarting {
		return StopResult{}, fmt.Errorf("%w: run %s is %s, not running or starting", ErrNotActive, run.ID, run.Status)
	}

	held, err := s.repo.AcquireLock("run-"+run.ID, "stop", os.Getpid(), s.hostname, s.clock.Now())
	if err != nil {
		return StopResult{}, fmt.Errorf("%w: %v", ErrLocked, err)
	}
	defer held.Release()

	result := StopResult{Warnings: []string{}}
	dir, err := s.repo.RunDir(run.ID)
	if err != nil {
		return StopResult{}, err
	}

	now := s.clock.Now().UTC()
	run.Status = StatusStopping
	run.Execution.StopRequestedAt = &now
	run.UpdatedAt = now
	if err := s.repo.Save(run); err != nil {
		return StopResult{}, err
	}
	_ = AppendEvent(dir, Event{Time: now, Type: "stopping", Message: "Stop requested: " + opts.Reason})

	if run.Execution.PID != nil {
		pid := *run.Execution.PID
		if err := runner.TerminatePID(pid); err != nil {
			result.Warnings = append(result.Warnings, "sending SIGTERM: "+err.Error())
		}

		grace := opts.GracePeriod
		if grace <= 0 {
			cfg, cfgErr := s.repo.LoadConfig()
			if cfgErr == nil {
				grace = cfg.Execution.StopGracePeriod
			}
		}
		if grace <= 0 {
			grace = 10 * time.Second
		}

		deadline := time.Now().Add(grace)
		for time.Now().Before(deadline) && processAlive(pid) {
			time.Sleep(200 * time.Millisecond)
		}
		if processAlive(pid) {
			if err := runner.ForceKillPID(pid); err != nil {
				result.Warnings = append(result.Warnings, "sending SIGKILL: "+err.Error())
			}
		}
	}

	finishedAt := s.clock.Now().UTC()
	run.Status = StatusStopped
	run.Result.Status = string(OutcomeStopped)
	run.Result.Outcome = OutcomeStopped
	if run.Result.Acceptance == "" {
		run.Result.Acceptance = AcceptanceUnverified
	}
	run.Result.Summary = "Stopped: " + valueOr(opts.Reason, "no reason given")
	run.Execution.FinishedAt = &finishedAt
	run.UpdatedAt = finishedAt
	if err := s.repo.Save(run); err != nil {
		return StopResult{}, err
	}
	_ = AppendEvent(dir, Event{Time: finishedAt, Type: "stopped", Message: "Run stopped: " + opts.Reason})
	if err := persistResult(dir, run, finishedAt); err != nil {
		result.Warnings = append(result.Warnings, "result.yaml not written: "+err.Error())
	}

	s.rememberOnceForRun(rt, &result.Warnings, memory.Fact, run.ID, memory.Input{
		Title:   "Run manually stopped",
		Content: fmt.Sprintf("Run %s for task %s was stopped: %s", run.ID, run.TaskID, valueOr(opts.Reason, "no reason given")),
		Tags:    []string{"run", "execution", "stop"},
		Source:  memory.SourceAgent,
	})

	result.Run = run
	return result, nil
}

func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
