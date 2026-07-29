package task

import "testing"

// TestShowReportsNotReadyOnceInProgress guards against Show's readiness
// summary reflecting only dependency state: a task already in_progress (or
// otherwise past ready/assigned) must never be reported as "ready to
// start" again, regardless of how satisfied its dependencies are.
func TestShowReportsNotReadyOnceInProgress(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tk := create(t, service, CreateOptions{Title: "Do the thing", Assignees: []string{fixture.Backend.ID}}).Task

	if _, err := service.Start(tk.ID, StartOptions{}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	shown, err := service.Show(tk.ID)
	if err != nil {
		t.Fatalf("Show() error = %v", err)
	}
	if shown.Ready {
		t.Errorf("Ready = true for an in_progress task, want false")
	}
	if len(shown.Reasons) == 0 {
		t.Error("expected a reason explaining why the task is not ready")
	}
}

func TestShowReportsReadyForAssignedTask(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tk := create(t, service, CreateOptions{Title: "Do the thing", Assignees: []string{fixture.Backend.ID}}).Task

	shown, err := service.Show(tk.ID)
	if err != nil {
		t.Fatalf("Show() error = %v", err)
	}
	if tk.Status != StatusAssigned {
		t.Fatalf("test setup: task status = %s, want assigned", tk.Status)
	}
	if !shown.Ready {
		t.Errorf("Ready = false for an assigned task with no blocking dependencies, want true")
	}
}
