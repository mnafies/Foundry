package run

import (
	"context"
	"encoding/json"
	"testing"
)

func TestCleanupDisplaysLifecycleCleaned(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	started, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if started.Run.Result.Outcome != OutcomeSucceeded {
		t.Fatalf("test setup: Outcome = %s, want succeeded", started.Run.Result.Outcome)
	}

	cleaned, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	if cleaned.Run.Status != StatusCleaned {
		t.Fatalf("Status = %s, want cleaned", cleaned.Run.Status)
	}

	if got := EffectiveStatus(cleaned.Run); got != string(StatusCleaned) {
		t.Errorf("EffectiveStatus() = %q, want cleaned — a stale succeeded Outcome must not override cleanup", got)
	}
}

func TestCleanupPreservesWorkOutcomeSucceeded(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	cleaned, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}

	if cleaned.Run.Result.Outcome != OutcomeSucceeded {
		t.Errorf("Result.Outcome = %s, want succeeded (cleanup must not touch it)", cleaned.Run.Result.Outcome)
	}
	if len(cleaned.Run.Result.ChangedFiles) == 0 {
		t.Error("ChangedFiles lost during cleanup")
	}
}

func TestCleanedRunIsNotResumable(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	cleaned, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}

	if EffectiveResumable(cleaned.Run) {
		t.Error("a cleaned run must not be effectively resumable")
	}
	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err == nil {
		t.Error("Resume() succeeded on a cleaned run; want it rejected")
	}
}

func TestCleanedRunDoesNotCountAsActive(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	cleaned, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}

	if cleaned.Run.Status.Active() {
		t.Error("a cleaned run must not report as active")
	}
	count, err := svc.Repository().ActiveCount()
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("ActiveCount() = %d, want 0 after cleanup", count)
	}
}

func TestCleanedRunDoesNotCountUnderLifecycleSucceeded(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true}); err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}

	runs, err := svc.List(ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected exactly one run, got %d", len(runs))
	}
	if EffectiveStatus(runs[0]) == string(OutcomeSucceeded) {
		t.Error("a cleaned run's effective status must not read as succeeded")
	}
	if runs[0].Status != StatusCleaned {
		t.Errorf("Status = %s, want cleaned", runs[0].Status)
	}
}

func TestCleanupWorkOutcomeVisibleInHumanOutput(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	cleaned, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}

	// The package itself has no terminal renderer (that lives in cmd), but
	// both fields a renderer would need are present and distinct on the Run
	// it would print from.
	if cleaned.Run.Status != StatusCleaned {
		t.Fatalf("Status = %s, want cleaned", cleaned.Run.Status)
	}
	if cleaned.Run.Result.Outcome != OutcomeSucceeded {
		t.Fatalf("Result.Outcome = %s, want succeeded", cleaned.Run.Result.Outcome)
	}
}

func TestCleanupWorkOutcomeVisibleInJSON(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	cleaned, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}

	data, err := json.Marshal(cleaned.Run)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Status string `json:"status"`
		Result struct {
			Outcome string `json:"outcome"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Status != string(StatusCleaned) {
		t.Errorf("JSON status = %q, want cleaned", decoded.Status)
	}
	if decoded.Result.Outcome != string(OutcomeSucceeded) {
		t.Errorf("JSON result.outcome = %q, want succeeded", decoded.Result.Outcome)
	}
}

func TestValidateAcceptsAbsentWorktreeForCleanedRun(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true}); err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}

	reports, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if len(reports) != 1 || !reports[0].Valid {
		t.Fatalf("reports = %+v, want a valid report for a properly cleaned run", reports)
	}
	found := false
	for _, check := range reports[0].Checks {
		if check.Name == "worktree presence" {
			found = true
			if !check.Passed {
				t.Errorf("worktree presence check failed for a correctly cleaned run: %+v", check)
			}
		}
	}
	if !found {
		t.Error("expected a worktree presence check to be reported for a cleaned run")
	}
}

func TestValidateRejectsPresentWorktreeForCleanedRun(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	started, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	// Mark the run cleaned without actually removing the worktree —
	// canonical metadata now disagrees with disk reality.
	stale, err := svc.Repository().Load(started.Run.ID)
	if err != nil {
		t.Fatal(err)
	}
	stale.Status = StatusCleaned
	if err := svc.Repository().Save(stale); err != nil {
		t.Fatal(err)
	}

	reports, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if len(reports) != 1 || reports[0].Valid {
		t.Fatalf("reports = %+v, want an invalid report when a cleaned run's worktree still exists", reports)
	}
}

func TestReconciliationStillWorksForInterventionRequiredAfterCleanedFix(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	fake.Stdout = "please approve this tool call\n"
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	stale, err := svc.Repository().Load(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	stale.Result.Outcome = ""
	if err := svc.Repository().Save(stale); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{Reconcile: true}); err != nil {
		t.Fatalf("Validate(reconcile) error = %v", err)
	}
	reconciled, err := svc.Repository().Load(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reconciled.Result.Outcome != OutcomeInterventionRequired {
		t.Errorf("Result.Outcome = %s, want intervention_required", reconciled.Result.Outcome)
	}
}

func TestReconciliationStillWorksForNoChangesAfterCleanedFix(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	stale, err := svc.Repository().Load(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stale.Result.Outcome != OutcomeNoChanges {
		t.Fatalf("test setup: Outcome = %s, want no_changes", stale.Result.Outcome)
	}
	stale.Result.Outcome = ""
	if err := svc.Repository().Save(stale); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{Reconcile: true}); err != nil {
		t.Fatalf("Validate(reconcile) error = %v", err)
	}
	reconciled, err := svc.Repository().Load(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reconciled.Result.Outcome != OutcomeNoChanges {
		t.Errorf("Result.Outcome = %s, want no_changes", reconciled.Result.Outcome)
	}
}

func TestLegacySucceededWithInterventionRemainsResumableBeforeCleanup(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	legacyRun(t, svc, prepared.ID, OutcomeInterventionRequired)

	if !EffectiveResumable(mustLoad(t, svc, prepared.ID)) {
		t.Error("a legacy succeeded+intervention_required run must remain resumable before cleanup")
	}
}

func TestCleanupLifecycleTakesPrecedenceAfterCleanup(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	writeWorktreeChange(t, root, mustLoad(t, svc, prepared.ID))
	legacyRun(t, svc, prepared.ID, OutcomeInterventionRequired)

	// Before cleanup: intervention_required wins over the legacy succeeded
	// lifecycle status, and the run is resumable.
	if EffectiveStatus(mustLoad(t, svc, prepared.ID)) != string(OutcomeInterventionRequired) {
		t.Fatalf("test setup: expected intervention_required before cleanup")
	}

	cleaned, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}

	// After cleanup: the cleaned lifecycle status wins over everything,
	// including a still-recorded intervention_required Outcome.
	if EffectiveStatus(cleaned.Run) != string(StatusCleaned) {
		t.Errorf("EffectiveStatus() = %q after cleanup, want cleaned", EffectiveStatus(cleaned.Run))
	}
	if cleaned.Run.Result.Outcome != OutcomeInterventionRequired {
		t.Errorf("Result.Outcome = %s, cleanup must not have changed it", cleaned.Run.Result.Outcome)
	}
}

func TestReadOnlyCommandsSideEffectFreeAroundCleanup(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, err := svc.Cleanup(context.Background(), prepared.ID, CleanupOptions{Approve: true}); err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}

	before, err := svc.Repository().Load(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Show(prepared.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Status(prepared.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.List(ListFilter{}); err != nil {
		t.Fatal(err)
	}

	after, err := svc.Repository().Load(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if before.UpdatedAt != after.UpdatedAt {
		t.Error("a read-only show/status/validate/list call modified a cleaned run on disk")
	}
}

func mustLoad(t *testing.T, svc *Service, runID string) Run {
	t.Helper()
	r, err := svc.Repository().Load(runID)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
