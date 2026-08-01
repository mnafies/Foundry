package delivery

import (
	"context"
	"testing"
)

func TestValidateCompletedPipelineIsValid(t *testing.T) {
	root := testProject(t)
	d := verifiedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Complete(context.Background(), d.ID, CompleteOptions{Approve: true, Accept: true, Summary: "shipped"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cleanup(context.Background(), d.ID, CleanupOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	reports, err := svc.Validate(d.ID)
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if len(reports) != 1 {
		t.Fatalf("len(reports) = %d, want 1", len(reports))
	}
	if !reports[0].Valid {
		t.Errorf("Valid = false, want true; checks = %+v", reports[0].Checks)
	}
}

// TestValidateAbortedBeforeIntegrationThenCleanedIsValid is the regression
// test for a real bug found during manual QA: Cleanup is explicitly legal
// for an aborted delivery that never integrated (Abort is allowed from any
// pre-completion status), but the integration-coherence check used to
// assume every StatusCleaned delivery must carry an integration commit —
// flagging every aborted-then-cleaned delivery invalid.
func TestValidateAbortedBeforeIntegrationThenCleanedIsValid(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Abort(context.Background(), d.ID, AbortOptions{Approve: true, Reason: "descoped"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cleanup(context.Background(), d.ID, CleanupOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	reports, err := svc.Validate(d.ID)
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if len(reports) != 1 {
		t.Fatalf("len(reports) = %d, want 1", len(reports))
	}
	if !reports[0].Valid {
		t.Errorf("Valid = false, want true (aborted before integration is a legitimate cleanup path); checks = %+v", reports[0].Checks)
	}
}

// TestValidateAbortedAfterIntegrationThenCleanedIsValid covers the other
// legal abort path: aborting (and later cleaning) a delivery that had
// already integrated. The integration commit should still be present and
// the report should stay valid.
func TestValidateAbortedAfterIntegrationThenCleanedIsValid(t *testing.T) {
	root := testProject(t)
	d := integratedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Abort(context.Background(), d.ID, AbortOptions{Approve: true, Reason: "descoped after integration"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cleanup(context.Background(), d.ID, CleanupOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	reports, err := svc.Validate(d.ID)
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if !reports[0].Valid {
		t.Errorf("Valid = false, want true; checks = %+v", reports[0].Checks)
	}
}
