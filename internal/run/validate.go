package run

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/mnafies/foundry/internal/storage"
)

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
func (s *Service) Validate(ctx context.Context, ref string) ([]ValidationReport, error) {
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
		reports = append(reports, s.validateOne(run, seenActiveTask))
	}
	return reports, nil
}

func (s *Service) validateOne(run Run, seenActiveTask map[string]string) ValidationReport {
	report := ValidationReport{RunID: run.ID, Valid: true}

	if _, err := ParseStatus(string(run.Status)); err != nil {
		report.fail("status", "unknown status "+string(run.Status))
	} else {
		report.pass("status", string(run.Status))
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
			if run.Status.Active() {
				if exists, existsErr := storage.Exists(abs); existsErr != nil || !exists {
					report.fail("worktree presence", "worktree missing for an active run")
				} else {
					report.pass("worktree presence", "present")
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

	return report
}
