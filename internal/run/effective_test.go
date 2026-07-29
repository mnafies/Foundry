package run

import (
	"context"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/task"
)

// legacyRun prepares and starts a run, then rewrites its stored shape to
// look exactly like a run written before Outcome existed reconciled: the
// lifecycle Status stays the legacy "succeeded" while Result.Outcome
// already carries the accurate classification — the exact combination the
// bug report described, reproduced without needing a real reconciliation
// pass.
func legacyRun(t *testing.T, svc *Service, runID string, outcome Outcome) Run {
	t.Helper()
	r, err := svc.Repository().Load(runID)
	if err != nil {
		t.Fatal(err)
	}
	r.Status = StatusSucceeded
	r.Result.Outcome = outcome
	r.Result.Status = "succeeded" // the legacy free-text field, deliberately left stale
	if err := svc.Repository().Save(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLegacySucceededWithInterventionRequiredIsResumable(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	legacyRun(t, svc, prepared.ID, OutcomeInterventionRequired)

	fake.Stdout = ""
	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err != nil {
		t.Fatalf("Resume() error = %v, want success despite legacy lifecycle status succeeded", err)
	}
}

func TestLegacySucceededWithNoChangesIsResumable(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	legacyRun(t, svc, prepared.ID, OutcomeNoChanges)

	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err != nil {
		t.Fatalf("Resume() error = %v, want success despite legacy lifecycle status succeeded", err)
	}
}

func TestEffectiveStatusReturnsOutcomeOverLifecycleStatus(t *testing.T) {
	r := Run{Status: StatusSucceeded, Result: Result{Outcome: OutcomeInterventionRequired}}
	if got := EffectiveStatus(r); got != string(OutcomeInterventionRequired) {
		t.Errorf("EffectiveStatus() = %q, want %q", got, OutcomeInterventionRequired)
	}
}

func TestEffectiveStatusFallsBackToLifecycleStatusWhenNoOutcome(t *testing.T) {
	r := Run{Status: StatusRunning}
	if got := EffectiveStatus(r); got != string(StatusRunning) {
		t.Errorf("EffectiveStatus() = %q, want %q", got, StatusRunning)
	}
}

func TestValidateReportsCoherentStatusForLegacyRun(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	legacyRun(t, svc, prepared.ID, OutcomeInterventionRequired)

	reports, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if len(reports) != 1 {
		t.Fatalf("reports = %+v, want exactly one", reports)
	}
	found := false
	for _, check := range reports[0].Checks {
		if check.Name == "status" {
			found = true
			if check.Detail != string(OutcomeInterventionRequired) {
				t.Errorf("status check detail = %q, want %q (the effective status, matching what reconciliation/display show)",
					check.Detail, OutcomeInterventionRequired)
			}
		}
	}
	if !found {
		t.Error("expected a \"status\" check in the report")
	}
}

func TestReconciliationPersistsCanonicalOutcome(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	fake.Stdout = "please approve this tool call\n"
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	// Simulate the run as it would have looked before this classifier
	// existed: succeeded, with no Outcome recorded at all.
	stale, err := svc.Repository().Load(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	stale.Result.Outcome = ""
	stale.Result.Status = "succeeded"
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
		t.Errorf("Result.Outcome = %s, want intervention_required persisted on disk", reconciled.Result.Outcome)
	}
	if reconciled.Result.Status != string(OutcomeInterventionRequired) {
		t.Errorf("Result.Status = %q, want it to match the canonical outcome too", reconciled.Result.Status)
	}
	if EffectiveStatus(reconciled) != string(OutcomeInterventionRequired) {
		t.Errorf("EffectiveStatus() = %q after reconciliation, want intervention_required", EffectiveStatus(reconciled))
	}
}

func TestResumeUsesEffectiveStatusNotRawLifecycleStatus(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	legacy := legacyRun(t, svc, prepared.ID, OutcomeNoChanges)
	// Raw lifecycle status alone would reject this; only EffectiveStatus
	// (via Outcome) makes it resumable.
	if legacy.Status != StatusSucceeded {
		t.Fatalf("test setup: Status = %s, want succeeded", legacy.Status)
	}

	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
}

func TestResumeFromLegacyInterventionRequiredPreservesWorktreeAndBranch(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	before := legacyRun(t, svc, prepared.ID, OutcomeInterventionRequired)

	fake.Stdout = ""
	resumed, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true})
	if err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
	if resumed.Run.Git.Worktree != before.Git.Worktree {
		t.Errorf("Worktree changed: %q -> %q", before.Git.Worktree, resumed.Run.Git.Worktree)
	}
	if resumed.Run.Git.Branch != before.Git.Branch {
		t.Errorf("Branch changed: %q -> %q", before.Git.Branch, resumed.Run.Git.Branch)
	}
	if resumed.Run.Execution.Attempt != before.Execution.Attempt+1 {
		t.Errorf("Attempt = %d, want %d", resumed.Run.Execution.Attempt, before.Execution.Attempt+1)
	}
}

func TestResumeFromLegacyDoesNotRestartInProgressTask(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, tk := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	legacyRun(t, svc, prepared.ID, OutcomeNoChanges)

	resumed, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true})
	if err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
	for _, w := range resumed.Warnings {
		if strings.Contains(w, "task status not updated") {
			t.Errorf("Resume() called task.Start again: %q", w)
		}
	}
	reloaded, err := newTaskService(root).Show(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Task.Status != task.StatusInProgress {
		t.Errorf("task status = %s, want in_progress", reloaded.Task.Status)
	}
}

func TestGenuinelySucceededRunWithChangesRemainsNonResumableViaLegacyPath(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	writeWorktreeChange(t, root, prepared)
	result, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Run.Result.Outcome != OutcomeSucceeded {
		t.Fatalf("test setup: Outcome = %s, want succeeded", result.Run.Result.Outcome)
	}
	if EffectiveResumable(result.Run) {
		t.Error("a genuinely succeeded run with real changes must not be effectively resumable")
	}
	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err == nil {
		t.Error("Resume() succeeded on a genuinely succeeded run; want it rejected")
	}
}

func TestFailedAndStoppedRemainResumable(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 1
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	result, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if !EffectiveResumable(result.Run) {
		t.Error("a failed run must remain effectively resumable")
	}
	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err != nil {
		t.Fatalf("Resume() on a failed run error = %v", err)
	}
}

func TestCompletedTaskStillRejectsResume(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 1
	prepared, tk := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	taskSvc := newTaskService(root)
	if _, err := taskSvc.Complete(tk.ID, task.CompleteOptions{Summary: "done", Force: true}); err != nil {
		t.Fatalf("task Complete() error = %v", err)
	}

	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err == nil {
		t.Error("Resume() succeeded despite the task being completed; want it rejected")
	}
}

func TestExecutionAggregationDoesNotCountInterventionRequiredAsSucceeded(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	legacyRun(t, svc, prepared.ID, OutcomeInterventionRequired)

	runs, err := svc.List(ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected exactly one run, got %d", len(runs))
	}
	if EffectiveStatus(runs[0]) == string(OutcomeSucceeded) {
		t.Error("an intervention_required run must not report an effective status of succeeded")
	}
}

func TestReadOnlyValidateDoesNotChangeStatusWithoutReconcile(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	legacyRun(t, svc, prepared.ID, OutcomeInterventionRequired)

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

	after, err := svc.Repository().Load(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if before.UpdatedAt != after.UpdatedAt {
		t.Error("a read-only show/status/validate (without --reconcile) modified the run on disk")
	}
}
