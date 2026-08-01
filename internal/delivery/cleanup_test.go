package delivery

import (
	"context"
	"errors"
	"testing"
)

func TestCleanupRemovesWorktreeAfterCompletion(t *testing.T) {
	root := testProject(t)
	d := verifiedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Complete(context.Background(), d.ID, CompleteOptions{Approve: true, Accept: true, Summary: "shipped"}); err != nil {
		t.Fatal(err)
	}

	result, err := svc.Cleanup(context.Background(), d.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	if result.Delivery.Status != StatusCleaned {
		t.Errorf("Status = %s, want cleaned", result.Delivery.Status)
	}
	if result.Delivery.Cleanup.Status != "cleaned" {
		t.Errorf("Cleanup.Status = %s, want cleaned", result.Delivery.Cleanup.Status)
	}
	if !result.Delivery.Cleanup.WorktreeRemoved {
		t.Error("WorktreeRemoved = false, want true")
	}
}

func TestCleanupAllowedAfterAbort(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Abort(context.Background(), d.ID, AbortOptions{Approve: true, Reason: "no longer needed"}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Cleanup(context.Background(), d.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	if result.Delivery.Status != StatusCleaned {
		t.Errorf("Status = %s, want cleaned", result.Delivery.Status)
	}
}

func TestCleanupRequiresCompletedOrAborted(t *testing.T) {
	root := testProject(t)
	d := integratedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Cleanup(context.Background(), d.ID, CleanupOptions{Approve: true}); !errors.Is(err, ErrCleanupUnsafe) {
		t.Errorf("error = %v, want ErrCleanupUnsafe", err)
	}
}

func TestCleanupDeleteBranchRequiresIntegratedUnlessForced(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Abort(context.Background(), d.ID, AbortOptions{Approve: true, Reason: "no longer needed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cleanup(context.Background(), d.ID, CleanupOptions{Approve: true, DeleteBranch: true}); !errors.Is(err, ErrSourceBranchNotIntegrated) {
		t.Errorf("error = %v, want ErrSourceBranchNotIntegrated", err)
	}
}

func TestCleanupIdempotent(t *testing.T) {
	root := testProject(t)
	d := verifiedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Complete(context.Background(), d.ID, CompleteOptions{Approve: true, Accept: true, Summary: "shipped"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cleanup(context.Background(), d.ID, CleanupOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Cleanup(context.Background(), d.ID, CleanupOptions{Approve: true})
	if err != nil {
		t.Fatalf("second Cleanup() error = %v, want idempotent success", err)
	}
	if len(result.Warnings) == 0 {
		t.Error("expected a warning noting the delivery was already cleaned")
	}
}
