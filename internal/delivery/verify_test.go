package delivery

import (
	"context"
	"errors"
	"testing"
)

// integratedDelivery drives a fresh delivery through integrate so tests can
// exercise verify/complete/cleanup starting from "integrated".
func integratedDelivery(t *testing.T, root string) Delivery {
	t.Helper()
	d := approvedDelivery(t, root)
	svc := newDeliveryService(root)
	result, err := svc.Integrate(context.Background(), d.ID, IntegrateOptions{Approve: true})
	if err != nil {
		t.Fatalf("Integrate() error = %v", err)
	}
	return result.Delivery
}

func TestVerifyRecordsDiffCheckAndTests(t *testing.T) {
	root := testProject(t)
	d := integratedDelivery(t, root)
	svc := newDeliveryService(root)

	result, err := svc.Verify(context.Background(), d.ID, VerifyOptions{RecordTest: "go test ./..."})
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if result.Delivery.Status != StatusVerified {
		t.Errorf("Status = %s, want verified", result.Delivery.Status)
	}
	if result.Delivery.Verification.Status != "verified" {
		t.Errorf("Verification.Status = %s, want verified", result.Delivery.Verification.Status)
	}
	if result.Delivery.Verification.VerifiedAt == nil {
		t.Error("VerifiedAt not set")
	}
	if result.Delivery.Verification.DiffCheck == "" {
		t.Error("DiffCheck not recorded")
	}
}

func TestVerifyRequiresIntegratedStatus(t *testing.T) {
	root := testProject(t)
	d := approvedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Verify(context.Background(), d.ID, VerifyOptions{RecordTest: "go test ./..."}); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("error = %v, want ErrInvalidTransition", err)
	}
}

func TestVerifyRequiresRecordedTestsByDefault(t *testing.T) {
	root := testProject(t)
	d := integratedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Verify(context.Background(), d.ID, VerifyOptions{}); !errors.Is(err, ErrRecordedTestsRequired) {
		t.Errorf("error = %v, want ErrRecordedTestsRequired", err)
	}
}

func TestVerifyIdempotent(t *testing.T) {
	root := testProject(t)
	d := integratedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Verify(context.Background(), d.ID, VerifyOptions{RecordTest: "go test ./..."}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Verify(context.Background(), d.ID, VerifyOptions{})
	if err != nil {
		t.Fatalf("second Verify() error = %v, want idempotent success", err)
	}
	if len(result.Warnings) == 0 {
		t.Error("expected a warning noting the delivery was already verified")
	}
}
