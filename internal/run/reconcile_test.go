package run

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// forceFalseSuccess builds exactly the shape of the real SecureLens
// regression: a run persisted as succeeded, exit code 0, whose captured
// stdout actually shows the provider asking for permission and whose
// worktree has no changes relative to base — a false success this
// release's own classifier would never produce, standing in for a run
// written before the classifier existed.
func forceFalseSuccess(t *testing.T, svc *Service, runID string) {
	t.Helper()
	run, err := svc.Repository().Load(runID)
	if err != nil {
		t.Fatal(err)
	}
	run.Result.Outcome = ""
	run.Result.Status = "succeeded"
	if err := svc.Repository().Save(run); err != nil {
		t.Fatal(err)
	}
	dir, err := svc.Repository().RunDir(runID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, StdoutFile),
		[]byte("I need permission to write to PRODUCT.md — please approve the Write tool call so I can update it.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, ResultFile)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestReconcileReclassifiesFalseSuccess(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	forceFalseSuccess(t, svc, prepared.ID)

	reports, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{Reconcile: true})
	if err != nil {
		t.Fatalf("Validate(reconcile) error = %v", err)
	}
	if len(reports) != 1 || !reports[0].Valid {
		t.Fatalf("reports = %+v, want one valid report", reports)
	}

	reconciled, err := svc.Show(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reconciled.Result.Outcome != OutcomeInterventionRequired {
		t.Errorf("Outcome = %s, want intervention_required after reconciliation", reconciled.Result.Outcome)
	}
	// The lifecycle Status, the original exit code, and the task remain
	// untouched by reconciliation.
	if reconciled.Status != StatusSucceeded {
		t.Errorf("Status = %s, changed by reconciliation; it must not be", reconciled.Status)
	}
	if reconciled.Execution.ExitCode == nil || *reconciled.Execution.ExitCode != 0 {
		t.Errorf("ExitCode changed by reconciliation; it must not be")
	}
}

func TestReconcileAppendsAnEvent(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	forceFalseSuccess(t, svc, prepared.ID)

	dir, err := svc.Repository().RunDir(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	before, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{Reconcile: true}); err != nil {
		t.Fatalf("Validate(reconcile) error = %v", err)
	}

	after, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) <= len(before) {
		t.Fatalf("no event appended by reconciliation: before %d, after %d", len(before), len(after))
	}
	last := after[len(after)-1]
	if last.Type != "reconciled" {
		t.Errorf("last event type = %q, want reconciled", last.Type)
	}
	// Every original event is still present, in order (compared by value,
	// not by the ExitCode pointer's address, which differs every time an
	// event is freshly unmarshalled from disk).
	for i, e := range before {
		got := after[i]
		sameExitCode := (e.ExitCode == nil && got.ExitCode == nil) ||
			(e.ExitCode != nil && got.ExitCode != nil && *e.ExitCode == *got.ExitCode)
		if e.Type != got.Type || e.Message != got.Message || !e.Time.Equal(got.Time) || !sameExitCode {
			t.Errorf("original event %d changed: %+v -> %+v", i, e, got)
		}
	}
}

func TestReconcilePreservesPreviousAttemptResults(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 1
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("first Start() error = %v", err)
	}

	fake.ExitCode = 0
	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
	forceFalseSuccess(t, svc, prepared.ID)

	dir, err := svc.Repository().RunDir(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	snapshotPath := filepath.Join(dir, SnapshotsDir, "attempt_0_"+ResultFile)
	before, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatalf("attempt 0's snapshotted result.yaml is missing: %v", err)
	}

	if _, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{Reconcile: true}); err != nil {
		t.Fatalf("Validate(reconcile) error = %v", err)
	}

	after, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("reconciliation modified a previous attempt's snapshotted result.yaml")
	}
}

func TestLegacyRunWithoutOutcomeFieldRemainsReadable(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 0
	writeWorktreeChange(t, root, func() Run {
		prepared, _ := prepareOne(t, root, fake)
		return prepared
	}())
	svc := newRunService(root, fakeRegistry(fake))

	runs, err := svc.List(ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected exactly one prepared run, got %d", len(runs))
	}
	if _, err := svc.Start(context.Background(), runs[0].ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	// Simulate a run.yaml written by a version of Foundry before Outcome
	// existed: clear the field entirely, as if it had never been in the
	// YAML that was read.
	completed, err := svc.Repository().Load(runs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	completed.Result.Outcome = ""
	if err := svc.Repository().Save(completed); err != nil {
		t.Fatal(err)
	}

	shown, err := svc.Show(runs[0].ID)
	if err != nil {
		t.Fatalf("Show() on a legacy-shaped run errored: %v", err)
	}
	if shown.Result.Outcome != "" {
		t.Fatalf("test setup broke: Outcome = %q, want empty", shown.Result.Outcome)
	}
	if displayStatusForTest(shown) != "succeeded" {
		t.Errorf("display status for a legacy run with no Outcome = %q, want it to fall back to the lifecycle status", displayStatusForTest(shown))
	}

	reports, err := svc.Validate(context.Background(), runs[0].ID, ValidateOptions{})
	if err != nil {
		t.Fatalf("Validate() on a legacy-shaped run errored: %v", err)
	}
	if len(reports) != 1 || !reports[0].Valid {
		t.Fatalf("reports = %+v, want one valid report", reports)
	}
}

// displayStatusForTest mirrors cmd's displayStatus fallback rule (Outcome
// if set, else lifecycle Status) without importing the cmd package.
func displayStatusForTest(r Run) string {
	if r.Result.Outcome != "" {
		return string(r.Result.Outcome)
	}
	return string(r.Status)
}

func TestReconcileOnlyChangesSucceededRuns(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 1
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	result, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Run.Result.Outcome != OutcomeFailed {
		t.Fatalf("test setup: Outcome = %s, want failed", result.Run.Result.Outcome)
	}

	reports, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{Reconcile: true})
	if err != nil {
		t.Fatalf("Validate(reconcile) error = %v", err)
	}
	for _, check := range reports[0].Checks {
		if check.Name == "reconciliation" && strings.Contains(check.Detail, "reclassified") {
			t.Errorf("reconciliation touched a failed run, which was already accurately classified: %+v", check)
		}
	}
}
