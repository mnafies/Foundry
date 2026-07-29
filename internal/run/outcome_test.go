package run

import (
	"context"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/task"
)

func TestStartExitZeroWithInteractionOutputIsInterventionRequired(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	fake.Stdout = "I need permission to write to PRODUCT.md — please approve the Write tool call so I can update it.\n"
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	result, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Run.Result.Outcome != OutcomeInterventionRequired {
		t.Errorf("Outcome = %s, want intervention_required", result.Run.Result.Outcome)
	}
	if result.Run.Result.InterventionReason == "" {
		t.Error("InterventionReason is empty")
	}
	// The lifecycle Status stays "succeeded" (the process did exit zero);
	// it is the classified Outcome, not Status, that must not claim success.
	if result.Run.Status != StatusSucceeded {
		t.Errorf("Status = %s, want succeeded (lifecycle fact)", result.Run.Status)
	}
}

func TestStartExitZeroNoChangesOnChangeRequiredTaskIsNoChanges(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOne(t, root, fake) // withReadyTask defaults to type "feature" -> required
	svc := newRunService(root, fakeRegistry(fake))

	result, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Run.Result.Outcome != OutcomeNoChanges {
		t.Errorf("Outcome = %s, want no_changes", result.Run.Result.Outcome)
	}
}

func TestStartExitZeroNoChangesOnAnalysisOnlyTaskSucceeds(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	a := withAgent(t, root)
	taskSvc := newTaskService(root)
	tk, err := taskSvc.Create(task.CreateOptions{
		Title: "Investigate the flaky test", Goal: g.ID, NoReview: true, Assignees: []string{a.ID}, Type: "research",
	})
	if err != nil {
		t.Fatal(err)
	}

	fake := newFakeShellRunner()
	fake.ExitCode = 0
	svc := newRunService(root, fakeRegistry(fake))
	prepResult, err := svc.Prepare(context.Background(), tk.Task.ID, PrepareOptions{})
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	if prepResult.Run.Expectations.RepositoryChanges != RepositoryChangesOptional {
		t.Fatalf("Expectations.RepositoryChanges = %s, want optional for a research task", prepResult.Run.Expectations.RepositoryChanges)
	}

	result, err := svc.Start(context.Background(), prepResult.Run.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Run.Result.Outcome != OutcomeSucceeded {
		t.Errorf("Outcome = %s, want succeeded for a no-change analysis-only task", result.Run.Result.Outcome)
	}
}

func TestStartExpectChangesOverrideForcesNoChangesEvenForOptionalType(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	a := withAgent(t, root)
	taskSvc := newTaskService(root)
	tk, err := taskSvc.Create(task.CreateOptions{
		Title: "Review the design", Goal: g.ID, NoReview: true, Assignees: []string{a.ID}, Type: "review",
	})
	if err != nil {
		t.Fatal(err)
	}

	fake := newFakeShellRunner()
	fake.ExitCode = 0
	svc := newRunService(root, fakeRegistry(fake))
	prepResult, err := svc.Prepare(context.Background(), tk.Task.ID, PrepareOptions{ExpectChanges: true})
	if err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	if prepResult.Run.Expectations.RepositoryChanges != RepositoryChangesRequired {
		t.Fatalf("Expectations.RepositoryChanges = %s, want required (explicit override)", prepResult.Run.Expectations.RepositoryChanges)
	}

	result, err := svc.Start(context.Background(), prepResult.Run.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Run.Result.Outcome != OutcomeNoChanges {
		t.Errorf("Outcome = %s, want no_changes (operator explicitly required changes)", result.Run.Result.Outcome)
	}
}

func TestInterventionRequiredRunIsResumable(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	fake.Stdout = "please approve this tool call\n"
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	first, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if first.Run.Result.Outcome != OutcomeInterventionRequired {
		t.Fatalf("Outcome = %s, want intervention_required", first.Run.Result.Outcome)
	}

	fake.Stdout = ""
	writeWorktreeChange(t, root, first.Run)
	resumed, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true})
	if err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
	if resumed.Run.Result.Outcome != OutcomeSucceeded {
		t.Errorf("Outcome = %s, want succeeded after resume with a real change", resumed.Run.Result.Outcome)
	}
	if resumed.Run.Git.Worktree != first.Run.Git.Worktree || resumed.Run.Git.Branch != first.Run.Git.Branch {
		t.Error("resume must reuse the same worktree and branch")
	}
}

func TestNoChangesRunIsResumable(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	first, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if first.Run.Result.Outcome != OutcomeNoChanges {
		t.Fatalf("Outcome = %s, want no_changes", first.Run.Result.Outcome)
	}

	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
}

func TestGenuinelySucceededRunIsNotResumable(t *testing.T) {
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
		t.Fatalf("Outcome = %s, want succeeded", result.Run.Result.Outcome)
	}

	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err == nil {
		t.Error("a genuinely succeeded run must not be resumable")
	}
}

func TestResumeFromInterventionRequiredDoesNotCallTaskStartAgain(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	fake.Stdout = "please approve this tool call\n"
	prepared, tk := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	resumed, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true})
	if err != nil {
		t.Fatalf("Resume() error = %v", err)
	}
	for _, w := range resumed.Warnings {
		if strings.Contains(w, "task status not updated") {
			t.Errorf("Resume() produced a spurious task-start warning: %q", w)
		}
	}
	reloaded, err := newTaskService(root).Show(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Task.Status != task.StatusInProgress {
		t.Errorf("task status = %s, want in_progress (task remains in progress across resumes)", reloaded.Task.Status)
	}
}

func TestMemoryNotRecordedAsSucceededForInterventionRequired(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	fake.Stdout = "please approve this tool call\n"
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	rt, err := svc.runtime()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := rt.Memory.List(memory.Filter{Category: memory.Fact})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Title, "succeeded") {
			t.Errorf("found a success memory fact for an intervention_required run: %+v", e)
		}
	}
	found := false
	for _, e := range entries {
		if e.Title == "Provider run requires intervention" {
			found = true
		}
	}
	if !found {
		t.Error("expected a 'Provider run requires intervention' memory fact")
	}
}

func TestMemoryDoesNotDuplicateIdenticalInterventionFacts(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	fake.Stdout = "please approve this tool call\n"
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("first Start() error = %v", err)
	}
	if _, err := svc.Resume(context.Background(), prepared.ID, ResumeOptions{Approve: true}); err != nil {
		t.Fatalf("Resume() error = %v", err)
	}

	rt, err := svc.runtime()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := rt.Memory.List(memory.Filter{Category: memory.Fact})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range entries {
		if e.Title == "Provider run requires intervention" && strings.Contains(e.Content, prepared.ID) {
			count++
		}
	}
	if count != 1 {
		t.Errorf("intervention fact recorded %d times for the same run, want exactly 1", count)
	}
}

func TestReadOnlyCommandsDoNotMutateMemory(t *testing.T) {
	root := testProject(t)
	fake := newFakeClaudeRunner()
	fake.ExitCode = 0
	fake.Stdout = "please approve this tool call\n"
	prepared, _ := prepareOneAsClaude(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	rt, err := svc.runtime()
	if err != nil {
		t.Fatal(err)
	}
	before, err := rt.Memory.List(memory.Filter{Category: memory.Fact})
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

	after, err := rt.Memory.List(memory.Filter{Category: memory.Fact})
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("read-only commands changed memory: before %d entries, after %d", len(before), len(after))
	}
}
