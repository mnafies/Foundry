package run

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mnafies/foundry/internal/storage"
)

// ResumeOptions describes a request to resume a stopped or failed run.
type ResumeOptions struct {
	Approve    bool
	Foreground bool
	Notes      string
}

// Resume re-approves a stopped or failed run to try again in the same
// worktree and on the same branch. It never discards the previous attempt's
// output: prompt.md gains a note about what happened last time, and the
// prior stdout/stderr logs are kept — Start appends to them rather than
// truncating.
func (s *Service) Resume(ctx context.Context, ref string, opts ResumeOptions) (StartResult, error) {
	cfg, err := s.repo.Ensure()
	if err != nil {
		return StartResult{}, err
	}
	if cfg.Approval.RequireResumeApproval && !opts.Approve {
		return StartResult{}, fmt.Errorf("%w: pass --approve to resume this run", ErrApprovalRequired)
	}

	run, err := s.repo.Find(ref)
	if err != nil {
		return StartResult{}, err
	}
	// Stopped and failed are always resumable by lifecycle status alone.
	// A run whose process exited zero (lifecycle status Succeeded) is also
	// resumable when its classified work Outcome says the work itself is
	// not actually done yet — intervention_required (the provider stopped
	// waiting on a human) or no_changes (nothing was produced when a
	// change was expected). A genuinely succeeded run is not resumable.
	resumable := run.Status == StatusStopped || run.Status == StatusFailed ||
		(run.Status == StatusSucceeded && run.Result.Outcome.Resumable())
	if !resumable {
		return StartResult{}, fmt.Errorf("%w: run %s is %s (%s), not resumable", ErrCannotResume, run.ID, run.Status, run.Result.Outcome)
	}

	dir, err := s.repo.RunDir(run.ID)
	if err != nil {
		return StartResult{}, err
	}
	if err := appendResumeNote(dir, run, opts.Notes); err != nil {
		return StartResult{}, err
	}

	// Preserve the attempt that just ended — its result.yaml, stdout.log
	// and stderr.log — under snapshots/ before anything below starts
	// overwriting or appending to them. Resume must never silently lose a
	// prior attempt's evidence.
	if err := snapshotAttempt(dir, run.Execution.Attempt); err != nil {
		return StartResult{}, fmt.Errorf("preserving attempt %d's logs and result: %w", run.Execution.Attempt, err)
	}

	// Now that the prior attempt's logs are safely snapshotted, truncate
	// the live stdout.log/stderr.log: Start appends to them, and an
	// interaction-required or no-changes classification must judge the new
	// attempt's own output, not still find an old attempt's "please
	// approve" sitting in the same file forever. Nothing is lost — the
	// original content is exactly what was just copied into snapshots/.
	if err := truncateLog(dir, StdoutFile); err != nil {
		return StartResult{}, fmt.Errorf("resetting stdout.log for the new attempt: %w", err)
	}
	if err := truncateLog(dir, StderrFile); err != nil {
		return StartResult{}, fmt.Errorf("resetting stderr.log for the new attempt: %w", err)
	}

	now := s.clock.Now().UTC()
	run.Execution.Attempt++
	run.Execution.PID = nil
	run.Execution.StartedAt = nil
	run.Execution.FinishedAt = nil
	run.Execution.ExitCode = nil
	run.Execution.StopRequestedAt = nil
	// The previous attempt's classification is now history, preserved in
	// its snapshot above — the new attempt starts with a clean evidence
	// slate rather than carrying forward stale changed-files/outcome data
	// that this attempt hasn't earned yet.
	run.Result.Outcome = ""
	run.Result.InterventionReason = ""
	run.Result.ChangedFiles = nil
	run.Result.Commits = nil
	run.Result.Acceptance = ""
	run.Status = StatusApproved
	run.Approval.ResumeApproved = true
	run.Approval.ResumeApprovedAt = &now
	run.UpdatedAt = now
	if err := s.repo.Save(run); err != nil {
		return StartResult{}, err
	}
	_ = AppendEvent(dir, Event{Time: now, Type: "resumed", Message: fmt.Sprintf("Resuming as attempt %d", run.Execution.Attempt+1)})

	return s.Start(ctx, run.ID, StartOptions{Approve: true, Foreground: opts.Foreground})
}

// appendResumeNote rewrites prompt.md with a short note about the prior
// attempt's result, so the provider sees what happened without anyone
// hand-editing the original instructions away.
func appendResumeNote(dir string, run Run, notes string) error {
	path := filepath.Join(dir, PromptFile)
	existing, err := storage.ReadText(path)
	if err != nil {
		return err
	}

	var b strings.Builder
	b.WriteString(existing)
	b.WriteString("\n\n## Resume Note\n\n")
	b.WriteString(fmt.Sprintf("A previous attempt (attempt %d) ended with status %q.\n", run.Execution.Attempt+1, run.Status))
	if run.Result.Summary != "" {
		fmt.Fprintf(&b, "Previous summary: %s\n", run.Result.Summary)
	}
	if len(run.Result.Errors) > 0 {
		fmt.Fprintf(&b, "Previous errors: %s\n", strings.Join(run.Result.Errors, "; "))
	}
	if notes != "" {
		fmt.Fprintf(&b, "Operator notes: %s\n", notes)
	}
	b.WriteString("Continue the work in this same worktree — do not discard or repeat completed work unnecessarily.\n")

	return storage.WriteText(path, b.String())
}
