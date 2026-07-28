package task

import (
	"errors"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/department"
)

func TestCreateBasicTask(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Implement scanning API"})
	if result.Task.Status != StatusReady {
		t.Errorf("status = %q, want ready", result.Task.Status)
	}
	if result.Task.Type != TypeFeature {
		t.Errorf("type = %q, want the configured default", result.Task.Type)
	}
}

func TestCreateGoalLinkedTask(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Build SecureLens MVP")
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Task", Goal: g.ID})
	if result.Task.GoalID != g.ID {
		t.Errorf("goal_id = %q, want %q", result.Task.GoalID, g.ID)
	}
}

func TestCreateInvalidGoalRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	if _, err := service.Create(CreateOptions{Title: "Task", Goal: "no-such-goal"}); !errors.Is(err, ErrGoalNotFound) {
		t.Errorf("error = %v, want ErrGoalNotFound", err)
	}
}

func TestCreateAllSupportedTaskTypes(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	for _, ty := range Types() {
		result, err := service.Create(CreateOptions{Title: "Task " + string(ty), Type: string(ty)})
		if err != nil {
			t.Errorf("type %s: error = %v", ty, err)
			continue
		}
		if result.Task.Type != ty {
			t.Errorf("type = %q, want %q", result.Task.Type, ty)
		}
	}
}

func TestCreateInvalidTaskTypeRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	if _, err := service.Create(CreateOptions{Title: "Task", Type: "not-a-type"}); !errors.Is(err, ErrInvalidTask) {
		t.Errorf("error = %v, want ErrInvalidTask", err)
	}
}

func TestCreateGeneratesSlug(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Implement the Scanning API!!"})
	if result.Task.Slug != "implement-the-scanning-api" {
		t.Errorf("slug = %q", result.Task.Slug)
	}
}

func TestCreateDuplicateSlugRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	create(t, service, CreateOptions{Title: "Same Title"})
	if _, err := service.Create(CreateOptions{Title: "Same Title"}); !errors.Is(err, ErrDuplicateSlug) {
		t.Errorf("error = %v, want ErrDuplicateSlug", err)
	}
}

func TestCreateAcceptancePolicyWarnsWhenMissing(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Task"})
	found := false
	for _, w := range result.Warnings {
		if strings.Contains(w, "acceptance criteria") {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %v, want an acceptance-criteria warning", result.Warnings)
	}
}

func TestCreateDepartmentValidation(t *testing.T) {
	root := testProject(t)
	withOrg(t, root)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Task", Department: department.SlugEngineering})
	if result.Task.Department != department.SlugEngineering {
		t.Errorf("department = %q", result.Task.Department)
	}

	if _, err := service.Create(CreateOptions{Title: "Task2", Department: "no-such-department"}); !errors.Is(err, department.ErrNotFound) {
		t.Errorf("error = %v, want department.ErrNotFound", err)
	}
}

func TestCreateAssigneeValidation(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Task", Assignees: []string{fixture.Backend.ID}})
	if !result.Task.HasAssignee(fixture.Backend.ID) {
		t.Errorf("assignees = %v", result.Task.Assignment.AgentIDs)
	}
	if result.Task.Status != StatusAssigned {
		t.Errorf("status = %q, want assigned", result.Task.Status)
	}

	if _, err := service.Create(CreateOptions{Title: "Task2", Assignees: []string{"no-such-agent"}}); !errors.Is(err, ErrAgentUnavailable) {
		t.Errorf("error = %v, want ErrAgentUnavailable", err)
	}
}

func TestCreateReviewerValidation(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Task", Reviewer: fixture.Reviewer.ID})
	if result.Task.Review.ReviewerAgentID != fixture.Reviewer.ID || !result.Task.Review.Required {
		t.Errorf("review = %+v", result.Task.Review)
	}
}

func TestCreateDependencyValidation(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	first := create(t, service, CreateOptions{Title: "First"}).Task
	second := create(t, service, CreateOptions{Title: "Second", DependsOn: []string{first.ID}})
	if !second.Task.HasDependency(first.ID) {
		t.Errorf("dependencies = %v", second.Task.Dependencies.Requires)
	}

	if _, err := service.Create(CreateOptions{Title: "Third", DependsOn: []string{"tsk_missing"}}); !errors.Is(err, ErrDependencyNotFound) {
		t.Errorf("error = %v, want ErrDependencyNotFound", err)
	}
}

func TestCreateNoSelfDependency(t *testing.T) {
	// A task cannot name itself as a dependency before it exists; this is
	// exercised through the dependency-add path in dependency_test.go. Here
	// we confirm Validate() itself rejects a self-referencing record.
	tsk := New("tsk_1", "self-task", "Self Task", TypeFeature, testTime)
	tsk.Dependencies.Requires = []string{"tsk_1"}
	tsk.AcceptanceCriteria = []string{}
	if err := Validate(tsk); !errors.Is(err, ErrSelfDependency) {
		t.Errorf("error = %v, want ErrSelfDependency", err)
	}
}

func TestCreateProviderValidation(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Task", Provider: "codex"})
	if result.Task.Execution.ProviderPreference != "codex" {
		t.Errorf("provider = %q", result.Task.Execution.ProviderPreference)
	}

	if _, err := service.Create(CreateOptions{Title: "Task2", Provider: "not-a-provider"}); err == nil {
		t.Error("expected an error for an unsupported provider")
	}
}

func TestCreateUpdatesTheIndex(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	create(t, service, CreateOptions{Title: "One"})
	create(t, service, CreateOptions{Title: "Two"})

	idx, err := service.Repository().LoadIndex()
	if err != nil {
		t.Fatalf("LoadIndex() error = %v", err)
	}
	if len(idx.Tasks) != 2 {
		t.Errorf("index has %d entries, want 2", len(idx.Tasks))
	}
}

// --- Query ---

func TestListIsDeterministic(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	create(t, service, CreateOptions{Title: "B Task"})
	create(t, service, CreateOptions{Title: "A Task"})

	first, err := service.List(Filter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	second, err := service.List(Filter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatalf("listing is not deterministic")
		}
	}
}

func TestListGoalFilter(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	service := newTestService(root)
	create(t, service, CreateOptions{Title: "In goal", Goal: g.ID})
	create(t, service, CreateOptions{Title: "No goal"})

	tasks, err := service.List(Filter{Goal: g.ID})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(tasks) != 1 || tasks[0].Title != "In goal" {
		t.Errorf("tasks = %+v", tasks)
	}
}

func TestListStatusFilter(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	create(t, service, CreateOptions{Title: "Ready one"})
	create(t, service, CreateOptions{Title: "Draft one", Status: "draft"})

	drafts, err := service.List(Filter{Status: "draft"})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(drafts) != 1 || drafts[0].Title != "Draft one" {
		t.Errorf("drafts = %+v", drafts)
	}
}

func TestListAssigneeUnassignedBlockedReadyFilters(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	service := newTestService(root)

	assigned := create(t, service, CreateOptions{Title: "Assigned", Assignees: []string{fixture.Backend.ID}}).Task
	unassigned := create(t, service, CreateOptions{Title: "Unassigned"}).Task

	byAssignee, err := service.List(Filter{Assignee: fixture.Backend.ID})
	if err != nil || len(byAssignee) != 1 || byAssignee[0].ID != assigned.ID {
		t.Errorf("byAssignee = %+v, %v", byAssignee, err)
	}

	unassignedTasks, err := service.List(Filter{Unassigned: true})
	if err != nil || len(unassignedTasks) != 1 {
		t.Errorf("unassignedTasks = %+v, %v", unassignedTasks, err)
	}

	readyTasks, err := service.List(Filter{Ready: true})
	if err != nil || len(readyTasks) != 1 || readyTasks[0].ID != unassigned.ID {
		t.Errorf("readyTasks = %+v, %v", readyTasks, err)
	}
}

func TestShowIncludesDependenciesAndReverseBlockers(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	first := create(t, service, CreateOptions{Title: "First"}).Task
	second := create(t, service, CreateOptions{Title: "Second", DependsOn: []string{first.ID}}).Task

	shown, err := service.Show(first.ID)
	if err != nil {
		t.Fatalf("Show() error = %v", err)
	}
	if len(shown.Task.Dependencies.Blocks) != 1 || shown.Task.Dependencies.Blocks[0] != second.ID {
		t.Errorf("blocks = %v, want [%s]", shown.Task.Dependencies.Blocks, second.ID)
	}
}

// --- Validation ---

func TestValidateFreshWorkStatePasses(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	create(t, service, CreateOptions{Title: "Task"})

	report := service.Validate()
	if !report.Valid() {
		t.Errorf("report = %+v, want valid", report.Checks)
	}
}

func TestValidateDetectsDuplicateActiveSlug(t *testing.T) {
	// Simulate a hand-edited duplicate by writing two files with the same
	// slug directly through the repository.
	root := testProject(t)
	service := newTestService(root)
	first := create(t, service, CreateOptions{Title: "Task"}).Task

	dup := first
	dup.ID = "tsk_999999"
	if err := service.Repository().Save(dup); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	report := service.Validate()
	if report.Valid() {
		t.Error("expected the duplicate slug to be detected")
	}
}
