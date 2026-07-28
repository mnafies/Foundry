package task

import (
	"context"
	"errors"
	"testing"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/organization"
)

// orgServiceForTest rebuilds the organization service used to found the
// fixture roster, so a test can further mutate an agent's lifecycle.
func orgServiceForTest(root string) *organization.Service {
	return organization.NewService(root, organization.Options{
		Clock: clock.Fixed(testTime), IDs: id.Sequence(), Exec: fakeExec{},
	})
}

func TestAssignActiveAgent(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task"}).Task

	result, err := service.Assign(tsk.ID, AssignOptions{Agents: []string{fixture.Backend.ID}})
	if err != nil {
		t.Fatalf("Assign() error = %v", err)
	}
	if !result.Task.HasAssignee(fixture.Backend.ID) {
		t.Errorf("assignees = %v", result.Task.Assignment.AgentIDs)
	}
	if result.Task.Status != StatusAssigned {
		t.Errorf("status = %q, want assigned", result.Task.Status)
	}
}

func TestAssignBySlug(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task"}).Task

	result, err := service.Assign(tsk.Slug, AssignOptions{Agents: []string{fixture.Backend.Slug}})
	if err != nil {
		t.Fatalf("Assign() error = %v", err)
	}
	if !result.Task.HasAssignee(fixture.Backend.ID) {
		t.Errorf("assignees = %v", result.Task.Assignment.AgentIDs)
	}
}

func TestAssignMultipleAssignees(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task"}).Task

	result, err := service.Assign(tsk.ID, AssignOptions{Agents: []string{fixture.Backend.ID, fixture.QA.ID}})
	if err != nil {
		t.Fatalf("Assign() error = %v", err)
	}
	if len(result.Task.Assignment.AgentIDs) != 2 {
		t.Errorf("assignees = %v, want 2", result.Task.Assignment.AgentIDs)
	}
}

func TestAssignDuplicateAssigneeDeduplicated(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}}).Task

	result, err := service.Assign(tsk.ID, AssignOptions{Agents: []string{fixture.Backend.ID}})
	if err != nil {
		t.Fatalf("Assign() error = %v", err)
	}
	if len(result.Task.Assignment.AgentIDs) != 1 {
		t.Errorf("assignees = %v, want exactly 1", result.Task.Assignment.AgentIDs)
	}
}

func TestAssignInactiveAgentRejected(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task"}).Task

	orgService := orgServiceForTest(root)
	suspended := "suspended"
	if _, err := orgService.Update(context.Background(), fixture.Backend.ID, organization.UpdateOptions{Status: &suspended}); err != nil {
		t.Fatalf("suspend error = %v", err)
	}

	if _, err := service.Assign(tsk.ID, AssignOptions{Agents: []string{fixture.Backend.ID}}); !errors.Is(err, ErrAgentUnavailable) {
		t.Errorf("error = %v, want ErrAgentUnavailable", err)
	}
}

func TestAssignTerminatedAgentRejected(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task"}).Task

	orgService := orgServiceForTest(root)
	if _, err := orgService.Terminate(context.Background(), fixture.Backend.ID, organization.TerminateOptions{Force: true}); err != nil {
		t.Fatalf("terminate error = %v", err)
	}

	if _, err := service.Assign(tsk.ID, AssignOptions{Agents: []string{fixture.Backend.ID}}); !errors.Is(err, ErrAgentUnavailable) {
		t.Errorf("error = %v, want ErrAgentUnavailable", err)
	}
}

func TestAssignCapacityEnforced(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)

	// The default limit is 3 active tasks per agent.
	titles := []string{"Task One", "Task Two", "Task Three"}
	for _, title := range titles {
		tsk := create(t, service, CreateOptions{Title: title}).Task
		if _, err := service.Assign(tsk.ID, AssignOptions{Agents: []string{fixture.Backend.ID}}); err != nil {
			t.Fatalf("Assign() error = %v", err)
		}
	}

	extra := create(t, service, CreateOptions{Title: "One too many"}).Task
	if _, err := service.Assign(extra.ID, AssignOptions{Agents: []string{fixture.Backend.ID}}); !errors.Is(err, ErrAgentOverCapacity) {
		t.Errorf("error = %v, want ErrAgentOverCapacity", err)
	}
}

func TestAssignReplace(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}}).Task

	result, err := service.Assign(tsk.ID, AssignOptions{Agents: []string{fixture.QA.ID}, Replace: true})
	if err != nil {
		t.Fatalf("Assign() error = %v", err)
	}
	if len(result.Task.Assignment.AgentIDs) != 1 || result.Task.Assignment.AgentIDs[0] != fixture.QA.ID {
		t.Errorf("assignees = %v, want only %s", result.Task.Assignment.AgentIDs, fixture.QA.ID)
	}
}

func TestUnassignOne(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID, fixture.QA.ID}}).Task

	result, err := service.Unassign(tsk.ID, UnassignOptions{Agent: fixture.Backend.ID})
	if err != nil {
		t.Fatalf("Unassign() error = %v", err)
	}
	if len(result.Task.Assignment.AgentIDs) != 1 || result.Task.Assignment.AgentIDs[0] != fixture.QA.ID {
		t.Errorf("assignees = %v", result.Task.Assignment.AgentIDs)
	}
}

func TestUnassignAll(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}}).Task

	result, err := service.Unassign(tsk.ID, UnassignOptions{All: true})
	if err != nil {
		t.Fatalf("Unassign() error = %v", err)
	}
	if len(result.Task.Assignment.AgentIDs) != 0 {
		t.Errorf("assignees = %v, want none", result.Task.Assignment.AgentIDs)
	}
}

func TestAssignedTaskReturnsReadyWhenEmpty(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}}).Task
	if tsk.Status != StatusAssigned {
		t.Fatalf("precondition: status = %q, want assigned", tsk.Status)
	}

	result, err := service.Unassign(tsk.ID, UnassignOptions{All: true})
	if err != nil {
		t.Fatalf("Unassign() error = %v", err)
	}
	if result.Task.Status != StatusReady {
		t.Errorf("status = %q, want ready", result.Task.Status)
	}
}

func TestUnassignInProgressProtection(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)
	tsk := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}}).Task
	started, err := service.Start(tsk.ID, StartOptions{})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	if _, err := service.Unassign(started.Task.ID, UnassignOptions{All: true}); !errors.Is(err, ErrAssigneeRequired) {
		t.Errorf("error = %v, want ErrAssigneeRequired", err)
	}

	// --force allows it.
	result, err := service.Unassign(started.Task.ID, UnassignOptions{All: true, Force: true})
	if err != nil {
		t.Fatalf("forced Unassign() error = %v", err)
	}
	if len(result.Task.Assignment.AgentIDs) != 0 {
		t.Errorf("assignees = %v, want none", result.Task.Assignment.AgentIDs)
	}
}
