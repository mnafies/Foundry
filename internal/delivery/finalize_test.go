package delivery

import (
	"context"
	"testing"
)

// TestFinalizeRunsWholePipelineBackToBack is the regression test for the
// target-worktree-dirty bug: Integrate, Verify, Complete and Cleanup each
// write their own tracked bookkeeping into .foundry as they run, with no
// commit between steps here. Finalize must still get all the way to
// cleaned, because a delivery step's own bookkeeping write is never treated
// as the "dirty working tree" its own clean check guards against.
func TestFinalizeRunsWholePipelineBackToBack(t *testing.T) {
	root := testProject(t)
	d := approvedDelivery(t, root)
	svc := newDeliveryService(root)

	result, err := svc.Finalize(context.Background(), d.ID, FinalizeOptions{
		ApproveIntegration: true,
		RecordTest:         "go test ./...",
		ApproveCompletion:  true,
		Accept:             true,
		Summary:            "shipped",
		ApproveCleanup:     true,
	})
	if err != nil {
		t.Fatalf("Finalize() error = %v", err)
	}
	if result.Delivery.Status != StatusCleaned {
		t.Errorf("Status = %s, want cleaned", result.Delivery.Status)
	}

	wantSteps := map[string]bool{"integrate": false, "verify": false, "complete": false, "cleanup": false}
	for _, step := range result.Steps {
		if step.Status == "failed" {
			t.Errorf("step %s failed: %s", step.Name, step.Detail)
		}
		if step.Status == "skipped" {
			t.Errorf("step %s skipped: %s", step.Name, step.Detail)
		}
		if _, ok := wantSteps[step.Name]; ok {
			wantSteps[step.Name] = true
		}
	}
	for name, ran := range wantSteps {
		if !ran {
			t.Errorf("step %s did not run", name)
		}
	}
}

// TestFinalizeStopsAtVerifyWithoutRecordedTests reproduces a partial run:
// integrate succeeds, verify fails (no recorded tests), and finalize must
// stop there rather than attempting complete/cleanup.
func TestFinalizeStopsAtVerifyWithoutRecordedTests(t *testing.T) {
	root := testProject(t)
	d := approvedDelivery(t, root)
	svc := newDeliveryService(root)

	result, err := svc.Finalize(context.Background(), d.ID, FinalizeOptions{ApproveIntegration: true})
	if err == nil {
		t.Fatal("Finalize() error = nil, want verify failure (no recorded tests)")
	}
	if result.Delivery.Status != StatusIntegrated {
		t.Errorf("Status = %s, want integrated (verify should have failed)", result.Delivery.Status)
	}
	foundFailedVerify := false
	for _, step := range result.Steps {
		if step.Name == "verify" && step.Status == "failed" {
			foundFailedVerify = true
		}
	}
	if !foundFailedVerify {
		t.Error("expected a failed verify step")
	}
}

// TestFinalizeRecordTestSatisfiesVerify is a regression test: FinalizeOptions
// must plumb RecordTest through to the verify step, or finalize can never
// get past verify under the default RequireRecordedTests config.
func TestFinalizeRecordTestSatisfiesVerify(t *testing.T) {
	root := testProject(t)
	d := approvedDelivery(t, root)
	svc := newDeliveryService(root)

	result, err := svc.Finalize(context.Background(), d.ID, FinalizeOptions{
		ApproveIntegration: true,
		RecordTest:         "go test ./...",
	})
	if err != nil {
		t.Fatalf("Finalize() error = %v", err)
	}
	if result.Delivery.Status != StatusVerified {
		t.Errorf("Status = %s, want verified", result.Delivery.Status)
	}
}

// TestFinalizeSkipsIntegrationWithoutApproval confirms finalize never
// infers approval for a gated step.
func TestFinalizeSkipsIntegrationWithoutApproval(t *testing.T) {
	root := testProject(t)
	d := approvedDelivery(t, root)
	svc := newDeliveryService(root)

	result, err := svc.Finalize(context.Background(), d.ID, FinalizeOptions{})
	if err != nil {
		t.Fatalf("Finalize() error = %v", err)
	}
	if result.Delivery.Status != StatusApproved {
		t.Errorf("Status = %s, want approved (nothing should have run)", result.Delivery.Status)
	}
	if len(result.Steps) != 1 || result.Steps[0].Name != "integrate" || result.Steps[0].Status != "skipped" {
		t.Errorf("Steps = %+v, want a single skipped integrate step", result.Steps)
	}
}
