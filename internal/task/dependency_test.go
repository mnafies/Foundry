package task

import (
	"errors"
	"testing"
	"time"
)

func TestDependencyAdd(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "First"}).Task
	second := create(t, service, CreateOptions{Title: "Second"}).Task

	updated, err := service.AddDependency(second.ID, first.ID)
	if err != nil {
		t.Fatalf("AddDependency() error = %v", err)
	}
	if !updated.HasDependency(first.ID) {
		t.Errorf("dependencies = %v", updated.Dependencies.Requires)
	}
}

func TestDependencyRemove(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "First"}).Task
	second := create(t, service, CreateOptions{Title: "Second", DependsOn: []string{first.ID}}).Task

	updated, err := service.RemoveDependency(second.ID, first.ID)
	if err != nil {
		t.Fatalf("RemoveDependency() error = %v", err)
	}
	if updated.HasDependency(first.ID) {
		t.Errorf("dependency was not removed: %v", updated.Dependencies.Requires)
	}
}

func TestDependencyDuplicateIsIdempotent(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "First"}).Task
	second := create(t, service, CreateOptions{Title: "Second", DependsOn: []string{first.ID}}).Task

	updated, err := service.AddDependency(second.ID, first.ID)
	if err != nil {
		t.Fatalf("AddDependency() error = %v", err)
	}
	if len(updated.Dependencies.Requires) != 1 {
		t.Errorf("dependencies = %v, want exactly one", updated.Dependencies.Requires)
	}
}

func TestDependencyMissingRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "First"}).Task

	if _, err := service.AddDependency(first.ID, "tsk_missing"); !errors.Is(err, ErrDependencyNotFound) {
		t.Errorf("error = %v, want ErrDependencyNotFound", err)
	}
}

func TestDependencySelfRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "First"}).Task

	if _, err := service.AddDependency(first.ID, first.ID); !errors.Is(err, ErrSelfDependency) {
		t.Errorf("error = %v, want ErrSelfDependency", err)
	}
}

func TestDependencyDirectCycleRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	a := create(t, service, CreateOptions{Title: "A"}).Task
	b := create(t, service, CreateOptions{Title: "B", DependsOn: []string{a.ID}}).Task

	if _, err := service.AddDependency(a.ID, b.ID); !errors.Is(err, ErrDependencyCycle) {
		t.Errorf("error = %v, want ErrDependencyCycle", err)
	}
}

func TestDependencyIndirectCycleRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	a := create(t, service, CreateOptions{Title: "A"}).Task
	b := create(t, service, CreateOptions{Title: "B", DependsOn: []string{a.ID}}).Task
	c := create(t, service, CreateOptions{Title: "C", DependsOn: []string{b.ID}}).Task

	if _, err := service.AddDependency(a.ID, c.ID); !errors.Is(err, ErrDependencyCycle) {
		t.Errorf("error = %v, want ErrDependencyCycle", err)
	}
}

func TestDependencyGraphIsDeterministic(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	a := create(t, service, CreateOptions{Title: "A"}).Task
	create(t, service, CreateOptions{Title: "B", DependsOn: []string{a.ID}})
	create(t, service, CreateOptions{Title: "C", DependsOn: []string{a.ID}})

	first, err := service.BuildGraph()
	if err != nil {
		t.Fatalf("BuildGraph() error = %v", err)
	}
	second, err := service.BuildGraph()
	if err != nil {
		t.Fatalf("BuildGraph() error = %v", err)
	}
	if len(first.Roots) != 1 || len(first.Roots) != len(second.Roots) {
		t.Fatalf("roots = %+v / %+v", first.Roots, second.Roots)
	}
	if first.Roots[0].ID != second.Roots[0].ID || len(first.Roots[0].Children) != 2 {
		t.Errorf("graph is not deterministic or missing children: %+v", first.Roots[0])
	}
}

func TestDependencyGraphNeverHangsOnCycle(t *testing.T) {
	// A cycle can only be introduced by hand-editing files, since AddDependency
	// refuses to create one. Simulate that directly through the repository.
	root := testProject(t)
	service := newTestService(root)
	a := create(t, service, CreateOptions{Title: "A"}).Task
	b := create(t, service, CreateOptions{Title: "B"}).Task

	a.Dependencies.Requires = []string{b.ID}
	if err := service.Repository().Save(a); err != nil {
		t.Fatal(err)
	}
	b.Dependencies.Requires = []string{a.ID}
	if err := service.Repository().Save(b); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		graph, _ := service.BuildGraph()
		if graph.Cycle == "" {
			t.Error("expected a cycle to be reported")
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("BuildGraph() hung on a cyclic graph")
	}
}

func TestDependencyCompletedSatisfiesReadiness(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "First", Assignees: []string{fixture.Backend.ID}}).Task
	second := create(t, service, CreateOptions{Title: "Second", DependsOn: []string{first.ID}}).Task

	if _, err := service.Start(first.ID, StartOptions{}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, err := service.Complete(first.ID, CompleteOptions{Summary: "done", Force: true}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}

	shown, err := service.Show(second.ID)
	if err != nil {
		t.Fatalf("Show() error = %v", err)
	}
	if !shown.Ready {
		t.Errorf("ready = false, reasons = %v, want ready now the dependency is complete", shown.Reasons)
	}
}

func TestDependencyCancelledBehaviorIsExplicit(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "First"}).Task
	second := create(t, service, CreateOptions{Title: "Second", DependsOn: []string{first.ID}}).Task

	if _, err := service.Cancel(first.ID, CancelOptions{Force: true}); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}

	shown, err := service.Show(second.ID)
	if err != nil {
		t.Fatalf("Show() error = %v", err)
	}
	if shown.Ready {
		t.Error("a cancelled dependency must not satisfy readiness")
	}
	if len(shown.Reasons) == 0 {
		t.Error("expected an explicit reason naming the cancelled dependency")
	}
}

func TestDependencyValidateDetectsCycles(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	a := create(t, service, CreateOptions{Title: "A"}).Task
	b := create(t, service, CreateOptions{Title: "B"}).Task
	a.Dependencies.Requires = []string{b.ID}
	service.Repository().Save(a)
	b.Dependencies.Requires = []string{a.ID}
	service.Repository().Save(b)

	if err := service.ValidateDependencies(); !errors.Is(err, ErrDependencyCycle) {
		t.Errorf("error = %v, want ErrDependencyCycle", err)
	}
}
