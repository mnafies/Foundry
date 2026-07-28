package run

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/runner"
	"github.com/mnafies/foundry/internal/storage"
	"github.com/mnafies/foundry/internal/task"
)

// StartOptions describes a request to actually invoke the provider for a
// prepared run.
type StartOptions struct {
	// Approve must be true, or Approval.RequireStartApproval rejects the
	// request outright. There is no way to start a run silently.
	Approve bool

	// Foreground is accepted for CLI forward-compatibility. v0.1 only
	// implements foreground execution — Start always blocks until the
	// provider exits or times out, and never pretends otherwise.
	Foreground bool

	Timeout time.Duration
}

// StartResult reports how a run finished (v0.1 has no detached background
// mode, so Start returns only once the provider process has exited).
type StartResult struct {
	Run      Run      `json:"run"`
	Warnings []string `json:"warnings"`
}

// Start re-validates a prepared run, acquires its lock, and runs the
// provider inside the run's isolated worktree. The task backing the run is
// moved to in_progress only after the provider process has actually
// started — never before, and never as a side effect of anything else. A
// run finishing (success, failure, or timeout) never changes the task's
// status further: only an explicit task or review command does that.
func (s *Service) Start(ctx context.Context, ref string, opts StartOptions) (StartResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return StartResult{}, err
	}
	if cfg.Approval.RequireStartApproval && !opts.Approve {
		return StartResult{}, fmt.Errorf("%w: pass --approve to start this run", ErrApprovalRequired)
	}
	rt, err := s.runtime()
	if err != nil {
		return StartResult{}, err
	}

	run, err := s.repo.Find(ref)
	if err != nil {
		return StartResult{}, err
	}
	// A run reaches Start either freshly prepared (Prepared -> Approved ->
	// ...) or already approved by Resume (which moves a stopped/failed run
	// straight to Approved before handing off here).
	if run.Status != StatusPrepared && run.Status != StatusApproved {
		return StartResult{}, fmt.Errorf("%w: run %s is %s", ErrInvalidTransition, run.ID, run.Status)
	}

	// The lock guards setup (validation and the Prepared/Approved -> Running
	// transition) against a concurrent second Start or Resume on the same
	// run. It is deliberately released before the process is awaited below:
	// v0.1's foreground execution means this call blocks for the run's
	// entire duration, and holding the lock that long would make "run stop"
	// — invoked from another process while this one blocks — wait for the
	// very run it is trying to stop.
	held, err := s.repo.AcquireLock("run-"+run.ID, "start", os.Getpid(), s.hostname, s.clock.Now())
	if err != nil {
		return StartResult{}, fmt.Errorf("%w: %v", ErrLocked, err)
	}
	lockReleased := false
	releaseLock := func() {
		if !lockReleased {
			held.Release()
			lockReleased = true
		}
	}
	defer releaseLock()

	result := StartResult{Warnings: []string{}}

	t, err := s.tasks.Load(run.TaskID)
	if err != nil {
		return StartResult{}, err
	}
	// A first start requires Ready/Assigned; a resume after stop/failure
	// finds the task already InProgress from the earlier start — that is
	// expected, not a validation failure.
	if t.Status != task.StatusReady && t.Status != task.StatusAssigned && t.Status != task.StatusInProgress {
		return StartResult{}, fmt.Errorf("%w: %s is no longer ready, assigned, or in progress (%s)", ErrTaskNotExecutable, t.ID, t.Status)
	}

	rnr, ok := s.runners.Find(run.Execution.Provider)
	if !ok {
		return StartResult{}, fmt.Errorf("%w: %q has no adapter", ErrProviderUnavailable, run.Execution.Provider)
	}
	capabilities, err := rnr.Inspect(ctx)
	if err != nil || !capabilities.Available {
		return StartResult{}, fmt.Errorf("%w: %s", ErrProviderUnavailable, run.Execution.Provider)
	}
	if !capabilities.SupportsNonInteractive {
		return StartResult{}, fmt.Errorf("%w: %s", ErrNonInteractiveUnsupported, run.Execution.Provider)
	}

	dir, err := s.repo.RunDir(run.ID)
	if err != nil {
		return StartResult{}, err
	}
	worktreeAbs, err := storage.SafeJoin(s.root, run.Git.Worktree)
	if err != nil {
		return StartResult{}, fmt.Errorf("%w: %v", ErrUnsafeWorktreePath, err)
	}
	if exists, err := storage.Exists(worktreeAbs); err != nil || !exists {
		return StartResult{}, fmt.Errorf("%w: worktree for run %s is missing", ErrWorktreeCreationFailed, run.ID)
	}

	promptBytes, err := os.ReadFile(filepath.Join(dir, PromptFile))
	if err != nil {
		return StartResult{}, fmt.Errorf("reading prompt for run %s: %w", run.ID, err)
	}

	now := s.clock.Now().UTC()
	run.Status = StatusApproved
	run.Approval.StartApproved = true
	run.Approval.StartApprovedAt = &now
	run.UpdatedAt = now
	if err := s.repo.Save(run); err != nil {
		return StartResult{}, err
	}

	run.Status = StatusStarting
	run.UpdatedAt = s.clock.Now().UTC()
	if err := s.repo.Save(run); err != nil {
		return StartResult{}, err
	}
	_ = AppendEvent(dir, Event{Time: run.UpdatedAt, Type: "starting", Message: "Starting provider " + run.Execution.Provider})

	if !opts.Foreground {
		result.Warnings = append(result.Warnings, "background execution is not implemented in v0.1; running in the foreground")
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = run.Execution.Timeout
	}
	if timeout <= 0 {
		timeout = cfg.Execution.DefaultTimeout
	}

	stdout, err := os.OpenFile(filepath.Join(dir, StdoutFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return StartResult{}, err
	}
	defer stdout.Close()
	stderr, err := os.OpenFile(filepath.Join(dir, StderrFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return StartResult{}, err
	}
	defer stderr.Close()

	// The subprocess always inherits this process's full environment —
	// exactly what it would see if an operator ran the provider CLI
	// directly in their own shell, so its own authentication (an API key,
	// a config file path, a credential helper) keeps working without
	// Foundry having to know its name or ever touching its value.
	// CaptureEnvironmentAllowlist plays no part in this: it only names
	// which variable KEYS may later be recorded, as names only, in evidence.
	spec := runner.ExecutionSpec{
		Prompt:  string(promptBytes),
		WorkDir: worktreeAbs,
		Timeout: timeout,
		Env:     os.Environ(),
	}
	cmd, cmdErr := rnr.BuildCommand(spec)
	run.Execution.EnvironmentKeys = presentAllowlistedKeys(cfg.Execution.CaptureEnvironmentAllowlist)

	proc, err := rnr.Start(ctx, spec, runner.ExecutionIO{
		Stdout: newLimitedWriter(stdout, cfg.Execution.MaximumLogBytes),
		Stderr: newLimitedWriter(stderr, cfg.Execution.MaximumLogBytes),
	})
	if err != nil {
		now := s.clock.Now().UTC()
		run.Status = StatusFailed
		run.Result.Status = "failed"
		run.Result.Errors = append(run.Result.Errors, err.Error())
		run.UpdatedAt = now
		_ = s.repo.Save(run)
		_ = AppendEvent(dir, Event{Time: now, Type: "failed", Message: "provider failed to start: " + err.Error()})
		if resultErr := persistResult(dir, run, now); resultErr != nil {
			result.Warnings = append(result.Warnings, "result.yaml not written: "+resultErr.Error())
		}
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   "Provider failed to start",
			Content: fmt.Sprintf("Run %s for task %s failed to start %s: %v", run.ID, run.TaskID, run.Execution.Provider, err),
			Tags:    []string{"run", "execution", "failure"},
			Source:  memory.SourceAgent,
		})
		result.Run = run
		return result, fmt.Errorf("%w: %v", ErrProviderUnavailable, err)
	}

	pid := proc.PID()
	startedAt := s.clock.Now().UTC()
	if cmdErr == nil {
		run.Execution.Command = append([]string{cmd.Path}, cmd.Args...)
	}
	run.Execution.PID = &pid
	run.Execution.StartedAt = &startedAt
	run.Execution.Timeout = timeout
	run.Status = StatusRunning
	run.UpdatedAt = startedAt
	if err := s.repo.Save(run); err != nil {
		return StartResult{}, err
	}
	_ = AppendEvent(dir, Event{Time: startedAt, Type: "running", Message: "Provider started", PID: pid})

	// Release the setup lock before blocking: see the comment where it was
	// acquired. "run stop", called from another process while this call
	// blocks here, takes over from this point (it signals the PID recorded
	// above directly; it does not need this lock to do that). Released as
	// soon as the run is visibly Running on disk, so a concurrent "run stop"
	// is never left waiting on a lock this call no longer needs.
	releaseLock()

	// The task moves to in_progress only now — after the process is
	// confirmed to have actually started, never before. On a resume, the
	// task is already in_progress from the first start; calling task.Start
	// again would be both redundant and rejected by task.Service.Start
	// (which only accepts Ready/Assigned), producing a spurious warning on
	// every single resume. Only the first start needs to make this call.
	if t.Status == task.StatusReady || t.Status == task.StatusAssigned {
		taskSvc := task.NewService(s.root, task.Options{Clock: s.clock, IDs: s.ids})
		if _, err := taskSvc.Start(t.ID, task.StartOptions{Force: true}); err != nil {
			result.Warnings = append(result.Warnings, "task status not updated: "+err.Error())
		}
	}

	exitResult, waitErr := proc.Wait(ctx)

	finishedAt := s.clock.Now().UTC()

	// A concurrent "run stop" may have already transitioned this run to
	// Stopping/Stopped and terminated the process out from under this Wait.
	// That call's outcome wins: this goroutine's own Wait naturally observed
	// the resulting kill, and must not overwrite "stopped" with "failed".
	current, reloadErr := s.repo.Find(run.ID)
	if reloadErr == nil && (current.Status == StatusStopping || current.Status == StatusStopped) {
		result.Run = current
		return result, nil
	}

	run.Execution.FinishedAt = &finishedAt
	exitCode := exitResult.ExitCode
	run.Execution.ExitCode = &exitCode

	switch {
	case exitResult.TimedOut:
		run.Status = StatusTimedOut
		run.Result.Status = "timed_out"
		run.Result.Errors = append(run.Result.Errors, "provider execution exceeded its timeout")
	case waitErr != nil:
		run.Status = StatusFailed
		run.Result.Status = "failed"
		run.Result.Errors = append(run.Result.Errors, waitErr.Error())
	case exitCode == 0:
		run.Status = StatusSucceeded
		run.Result.Status = "succeeded"
	default:
		run.Status = StatusFailed
		run.Result.Status = "failed"
		run.Result.Errors = append(run.Result.Errors, fmt.Sprintf("provider exited with code %d", exitCode))
	}
	run.UpdatedAt = finishedAt
	if err := s.repo.Save(run); err != nil {
		return StartResult{}, err
	}
	_ = AppendEvent(dir, Event{Time: finishedAt, Type: string(run.Status), Message: "Provider finished", ExitCode: &exitCode})
	if err := persistResult(dir, run, finishedAt); err != nil {
		result.Warnings = append(result.Warnings, "result.yaml not written: "+err.Error())
	}

	switch run.Status {
	case StatusTimedOut:
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   "Provider run timed out",
			Content: fmt.Sprintf("Run %s for task %s timed out after %s.", run.ID, run.TaskID, timeout),
			Tags:    []string{"run", "execution", "timeout"},
			Source:  memory.SourceAgent,
		})
	case StatusFailed:
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   "Provider run failed",
			Content: fmt.Sprintf("Run %s for task %s finished with a failure (exit code %d).", run.ID, run.TaskID, exitCode),
			Tags:    []string{"run", "execution", "failure"},
			Source:  memory.SourceAgent,
		})
	case StatusSucceeded:
		s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
			Title:   "Provider run succeeded",
			Content: fmt.Sprintf("Run %s for task %s completed successfully. Review its evidence before deciding the task is complete.", run.ID, run.TaskID),
			Tags:    []string{"run", "execution", "success"},
			Source:  memory.SourceAgent,
		})
	}

	result.Run = run
	return result, nil
}

// presentAllowlistedKeys reports which allowlisted variable NAMES are set in
// this process's environment — names only, never values. It exists purely
// to populate evidence metadata; it has no bearing on what a subprocess
// receives, which is always the full environment.
func presentAllowlistedKeys(allowlist []string) []string {
	var keys []string
	for _, key := range allowlist {
		if _, ok := os.LookupEnv(key); ok {
			keys = append(keys, key)
		}
	}
	return keys
}
