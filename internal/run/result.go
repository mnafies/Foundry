package run

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mnafies/foundry/internal/storage"
)

// PersistedResult is result.yaml: a durable, structured snapshot of a run's
// outcome, written every time a run reaches a terminal-for-this-attempt
// status. It never carries an environment value, a token, or a credential —
// only the same Result fields already embedded in run.yaml, plus enough
// identifying metadata to read result.yaml on its own.
type PersistedResult struct {
	Version int `yaml:"version" json:"version"`

	RunID    string `yaml:"run_id" json:"run_id"`
	TaskID   string `yaml:"task_id" json:"task_id"`
	Status   Status `yaml:"status" json:"status"`
	Attempt  int    `yaml:"attempt" json:"attempt"`
	Provider string `yaml:"provider" json:"provider"`

	ExitCode   *int       `yaml:"exit_code" json:"exit_code"`
	StartedAt  *time.Time `yaml:"started_at" json:"started_at"`
	FinishedAt *time.Time `yaml:"finished_at" json:"finished_at"`

	Result Result `yaml:"result" json:"result"`

	RecordedAt time.Time `yaml:"recorded_at" json:"recorded_at"`
}

// persistResult writes result.yaml for a run that has just reached a
// terminal-for-this-attempt status (succeeded, failed, timed_out, stopped,
// or cancelled). It is called at every point in this package where such a
// transition happens, so result.yaml is never left stale or unwritten for a
// run that finished.
func persistResult(dir string, run Run, now time.Time) error {
	pr := PersistedResult{
		Version:    1,
		RunID:      run.ID,
		TaskID:     run.TaskID,
		Status:     run.Status,
		Attempt:    run.Execution.Attempt,
		Provider:   run.Execution.Provider,
		ExitCode:   run.Execution.ExitCode,
		StartedAt:  run.Execution.StartedAt,
		FinishedAt: run.Execution.FinishedAt,
		Result:     run.Result,
		RecordedAt: now.UTC(),
	}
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
