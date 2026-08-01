package delivery

import (
	"context"
	"errors"
	"os/exec"
	"testing"
)

// approvedDelivery drives a fresh delivery through submit+approve so tests
// can exercise integrate/verify/complete/cleanup starting from "approved".
// It also commits the goal/task/org/delivery scaffold files that testProject
// leaves untracked, since Integrate requires a clean target worktree and
// these tests check out and merge into that same branch.
func approvedDelivery(t *testing.T, root string) Delivery {
	t.Helper()
	d, _, _ := readyDelivery(t, root)
	commitScaffold(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Submit(context.Background(), d.ID, SubmitOptions{Approve: true}); err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	result, err := svc.Approve(context.Background(), d.ID, ApproveOptions{Approve: true, Reviewer: "human", Summary: "Reviewed and accepted."})
	if err != nil {
		t.Fatalf("Approve() error = %v", err)
	}
	commitScaffold(t, root)
	return result.Delivery
}

func commitScaffold(t *testing.T, root string) {
	t.Helper()
	add := exec.Command("git", "-C", root, "add", "-A")
	if out, err := add.CombinedOutput(); err != nil {
		t.Fatalf("git add -A: %v\n%s", err, out)
	}
	status, err := exec.Command("git", "-C", root, "status", "--porcelain").CombinedOutput()
	if err != nil {
		t.Fatalf("git status: %v\n%s", err, status)
	}
	if len(status) == 0 {
		return
	}
	commit := exec.Command("git", "-C", root, "commit", "-q", "-m", "scaffold state")
	if out, err := commit.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v\n%s", err, out)
	}
}

func TestIntegrateMergesSourceIntoTarget(t *testing.T) {
	root := testProject(t)
	d := approvedDelivery(t, root)
	svc := newDeliveryService(root)

	result, err := svc.Integrate(context.Background(), d.ID, IntegrateOptions{Approve: true})
	if err != nil {
		t.Fatalf("Integrate() error = %v", err)
	}
	if result.Delivery.Status != StatusIntegrated {
		t.Errorf("Status = %s, want integrated", result.Delivery.Status)
	}
	if result.Delivery.Integration.Status != "integrated" {
		t.Errorf("Integration.Status = %s, want integrated", result.Delivery.Integration.Status)
	}
	if result.Delivery.Target.IntegrationCommit == "" {
		t.Error("IntegrationCommit not recorded")
	}

	out, err := exec.Command("git", "-C", root, "log", "--oneline", "-1", d.Target.Branch).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Error("target branch has no commits after integration")
	}
}

func TestIntegrateWithoutApprovalRejected(t *testing.T) {
	root := testProject(t)
	d := approvedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Integrate(context.Background(), d.ID, IntegrateOptions{}); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("error = %v, want ErrApprovalRequired", err)
	}
}

func TestIntegrateRequiresApprovedStatus(t *testing.T) {
	root := testProject(t)
	d, _, _ := readyDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Integrate(context.Background(), d.ID, IntegrateOptions{Approve: true}); !errors.Is(err, ErrDeliveryNotApproved) {
		t.Errorf("error = %v, want ErrDeliveryNotApproved", err)
	}
}

func TestIntegrateIdempotentAfterAlreadyIntegrated(t *testing.T) {
	root := testProject(t)
	d := approvedDelivery(t, root)
	svc := newDeliveryService(root)
	if _, err := svc.Integrate(context.Background(), d.ID, IntegrateOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Integrate(context.Background(), d.ID, IntegrateOptions{Approve: true})
	if err != nil {
		t.Fatalf("second Integrate() error = %v, want idempotent success", err)
	}
	if len(result.Warnings) == 0 {
		t.Error("expected a warning noting the delivery was already integrated")
	}
}

// TestIntegrateDetectsManuallyMergedBranch reproduces the real SecureLens
// case: the source branch was merged into target by a human using plain git,
// before any delivery record referenced it. Integrate must detect this via
// ancestry and record it without creating a second merge commit.
func TestIntegrateDetectsManuallyMergedBranch(t *testing.T) {
	root := testProject(t)
	d := approvedDelivery(t, root)

	must := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	must("checkout", d.Target.Branch)
	must("merge", "--no-ff", "-m", "manual merge", d.Source.Branch)
	must("checkout", d.Target.Branch) // stay put; Integrate will checkout itself anyway

	svc := newDeliveryService(root)
	result, err := svc.Integrate(context.Background(), d.ID, IntegrateOptions{Approve: true})
	if err != nil {
		t.Fatalf("Integrate() error = %v", err)
	}
	if !result.Delivery.Integration.AlreadyIntegrated {
		t.Error("AlreadyIntegrated = false, want true for a manually-merged branch")
	}
	if result.Delivery.Status != StatusIntegrated {
		t.Errorf("Status = %s, want integrated", result.Delivery.Status)
	}
}

func TestIntegrateAbortsCleanlyOnConflict(t *testing.T) {
	root := testProject(t)
	d := approvedDelivery(t, root)

	must := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	// Create a conflicting commit directly on the target branch that touches
	// the same file the source branch changed (CHANGED.md).
	must("checkout", d.Target.Branch)
	must("show", d.Source.Branch+":CHANGED.md") // sanity: file exists on source
	writeFile := func(content string) {
		cmd := exec.Command("sh", "-c", "echo '"+content+"' > CHANGED.md")
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("write CHANGED.md: %v\n%s", err, out)
		}
	}
	writeFile("a conflicting change on target")
	must("add", "CHANGED.md")
	must("commit", "-m", "conflicting target change")

	svc := newDeliveryService(root)
	before, err := svc.gitInspector().HeadCommit(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	_, err = svc.Integrate(context.Background(), d.ID, IntegrateOptions{Approve: true})
	if !errors.Is(err, ErrMergeConflict) {
		t.Fatalf("error = %v, want ErrMergeConflict", err)
	}

	clean, err := svc.gitInspector().Clean(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !clean {
		t.Error("target worktree left dirty after aborted merge")
	}
	after, err := svc.gitInspector().HeadCommit(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Errorf("target branch head moved from %s to %s after aborted merge", before, after)
	}

	reloaded, err := svc.Repository().Load(d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Status == StatusIntegrated {
		t.Error("delivery status advanced to integrated despite merge conflict")
	}
}
