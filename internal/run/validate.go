package run

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/mnafies/foundry/internal/storage"
)

// ValidateOptions narrows a validation pass.
type ValidateOptions struct {
	// Reconcile re-classifies a run's stored outcome from its already-
	// persisted evidence (logs, and the worktree if it still exists) —
	// without rerunning the provider. It exists for exactly the case that
	// exposed the false-success gap: a run classified "succeeded" before
	// this release's evidence-aware policy existed. Off by default:
	// ordinary "run validate" never rewrites a run's state.
	Reconcile bool
}

// Check is one pass/fail assertion in a validation report.
type Check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

// ValidationReport is the result of validating one run, or the whole store.
type ValidationReport struct {
	RunID  string  `json:"run_id,omitempty"`
	Checks []Check `json:"checks"`
	Valid  bool    `json:"valid"`
}

func (r *ValidationReport) pass(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, Passed: true, Detail: detail})
}

func (r *ValidationReport) fail(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, Passed: false, Detail: detail})
	r.Valid = false
}

// Validate checks one run (or, with an empty ref, the entire run store) for
// internal consistency: schema, ID linkage, status coherence, and safety
// invariants that must never be violated regardless of how a run got into
// its current state.
func (s *Service) Validate(ctx context.Context, ref string, opts ValidateOptions) ([]ValidationReport, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return nil, err
	}

	var runs []Run
	if ref == "" {
		all, err := s.repo.LoadAll()
		if err != nil {
			return nil, err
		}
		runs = all
	} else {
		run, err := s.repo.Find(ref)
		if err != nil {
			return nil, err
		}
		runs = []Run{run}
	}

	seenActiveTask := map[string]string{}
	reports := make([]ValidationReport, 0, len(runs))
	for _, run := range runs {
		report := ValidationReport{RunID: run.ID, Valid: true}
		if opts.Reconcile {
			run = s.reconcileOne(ctx, run, &report)
		}
		s.validateInto(&report, run, seenActiveTask)
		reports = append(reports, report)
	}
	return reports, nil
}

// reconcileOne re-classifies a run whose lifecycle status is Succeeded —
// the one status a bare exit code can make falsely optimistic — from its
// already-persisted evidence, without rerunning the provider. Any other
// status is left untouched: failed, timed_out, and stopped are already
// accurate classifications of what the process did.
func (s *Service) reconcileOne(ctx context.Context, run Run, report *ValidationReport) Run {
	if run.Status != StatusSucceeded {
		return run
	}
	dir, err := s.repo.RunDir(run.ID)
	if err != nil {
		report.fail("reconciliation", "run directory: "+err.Error())
		return run
	}

	interaction := detectInteractionRequired(run.Execution.Provider, readLogFile(dir, StdoutFile), readLogFile(dir, StderrFile))

	// Evidence is refreshed from the worktree only if it still exists — a
	// cleaned-up run's already-persisted changed files/commits are the best
	// available truth, never invented.
	changedFiles, commits := run.Result.ChangedFiles, run.Result.Commits
	if worktreeAbs, err := storage.SafeJoin(s.root, run.Git.Worktree); err == nil {
		if exists, _ := storage.Exists(worktreeAbs); exists {
			changedFiles, commits = s.collectChangeEvidence(ctx, run)
		}
	}

	exitCode := 0
	if run.Execution.ExitCode != nil {
		exitCode = *run.Execution.ExitCode
	}
	decision := classify(ClassifyInput{
		ExitCode:     exitCode,
		Interaction:  interaction,
		ChangedFiles: len(changedFiles),
		Commits:      len(commits),
		Expect:       run.Expectations.RepositoryChanges,
	})

	previous := run.Result.Outcome
	if previous == "" {
		previous = OutcomeSucceeded // runs written before Outcome existed were, by definition, recorded as succeeded
	}
	if decision.Outcome == previous {
		report.pass("reconciliation", "already accurate: "+string(decision.Outcome))
		return run
	}

	now := s.clock.Now().UTC()
	run.Result.Outcome = decision.Outcome
	run.Result.Status = string(decision.Outcome)
	run.Result.Summary = decision.Summary
	run.Result.InterventionReason = decision.InterventionReason
	run.Result.ChangedFiles = changedFiles
	run.Result.Commits = commits
	if run.Result.Acceptance == "" {
		run.Result.Acceptance = AcceptanceUnverified
	}
	run.UpdatedAt = now

	if err := s.repo.Save(run); err != nil {
		report.fail("reconciliation", "saving reconciled run: "+err.Error())
		return run
	}
	_ = AppendEvent(dir, Event{
		Time: now, Type: "reconciled",
		Message: fmt.Sprintf("Reclassified from %s to %s: %s", previous, decision.Outcome, decision.Summary),
	})
	if err := persistReconciledResult(dir, run, now); err != nil {
		report.fail("reconciliation", "writing result.yaml: "+err.Error())
	} else {
		report.pass("reconciliation", fmt.Sprintf("reclassified %s -> %s", previous, decision.Outcome))
	}
	return run
}

func (s *Service) validateInto(report *ValidationReport, run Run, seenActiveTask map[string]string) {

	if _, err := ParseStatus(string(run.Status)); err != nil {
		report.fail("status", "unknown status "+string(run.Status))
	} else {
		// The displayed detail is the run's EffectiveStatus, not the raw
		// lifecycle Status: this is the same value reconciliation and every
		// other display path use, so a report never says "reconciliation:
		// intervention_required" on one line and "status: succeeded" on the
		// next for the same run. The lifecycle Status itself is still what
		// gets legality-checked above.
		report.pass("status", EffectiveStatus(run))
	}

	if _, err := s.tasks.Load(run.TaskID); err != nil {
		report.fail("task linkage", run.TaskID+": "+err.Error())
	} else {
		report.pass("task linkage", run.TaskID)
	}

	if run.GoalID != "" {
		if _, err := s.goals.Load(run.GoalID); err != nil {
			report.fail("goal linkage", run.GoalID+": "+err.Error())
		} else {
			report.pass("goal linkage", run.GoalID)
		}
	}

	if run.PlanID != "" {
		if _, err := s.plans.Load(run.PlanID); err != nil {
			report.fail("plan linkage", run.PlanID+": "+err.Error())
		} else {
			report.pass("plan linkage", run.PlanID)
		}
	}

	if run.Execution.Provider == "" {
		report.fail("provider", "no provider recorded")
	} else if _, ok := s.runners.Find(run.Execution.Provider); !ok {
		report.fail("provider", "no adapter for "+run.Execution.Provider)
	} else {
		report.pass("provider", run.Execution.Provider)
	}

	if run.Git.Worktree != "" {
		abs, err := storage.SafeJoin(s.root, run.Git.Worktree)
		if err != nil {
			report.fail("worktree path", err.Error())
		} else {
			report.pass("worktree path", abs)
			switch {
			case run.Status.Active():
				if exists, existsErr := storage.Exists(abs); existsErr != nil || !exists {
					report.fail("worktree presence", "worktree missing for an active run")
				} else {
					report.pass("worktree presence", "present")
				}
			case run.Status == StatusCleaned:
				// Cleanup's own job is removing the worktree; canonical
				// metadata (Status: cleaned) claims it did. An absent
				// worktree confirms that; one still present on disk is a
				// policy violation worth surfacing, not silently ignored.
				if exists, existsErr := storage.Exists(abs); existsErr == nil && exists {
					report.fail("worktree presence", "run is cleaned, but its worktree still exists on disk")
				} else {
					report.pass("worktree presence", "absent (cleaned)")
				}
			}
		}
	}

	if run.Status.Active() {
		if owner, ok := seenActiveTask[run.TaskID]; ok {
			report.fail("concurrency", fmt.Sprintf("task %s has more than one active run (%s, %s)", run.TaskID, owner, run.ID))
		} else {
			seenActiveTask[run.TaskID] = run.ID
		}
	}

	switch run.Status {
	case StatusRunning:
		if run.Execution.PID == nil {
			report.fail("process state", "running with no recorded PID")
		} else {
			report.pass("process state", fmt.Sprintf("pid %d", *run.Execution.PID))
		}
	case StatusSucceeded, StatusFailed, StatusTimedOut:
		if run.Execution.ExitCode == nil && run.Status != StatusTimedOut {
			report.fail("process state", "terminal status with no recorded exit code")
		}
	}

	// result.yaml is written for every run that finishes from this release
	// on; a run that finished before this existed (or was written by an
	// older Foundry version) is still a perfectly valid, readable run — its
	// absence is reported so it's visible, but it never fails validation.
	switch run.Status {
	case StatusSucceeded, StatusFailed, StatusTimedOut, StatusStopped, StatusCancelled:
		if dir, err := s.repo.RunDir(run.ID); err == nil {
			if exists, _ := storage.Exists(filepath.Join(dir, ResultFile)); exists {
				report.pass("result persistence", "result.yaml present")
			} else {
				report.pass("result persistence", "no result.yaml (older run; compatibility)")
			}
		}
	}
}
