package delivery

import (
	"context"
	"errors"
	"testing"
)

func TestAbortMarksDeliveryAbandoned(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)

	result, err := svc.Abort(context.Background(), d.ID, AbortOptions{Approve: true, Reason: "no longer needed"})
	if err != nil {
		t.Fatalf("Abort() error = %v", err)
	}
	if result.Delivery.Status != StatusAborted {
		t.Errorf("Status = %s, want aborted", result.Delivery.Status)
	}
}

func TestAbortRequiresApproval(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Abort(context.Background(), d.ID, AbortOptions{Reason: "no longer needed"}); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("error = %v, want ErrApprovalRequired", err)
	}
}

func TestAbortRequiresReason(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Abort(context.Background(), d.ID, AbortOptions{Approve: true}); !errors.Is(err, ErrReasonRequired) {
		t.Errorf("error = %v, want ErrReasonRequired", err)
	}
}

func TestAbortRejectsCompletedDelivery(t *testing.T) {
	root := testProject(t)
	d := verifiedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Complete(context.Background(), d.ID, CompleteOptions{Approve: true, Accept: true, Summary: "shipped"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Abort(context.Background(), d.ID, AbortOptions{Approve: true, Reason: "too late"}); !errors.Is(err, ErrCannotAbort) {
		t.Errorf("error = %v, want ErrCannotAbort", err)
	}
}

func TestAbortIdempotent(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Abort(context.Background(), d.ID, AbortOptions{Approve: true, Reason: "no longer needed"}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Abort(context.Background(), d.ID, AbortOptions{Approve: true, Reason: "no longer needed"})
	if err != nil {
		t.Fatalf("second Abort() error = %v, want idempotent success", err)
	}
	if len(result.Warnings) == 0 {
		t.Error("expected a warning noting the delivery was already aborted")
	}
}
