package delivery

import (
	"context"
	"errors"
	"testing"

	"github.com/mnafies/foundry/internal/run"
	"github.com/mnafies/foundry/internal/runner"
	"github.com/mnafies/foundry/internal/task"
)

func TestPrepareInitializesDeliveryStore(t *testing.T) {
	root := testProject(t)
	svc := newDeliveryService(root)
	if initialized, err := svc.Initialized(); err != nil || initialized {
		t.Fatalf("Initialized() = %v, %v, want false before first use", initialized, err)
	}
	if _, err := svc.Repository().Ensure(); err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
}

func TestDefaultConfigGenerated(t *testing.T) {
	root := testProject(t)
	repo := NewRepository(root)
	cfg, err := repo.Ensure()
	if err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	if !cfg.Approval.RequireIntegrationApproval {
		t.Error("RequireIntegrationApproval = false, want true by default")
	}
	if cfg.Integration.AutoPush {
		t.Error("AutoPush = true, want false by default")
	}
	if cfg.Integration.Strategy != "no_ff" {
		t.Errorf("Strategy = %q, want no_ff", cfg.Integration.Strategy)
	}
}

func TestConfigIdempotent(t *testing.T) {
	root := testProject(t)
	repo := NewRepository(root)
	first, err := repo.Ensure()
	if err != nil {
		t.Fatal(err)
	}
	first.Integration.AutoDeleteBranch = true
	if err := repo.SaveConfig(first); err != nil {
		t.Fatal(err)
	}
	second, err := repo.Ensure()
	if err != nil {
		t.Fatal(err)
	}
	if !second.Integration.AutoDeleteBranch {
		t.Error("Ensure() overwrote a human-edited config.yaml")
	}
}

func TestPrepareFromSucceededRun(t *testing.T) {
	root := testProject(t)
	d, r, tk := readyDelivery(t, root)
	if d.Status != StatusPrepared {
		t.Errorf("Status = %s, want prepared", d.Status)
	}
	if d.RunID != r.ID || d.TaskID != tk.ID {
		t.Errorf("delivery linkage wrong: %+v", d)
	}
	if len(d.Evidence.ChangedFiles) == 0 {
		t.Error("evidence has no changed files")
	}
	if d.Target.Branch == "" {
		t.Error("target branch not recorded")
	}
	if d.Source.HeadCommit == "" {
		t.Error("source head commit not recorded")
	}
}

func TestPrepareRejectsFailedRun(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	implementer := withAgent(t, root)
	taskSvc := newTaskServiceForTest(root)
	created, err := taskSvc.Create(task.CreateOptions{
		Title: "Implement the thing", Goal: g.ID, Assignees: []string{implementer.Agent.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	fake := runner.NewFake("shell")
	fake.ExitCode = 1
	registry := runner.NewRegistry(fake)
	runSvc := newRunServiceForTest(root, registry)
	prep, err := runSvc.Prepare(context.Background(), created.Task.ID, run.PrepareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runSvc.Start(context.Background(), prep.Run.ID, run.StartOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	svc := newDeliveryService(root)
	if _, err := svc.Prepare(context.Background(), prep.Run.ID, PrepareOptions{}); !errors.Is(err, ErrRunNotDeliverable) {
		t.Errorf("error = %v, want ErrRunNotDeliverable", err)
	}
}

func TestPrepareRejectsInterventionRequiredRun(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	implementer := withAgent(t, root)
	taskSvc := newTaskServiceForTest(root)
	created, err := taskSvc.Create(task.CreateOptions{
		Title: "Implement the thing", Goal: g.ID, Assignees: []string{implementer.Agent.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	fake := runner.NewFake("claude")
	fake.ExitCode = 0
	fake.Stdout = "please approve this tool call\n"
	registry := runner.NewRegistry(fake)
	runSvc := newRunServiceForTest(root, registry)
	prep, err := runSvc.Prepare(context.Background(), created.Task.ID, run.PrepareOptions{Provider: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runSvc.Start(context.Background(), prep.Run.ID, run.StartOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	svc := newDeliveryService(root)
	if _, err := svc.Prepare(context.Background(), prep.Run.ID, PrepareOptions{}); !errors.Is(err, ErrRunNotDeliverable) {
		t.Errorf("error = %v, want ErrRunNotDeliverable", err)
	}
}

func TestPrepareRejectsNoChangesRun(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	implementer := withAgent(t, root)
	taskSvc := newTaskServiceForTest(root)
	created, err := taskSvc.Create(task.CreateOptions{
		Title: "Implement the thing", Goal: g.ID, Assignees: []string{implementer.Agent.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	fake := runner.NewFake("shell")
	fake.ExitCode = 0
	registry := runner.NewRegistry(fake)
	runSvc := newRunServiceForTest(root, registry)
	prep, err := runSvc.Prepare(context.Background(), created.Task.ID, run.PrepareOptions{})
	if err != nil {
		t.Fatal(err)
	}
	startResult, err := runSvc.Start(context.Background(), prep.Run.ID, run.StartOptions{Approve: true})
	if err != nil {
		t.Fatal(err)
	}
	if startResult.Run.Result.Outcome != run.OutcomeNoChanges {
		t.Fatalf("test setup: outcome = %s, want no_changes", startResult.Run.Result.Outcome)
	}

	svc := newDeliveryService(root)
	if _, err := svc.Prepare(context.Background(), prep.Run.ID, PrepareOptions{}); !errors.Is(err, ErrRunNotDeliverable) {
		t.Errorf("error = %v, want ErrRunNotDeliverable", err)
	}
}

func TestPrepareDuplicateRejected(t *testing.T) {
	root := testProject(t)
	_, r, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Prepare(context.Background(), r.ID, PrepareOptions{}); !errors.Is(err, ErrAlreadyExists) {
		t.Errorf("error = %v, want ErrAlreadyExists", err)
	}
}

func TestPrepareNeverRequestsReviewOrMergesOrCompletes(t *testing.T) {
	root := testProject(t)
	d, _, tk := readyDelivery(t, root)
	if d.Review.RequestedAt != nil {
		t.Error("prepare requested review")
	}
	if d.Integration.Status == "integrated" {
		t.Error("prepare integrated the delivery")
	}
	taskSvc := newTaskServiceForTest(root)
	reloaded, err := taskSvc.Show(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Task.Status == "completed" {
		t.Error("prepare completed the task")
	}
}
