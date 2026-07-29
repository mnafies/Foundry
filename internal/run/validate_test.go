package run

import (
	"context"
	"testing"
)

func TestValidateReportsHealthyRun(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	reports, err := svc.Validate(context.Background(), prepared.ID, ValidateOptions{})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if len(reports) != 1 || !reports[0].Valid {
		t.Fatalf("reports = %+v, want one valid report", reports)
	}
}

func TestValidateWithEmptyRefValidatesWholeStore(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	reports, err := svc.Validate(context.Background(), "", ValidateOptions{})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	if len(reports) != 1 {
		t.Fatalf("reports = %+v, want exactly one run", reports)
	}
}

func TestValidateDetectsConcurrentActiveRunsForSameTask(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	tk, _ := withReadyTask(t, root)
	svc := newRunService(root, fakeRegistry(fake))

	first, err := svc.Prepare(context.Background(), tk.ID, PrepareOptions{})
	if err != nil {
		t.Fatalf("first Prepare() error = %v", err)
	}

	// Bypass the service's own duplicate-active-run guard to construct an
	// otherwise-impossible state and confirm Validate still catches it.
	second := first.Run
	second.ID = second.ID + "_dup"
	if err := svc.Repository().Save(second); err != nil {
		t.Fatal(err)
	}

	reports, err := svc.Validate(context.Background(), "", ValidateOptions{})
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	anyInvalid := false
	for _, r := range reports {
		if !r.Valid {
			anyInvalid = true
		}
	}
	if !anyInvalid {
		t.Error("expected at least one report to fail concurrency validation")
	}
}
