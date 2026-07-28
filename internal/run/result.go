package run

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mnafies/foundry/internal/storage"
)

// ProcessOutcome is what the provider subprocess itself did — nothing more.
// An exit code of zero only ever describes this.
type ProcessOutcome struct {
	// Status is "exited", "killed" (stopped or timed out), or "not_started"
	// (the run never got a process, e.g. it failed before Start).
	Status     string     `yaml:"status" json:"status"`
	ExitCode   *int       `yaml:"exit_code" json:"exit_code"`
	StartedAt  *time.Time `yaml:"started_at" json:"started_at"`
	FinishedAt *time.Time `yaml:"finished_at" json:"finished_at"`
}

// WorkOutcome is what the classifier decided actually happened to the work,
// as distinct from the bare process exit.
type WorkOutcome struct {
	Outcome      Outcome  `yaml:"outcome" json:"outcome"`
	ChangedFiles []string `yaml:"changed_files,omitempty" json:"changed_files,omitempty"`
	Commits      []string `yaml:"commits,omitempty" json:"commits,omitempty"`
}

// AcceptanceInfo is whether the work has been checked against the task's
// acceptance criteria — always human, never Foundry itself.
type AcceptanceInfo struct {
	Status AcceptanceStatus `yaml:"status" json:"status"`
}

// FailureInfo explains a non-succeeded outcome in a stable, machine-readable
// shape, alongside the free-text Summary.
type FailureInfo struct {
	Kind    string `yaml:"kind" json:"kind"`
	Summary string `yaml:"summary" json:"summary"`
}

// Failure kinds recorded in FailureInfo.Kind.
const (
	FailureKindProviderInteractionRequired = "provider_interaction_required"
	FailureKindExpectedChangesMissing      = "expected_changes_missing"
	FailureKindProcessError                = "process_error"
	FailureKindTimeout                     = "timeout"
	FailureKindStopped                     = "stopped"
)

// PersistedResult is result.yaml: a durable, structured snapshot of a run
// attempt's outcome, written every time an attempt finishes. It never
// carries an environment value, a token, or a credential — only process and
// work outcomes, evidence-derived facts, and enough identifying metadata to
// read result.yaml on its own, independent of run.yaml.
type PersistedResult struct {
	Version int `yaml:"version" json:"version"`

	RunID    string `yaml:"run_id" json:"run_id"`
	TaskID   string `yaml:"task_id" json:"task_id"`
	Attempt  int    `yaml:"attempt" json:"attempt"`
	Provider string `yaml:"provider" json:"provider"`

	Process    ProcessOutcome `yaml:"process" json:"process"`
	Work       WorkOutcome    `yaml:"work" json:"work"`
	Acceptance AcceptanceInfo `yaml:"acceptance" json:"acceptance"`

	// Outcome duplicates Work.Outcome at the top level: the examples this
	// schema follows read result.yaml's status at a glance without having
	// to descend into "work". Both are always kept in sync.
	Outcome   Outcome      `yaml:"outcome" json:"outcome"`
	Failure   *FailureInfo `yaml:"failure,omitempty" json:"failure,omitempty"`
	Summary   string       `yaml:"summary,omitempty" json:"summary,omitempty"`
	Resumable bool         `yaml:"resumable" json:"resumable"`

	// Reconciled is set when this result.yaml was rewritten by "run
	// validate --reconcile" rather than produced live by a run — so a
	// reconciled result is always distinguishable from an original one.
	Reconciled   bool       `yaml:"reconciled,omitempty" json:"reconciled,omitempty"`
	ReconciledAt *time.Time `yaml:"reconciled_at,omitempty" json:"reconciled_at,omitempty"`

	RecordedAt time.Time `yaml:"recorded_at" json:"recorded_at"`
}

// processStatus derives ProcessOutcome.Status from a run's own recorded
// outcome, so callers don't have to re-derive it from Status/Outcome logic.
func processStatus(outcome Outcome, exitCode *int) string {
	if exitCode == nil {
		return "not_started"
	}
	switch outcome {
	case OutcomeTimedOut, OutcomeStopped:
		return "killed"
	default:
		return "exited"
	}
}

// buildPersistedResult assembles result.yaml's contents from a run's
// current Result — shared by a live run finishing and by reconciliation
// rewriting a stored outcome from existing evidence.
func buildPersistedResult(run Run, now time.Time) PersistedResult {
	var failure *FailureInfo
	switch run.Result.Outcome {
	case OutcomeInterventionRequired:
		failure = &FailureInfo{Kind: FailureKindProviderInteractionRequired, Summary: run.Result.InterventionReason}
	case OutcomeNoChanges:
		failure = &FailureInfo{Kind: FailureKindExpectedChangesMissing, Summary: run.Result.Summary}
	case OutcomeFailed:
		failure = &FailureInfo{Kind: FailureKindProcessError, Summary: run.Result.Summary}
	case OutcomeTimedOut:
		failure = &FailureInfo{Kind: FailureKindTimeout, Summary: run.Result.Summary}
	case OutcomeStopped:
		failure = &FailureInfo{Kind: FailureKindStopped, Summary: run.Result.Summary}
	}

	acceptance := run.Result.Acceptance
	if acceptance == "" {
		acceptance = AcceptanceUnverified
	}

	return PersistedResult{
		Version:  1,
		RunID:    run.ID,
		TaskID:   run.TaskID,
		Attempt:  run.Execution.Attempt,
		Provider: run.Execution.Provider,
		Process: ProcessOutcome{
			Status:     processStatus(run.Result.Outcome, run.Execution.ExitCode),
			ExitCode:   run.Execution.ExitCode,
			StartedAt:  run.Execution.StartedAt,
			FinishedAt: run.Execution.FinishedAt,
		},
		Work: WorkOutcome{
			Outcome:      run.Result.Outcome,
			ChangedFiles: run.Result.ChangedFiles,
			Commits:      run.Result.Commits,
		},
		Acceptance: AcceptanceInfo{Status: acceptance},
		Outcome:    run.Result.Outcome,
		Failure:    failure,
		Summary:    run.Result.Summary,
		Resumable:  run.Result.Outcome.Resumable(),
		RecordedAt: now.UTC(),
	}
}

// persistResult writes result.yaml for a run attempt that has just reached
// a classified outcome. It is called at every point in this package where
// such a transition happens, so result.yaml is never left stale or
// unwritten for a run that finished.
func persistResult(dir string, run Run, now time.Time) error {
	return storage.WriteYAML(filepath.Join(dir, ResultFile), buildPersistedResult(run, now))
}

// persistReconciledResult writes result.yaml for a run whose outcome was
// just rewritten by explicit reconciliation rather than produced live — the
// written record is marked Reconciled so it is always distinguishable from
// an original result.
func persistReconciledResult(dir string, run Run, now time.Time) error {
	pr := buildPersistedResult(run, now)
	pr.Reconciled = true
	reconciledAt := now.UTC()
	pr.ReconciledAt = &reconciledAt
	return storage.WriteYAML(filepath.Join(dir, ResultFile), pr)
}

// loadResult reads result.yaml, when present. A run prepared before this
// field existed (or one whose attempt has not yet finished) simply has none
// — that is a normal, valid state, not an error.
func loadResult(dir string) (PersistedResult, bool, error) {
	path := filepath.Join(dir, ResultFile)
	exists, err := storage.Exists(path)
	if err != nil {
		return PersistedResult{}, false, err
	}
	if !exists {
		return PersistedResult{}, false, nil
	}
	var pr PersistedResult
	if err := storage.ReadYAML(path, &pr); err != nil {
		return PersistedResult{}, false, err
	}
	return pr, true, nil
}

// snapshotAttempt preserves the previous attempt's result.yaml, stdout.log
// and stderr.log under snapshots/ before a resume starts overwriting them —
// "resume" must never silently discard what an earlier attempt produced.
func snapshotAttempt(dir string, attempt int) error {
	snapshotDir := filepath.Join(dir, SnapshotsDir)
	if err := storage.EnsureDir(snapshotDir); err != nil {
		return err
	}
	for _, name := range []string{ResultFile, StdoutFile, StderrFile} {
		src := filepath.Join(dir, name)
		exists, err := storage.Exists(src)
		if err != nil || !exists {
			continue
		}
		dst := filepath.Join(snapshotDir, attemptSnapshotName(attempt, name))
		if err := copyFile(src, dst); err != nil {
			return err
		}
	}
	return nil
}

func attemptSnapshotName(attempt int, name string) string {
	return "attempt_" + strconv.Itoa(attempt) + "_" + name
}

// truncateLog empties a run's log file in place, for the start of a new
// attempt — called only after the previous content has already been
// snapshotted. A missing file is not an error: there may be nothing to
// truncate yet.
func truncateLog(dir, name string) error {
	path := filepath.Join(dir, name)
	if exists, err := storage.Exists(path); err != nil || !exists {
		return nil
	}
	return os.Truncate(path, 0)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
