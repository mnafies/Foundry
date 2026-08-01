package delivery

import (
	"context"
	"errors"
	"testing"
)

func TestSubmitToHumanReviewer(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)

	result, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true, Summary: "please review"})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if result.Delivery.Status != StatusInReview {
		t.Errorf("Status = %s, want in_review", result.Delivery.Status)
	}
	if !result.Delivery.Review.HumanReview {
		t.Error("HumanReview = false, want true when no reviewer specified")
	}
	if result.Delivery.Review.RequestedAt == nil {
		t.Error("RequestedAt not set")
	}
}

func TestSubmitWithoutApprovalRejected(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Submit(context.Background(), d.ID, SubmitOptions{}); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("error = %v, want ErrApprovalRequired", err)
	}
}

func TestSubmitToAssignedReviewerAgent(t *testing.T) {
	root := testProject(t)
	d, _, tk := readyDelivery(t, root)
	reviewer := withReviewer(t, root)
	svc := newDeliveryService(root)

	result, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true, Reviewer: reviewer.Agent.ID})
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if result.Delivery.Review.HumanReview {
		t.Error("HumanReview = true, want false when an agent reviewer is assigned")
	}

	taskSvc := newTaskServiceForTest(root)
	reloaded, err := taskSvc.Show(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Task.Status != "in_review" {
		t.Errorf("task Status = %s, want in_review", reloaded.Task.Status)
	}
}

func TestSubmitIdempotent(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true})
	if err != nil {
		t.Fatalf("second Submit() error = %v, want idempotent success", err)
	}
	if result.Delivery.Status != StatusInReview {
		t.Errorf("Status = %s, want in_review after idempotent resubmit", result.Delivery.Status)
	}
	if len(result.Warnings) == 0 {
		t.Error("expected a warning noting the delivery was already submitted")
	}
}

func TestApproveHumanReview(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	result, err := svc.Approve(context.Background(), d.ID, ApproveOptions{Approve: true, Reviewer: "human", Summary: "Reviewed and accepted."})
	if err != nil {
		t.Fatalf("Approve() error = %v", err)
	}
	if result.Delivery.Status != StatusApproved {
		t.Errorf("Status = %s, want approved", result.Delivery.Status)
	}
	if result.Delivery.Review.Status != "approved" {
		t.Errorf("Review.Status = %s, want approved", result.Delivery.Review.Status)
	}
	if result.Delivery.Review.ApprovedAt == nil {
		t.Error("ApprovedAt not set")
	}
}

func TestApproveWithoutSubmitRejected(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Approve(context.Background(), d.ID, ApproveOptions{Approve: true, Summary: "ok"}); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("error = %v, want ErrInvalidTransition", err)
	}
}

func TestApproveRequiresSummaryByDefault(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Approve(context.Background(), d.ID, ApproveOptions{Approve: true, Reviewer: "human"}); !errors.Is(err, ErrSummaryRequired) {
		t.Errorf("error = %v, want ErrSummaryRequired", err)
	}
}

func TestRejectReturnsToChangesRequested(t *testing.T) {
	root := testProject(t)
	d, _, tk := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	result, err := svc.Reject(context.Background(), d.ID, RejectOptions{Approve: true, Summary: "please rename the file"})
	if err != nil {
		t.Fatalf("Reject() error = %v", err)
	}
	if result.Delivery.Status != StatusChangesRequested {
		t.Errorf("Status = %s, want changes_requested", result.Delivery.Status)
	}

	taskSvc := newTaskServiceForTest(root)
	reloaded, err := taskSvc.Show(tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	_ = reloaded
}

func TestRejectRequiresReason(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reject(context.Background(), d.ID, RejectOptions{Approve: true}); !errors.Is(err, ErrSummaryRequired) {
		t.Errorf("error = %v, want ErrSummaryRequired", err)
	}
}

func TestResubmitAfterChangesRequested(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reject(context.Background(), d.ID, RejectOptions{Approve: true, Summary: "needs work"}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true})
	if err != nil {
		t.Fatalf("resubmit Submit() error = %v", err)
	}
	if result.Delivery.Status != StatusInReview {
		t.Errorf("Status = %s, want in_review after resubmit", result.Delivery.Status)
	}
}
