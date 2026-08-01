package delivery

import (
	"context"
	"errors"
	"testing"

	"github.com/mnafies/foundry/internal/task"
)

// verifiedDelivery drives a fresh delivery through verify so tests can
// exercise complete/cleanup starting from "verified".
func verifiedDelivery(t *testing.T, root string) Delivery {
	t.Helper()
	d := integratedDelivery(t, root)
	svc := newDeliveryService(root)
	result, err := svc.Verify(context.Background(), d.ID, VerifyOptions{RecordTest: "go test ./..."})
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	return result.Delivery
}

func TestCompleteFinishesTaskAndDelivery(t *testing.T) {
	root := testProject(t)
	d := verifiedDelivery(t, root)
	svc := newDeliveryService(root)

	result, err := svc.Complete(context.Background(), d.ID, CompleteOptions{Approve: true, Accept: true, Summary: "shipped"})
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if result.Delivery.Status != StatusCompleted {
		t.Errorf("Status = %s, want completed", result.Delivery.Status)
	}
	if result.Delivery.Completion.Status != "completed" {
		t.Errorf("Completion.Status = %s, want completed", result.Delivery.Completion.Status)
	}
	if result.Delivery.Completion.CompletedAt == nil {
		t.Error("CompletedAt not set")
	}

	taskSvc := newTaskServiceForTest(root)
	reloaded, err := taskSvc.Show(d.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Task.Status != task.StatusCompleted {
		t.Errorf("task Status = %s, want completed", reloaded.Task.Status)
	}
}

func TestCompleteRequiresVerifiedStatus(t *testing.T) {
	root := testProject(t)
	d := integratedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Complete(context.Background(), d.ID, CompleteOptions{Approve: true, Accept: true, Summary: "shipped"}); !errors.Is(err, ErrIntegrationNotVerified) {
		t.Errorf("error = %v, want ErrIntegrationNotVerified", err)
	}
}

func TestCompleteRequiresAccept(t *testing.T) {
	root := testProject(t)
	d := verifiedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Complete(context.Background(), d.ID, CompleteOptions{Approve: true, Summary: "shipped"}); !errors.Is(err, ErrAcceptanceConfirmationRequired) {
		t.Errorf("error = %v, want ErrAcceptanceConfirmationRequired", err)
	}
}

func TestCompleteRequiresSummaryByDefault(t *testing.T) {
	root := testProject(t)
	d := verifiedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Complete(context.Background(), d.ID, CompleteOptions{Approve: true, Accept: true}); !errors.Is(err, ErrSummaryRequired) {
		t.Errorf("error = %v, want ErrSummaryRequired", err)
	}
}

func TestCompleteIdempotent(t *testing.T) {
	root := testProject(t)
	d := verifiedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Complete(context.Background(), d.ID, CompleteOptions{Approve: true, Accept: true, Summary: "shipped"}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Complete(context.Background(), d.ID, CompleteOptions{Approve: true, Accept: true, Summary: "shipped"})
	if err != nil {
		t.Fatalf("second Complete() error = %v, want idempotent success", err)
	}
	if len(result.Warnings) == 0 {
		t.Error("expected a warning noting the delivery was already completed")
	}
}
