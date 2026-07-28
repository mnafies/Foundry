package task

import (
	"errors"
	"testing"
)

func TestReadyTaskStarts(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}}).Task

	result, err := service.Start(tsk.ID, StartOptions{})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Task.Status != StatusInProgress || result.Task.StartedAt == nil {
		t.Errorf("task = %+v", result.Task)
	}
}

func TestAssignedTaskStarts(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}}).Task
	if tsk.Status != StatusAssigned {
		t.Fatalf("precondition: status = %q", tsk.Status)
	}

	result, err := service.Start(tsk.ID, StartOptions{})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if result.Task.Status != StatusInProgress {
		t.Errorf("status = %q", result.Task.Status)
	}
}

func TestDraftTaskCannotStart(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Status: "draft"}).Task

	if _, err := service.Start(tsk.ID, StartOptions{}); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("error = %v, want ErrInvalidTransition", err)
	}
}

func TestIncompleteDependencyPreventsStart(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "First"}).Task
	second := create(t, service, CreateOptions{
		Title: "Second", DependsOn: []string{first.ID}, Assignees: []string{fixture.Backend.ID},
	}).Task

	if _, err := service.Start(second.ID, StartOptions{}); !errors.Is(err, ErrDependenciesIncomplete) {
		t.Errorf("error = %v, want ErrDependenciesIncomplete", err)
	}
}

func TestMissingAssigneePreventsStart(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task"}).Task

	if _, err := service.Start(tsk.ID, StartOptions{}); !errors.Is(err, ErrAssigneeRequired) {
		t.Errorf("error = %v, want ErrAssigneeRequired", err)
	}
}

func TestBlockTask(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}}).Task
	started, err := service.Start(tsk.ID, StartOptions{})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	blocked, err := service.Block(started.Task.ID, BlockOptions{Reason: "waiting on infra"})
	if err != nil {
		t.Fatalf("Block() error = %v", err)
	}
	if blocked.Status != StatusBlocked || blocked.Blocker.Reason != "waiting on infra" {
		t.Errorf("task = %+v", blocked)
	}
}

func TestBlockRequiresReason(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})

	if _, err := service.Block(started.Task.ID, BlockOptions{}); !errors.Is(err, ErrInvalidTask) {
		t.Errorf("error = %v, want ErrInvalidTask", err)
	}
}

func TestUnblockTask(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})
	service.Block(started.Task.ID, BlockOptions{Reason: "waiting"})

	unblocked, err := service.Unblock(started.Task.ID, UnblockOptions{})
	if err != nil {
		t.Fatalf("Unblock() error = %v", err)
	}
	if unblocked.Status != StatusInProgress || unblocked.Blocker.Reason != "" {
		t.Errorf("task = %+v", unblocked)
	}
}

func TestCompleteNonReviewTask(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{
		Title: "Task", Assignees: []string{fixture.Backend.ID}, NoReview: true,
		AcceptanceCriteria: []string{"works"},
	}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})

	result, err := service.Complete(started.Task.ID, CompleteOptions{Summary: "shipped", Accept: true})
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if result.Task.Status != StatusCompleted || result.Task.Result.Summary != "shipped" {
		t.Errorf("task = %+v", result.Task)
	}
}

func TestReviewRequiredCompletionRejectedWithoutApproval(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{
		Title: "Task", Assignees: []string{fixture.Backend.ID}, Reviewer: fixture.Reviewer.ID,
	}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})

	if _, err := service.Complete(started.Task.ID, CompleteOptions{Summary: "done", Accept: true}); !errors.Is(err, ErrReviewerRequired) {
		t.Errorf("error = %v, want ErrReviewerRequired", err)
	}
}

func TestCompletionSummaryRequired(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}, NoReview: true}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})

	if _, err := service.Complete(started.Task.ID, CompleteOptions{Accept: true}); !errors.Is(err, ErrInvalidTask) {
		t.Errorf("error = %v, want ErrInvalidTask", err)
	}
}

func TestAcceptanceConfirmationRequired(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{
		Title: "Task", Assignees: []string{fixture.Backend.ID}, NoReview: true,
		AcceptanceCriteria: []string{"works"},
	}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})

	if _, err := service.Complete(started.Task.ID, CompleteOptions{Summary: "done"}); !errors.Is(err, ErrAcceptanceIncomplete) {
		t.Errorf("error = %v, want ErrAcceptanceIncomplete", err)
	}
}

func TestCancelTask(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task"}).Task

	result, err := service.Cancel(tsk.ID, CancelOptions{Reason: "no longer needed"})
	if err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if result.Task.Status != StatusCancelled || result.Task.CancelledAt == nil {
		t.Errorf("task = %+v", result.Task)
	}
}

func TestCancelWithDependentTaskRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "First"}).Task
	create(t, service, CreateOptions{Title: "Second", DependsOn: []string{first.ID}})

	if _, err := service.Cancel(first.ID, CancelOptions{}); !errors.Is(err, ErrActiveDependents) {
		t.Errorf("error = %v, want ErrActiveDependents", err)
	}
}

func TestForcedCancellationBlocksDependentTask(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "First"}).Task
	second := create(t, service, CreateOptions{Title: "Second", DependsOn: []string{first.ID}}).Task

	result, err := service.Cancel(first.ID, CancelOptions{Force: true})
	if err != nil {
		t.Fatalf("forced Cancel() error = %v", err)
	}
	if len(result.BlockedDependents) != 1 || result.BlockedDependents[0].ID != second.ID {
		t.Errorf("blocked dependents = %+v", result.BlockedDependents)
	}

	reloaded, err := service.Repository().Load(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Status != StatusBlocked {
		t.Errorf("status = %q, want blocked", reloaded.Status)
	}
}

func TestArchiveCompletedTask(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}, NoReview: true}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})
	completed, err := service.Complete(started.Task.ID, CompleteOptions{Summary: "done"})
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}

	status := "archived"
	updated, err := service.Update(completed.Task.ID, UpdateOptions{Status: &status})
	if err != nil {
		t.Fatalf("archive error = %v", err)
	}
	if updated.Task.Status != StatusArchived {
		t.Errorf("status = %q, want archived", updated.Task.Status)
	}
}

// --- Review ---

func TestReviewRequestApproveComplete(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{
		Title: "Task", Assignees: []string{fixture.Backend.ID}, Reviewer: fixture.Reviewer.ID,
	}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})

	inReview, err := service.RequestReview(started.Task.ID)
	if err != nil {
		t.Fatalf("RequestReview() error = %v", err)
	}
	if inReview.Status != StatusInReview || inReview.Review.Status != ReviewPending {
		t.Errorf("task = %+v", inReview)
	}

	approved, err := service.ApproveReview(inReview.ID, ApproveReviewOptions{Summary: "looks good"})
	if err != nil {
		t.Fatalf("ApproveReview() error = %v", err)
	}
	if approved.Review.Status != ReviewApproved || approved.Status != StatusInReview {
		t.Errorf("task = %+v, want still in_review until explicit complete", approved)
	}

	completed, err := service.Complete(approved.ID, CompleteOptions{Summary: "shipped"})
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if completed.Task.Status != StatusCompleted {
		t.Errorf("status = %q, want completed", completed.Task.Status)
	}
}

func TestReviewRequiresReviewer(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}, NoReview: true}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})

	if _, err := service.RequestReview(started.Task.ID); !errors.Is(err, ErrReviewerRequired) {
		t.Errorf("error = %v, want ErrReviewerRequired", err)
	}
}

func TestReviewSoleImplementerCannotAlsoReview(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{
		Title: "Task", Assignees: []string{fixture.Backend.ID}, Reviewer: fixture.Backend.ID,
	}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})
	inReview, err := service.RequestReview(started.Task.ID)
	if err != nil {
		t.Fatalf("RequestReview() error = %v", err)
	}

	if _, err := service.ApproveReview(inReview.ID, ApproveReviewOptions{}); !errors.Is(err, ErrReviewerNotEligible) {
		t.Errorf("error = %v, want ErrReviewerNotEligible", err)
	}
}

func TestReviewApproveRecordsMetadata(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{
		Title: "Task", Assignees: []string{fixture.Backend.ID}, Reviewer: fixture.Reviewer.ID,
	}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})
	inReview, _ := service.RequestReview(started.Task.ID)

	approved, err := service.ApproveReview(inReview.ID, ApproveReviewOptions{Reviewer: fixture.Reviewer.ID, Summary: "clean"})
	if err != nil {
		t.Fatalf("ApproveReview() error = %v", err)
	}
	if approved.Review.Summary != "clean" || approved.Review.ReviewedAt == nil {
		t.Errorf("review = %+v", approved.Review)
	}
}

func TestReviewRejectReturnsToInProgress(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{
		Title: "Task", Assignees: []string{fixture.Backend.ID}, Reviewer: fixture.Reviewer.ID,
	}).Task
	started, _ := service.Start(tsk.ID, StartOptions{})
	inReview, _ := service.RequestReview(started.Task.ID)

	rejected, err := service.RejectReview(inReview.ID, RejectReviewOptions{Reason: "needs more tests"})
	if err != nil {
		t.Fatalf("RejectReview() error = %v", err)
	}
	if rejected.Status != StatusInProgress || rejected.Review.Status != ReviewRejected {
		t.Errorf("task = %+v", rejected)
	}
}
