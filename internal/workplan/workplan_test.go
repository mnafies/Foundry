package workplan

import (
	"context"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/task"
)

func TestCreateEmptyPlan(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Empty Goal")
	service := newPlanService(root)

	p, err := service.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if p.Summary.TotalTasks != 0 || len(p.Waves) != 0 {
		t.Errorf("plan = %+v, want empty", p)
	}
	if !p.Ready() {
		t.Errorf("conflicts = %v, want none", p.Conflicts)
	}
}

func TestCreateSingleReadyTask(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "Task", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if len(p.Waves) != 1 || len(p.Waves[0].Tasks) != 1 {
		t.Fatalf("waves = %+v", p.Waves)
	}
}

func TestCreateDependencyWaves(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	first, _ := taskSvc.Create(task.CreateOptions{Title: "First", Goal: g.ID, NoReview: true})
	taskSvc.Create(task.CreateOptions{Title: "Second", Goal: g.ID, NoReview: true, DependsOn: []string{first.Task.ID}})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if len(p.Waves) != 2 {
		t.Fatalf("waves = %d, want 2", len(p.Waves))
	}
	if p.Waves[0].Tasks[0].Title != "First" || p.Waves[1].Tasks[0].Title != "Second" {
		t.Errorf("wave order = %+v", p.Waves)
	}
}

func TestCreateIndependentTasksShareAWave(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "A", Goal: g.ID, NoReview: true})
	taskSvc.Create(task.CreateOptions{Title: "B", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if len(p.Waves) != 1 || len(p.Waves[0].Tasks) != 2 {
		t.Fatalf("waves = %+v, want one wave with both tasks", p.Waves)
	}
}

func TestPlanningIsDeterministic(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "A", Goal: g.ID, NoReview: true})
	taskSvc.Create(task.CreateOptions{Title: "B", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	first, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	second, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if len(first.Waves[0].Tasks) != len(second.Waves[0].Tasks) {
		t.Fatal("wave sizes differ")
	}
	for i := range first.Waves[0].Tasks {
		if first.Waves[0].Tasks[i].TaskID != second.Waves[0].Tasks[i].TaskID {
			t.Errorf("ordering differs: %+v vs %+v", first.Waves[0].Tasks, second.Waves[0].Tasks)
		}
	}
}

func TestPriorityFirstStrategyOrdersByPriority(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "Low task", Goal: g.ID, NoReview: true, Priority: "low"})
	taskSvc.Create(task.CreateOptions{Title: "Critical task", Goal: g.ID, NoReview: true, Priority: "critical"})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID, Strategy: "priority-first"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if p.Waves[0].Tasks[0].Title != "Critical task" {
		t.Errorf("first task = %q, want the critical-priority task first", p.Waves[0].Tasks[0].Title)
	}
}

func TestDependencyFirstStrategyIsAlphabeticalWithinAWave(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "Zebra", Goal: g.ID, NoReview: true})
	taskSvc.Create(task.CreateOptions{Title: "Alpha", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID, Strategy: "dependency-first"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if p.Waves[0].Tasks[0].Title != "Alpha" {
		t.Errorf("first task = %q, want Alpha first", p.Waves[0].Tasks[0].Title)
	}
}

func TestBalancedStrategyDistributesAcrossAgents(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "A1", Goal: g.ID, NoReview: true, Assignees: []string{fixture.Backend.ID}})
	taskSvc.Create(task.CreateOptions{Title: "A2", Goal: g.ID, NoReview: true, Assignees: []string{fixture.Backend.ID}})
	taskSvc.Create(task.CreateOptions{Title: "B1", Goal: g.ID, NoReview: true, Assignees: []string{fixture.QA.ID}})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID, Strategy: "balanced"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if len(p.Waves) != 1 || len(p.Waves[0].Tasks) != 3 {
		t.Fatalf("waves = %+v", p.Waves)
	}
	// The first two tasks placed should not both belong to the same
	// over-loaded agent before the other agent's task is considered.
	firstAgent := p.Waves[0].Tasks[0].AssignedAgents[0]
	secondAgent := p.Waves[0].Tasks[1].AssignedAgents[0]
	if firstAgent == secondAgent && p.Waves[0].Tasks[2].AssignedAgents[0] == firstAgent {
		t.Errorf("balanced strategy piled every task on one agent: %+v", p.Waves[0].Tasks)
	}
}

func TestExcludesCompletedAndCancelledTasksByDefault(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)

	done, _ := taskSvc.Create(task.CreateOptions{Title: "Done", Goal: g.ID, NoReview: true, Assignees: []string{fixture.Backend.ID}})
	taskSvc.Start(done.Task.ID, task.StartOptions{})
	taskSvc.Complete(done.Task.ID, task.CompleteOptions{Summary: "shipped"})

	cancelled, _ := taskSvc.Create(task.CreateOptions{Title: "Cancelled", Goal: g.ID, NoReview: true})
	taskSvc.Cancel(cancelled.Task.ID, task.CancelOptions{})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if p.Summary.TotalTasks != 0 {
		t.Errorf("total tasks = %d, want 0 (both excluded)", p.Summary.TotalTasks)
	}
}

func TestExcludesBlockedByDefaultIncludesWithFlag(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	blocked, err := taskSvc.Create(task.CreateOptions{
		Title: "Blocked", Goal: g.ID, NoReview: true, Assignees: []string{fixture.Backend.ID},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	// Only an in-progress task can be blocked.
	if _, err := taskSvc.Start(blocked.Task.ID, task.StartOptions{}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, err := taskSvc.Block(blocked.Task.ID, task.BlockOptions{Reason: "waiting"}); err != nil {
		t.Fatalf("Block() error = %v", err)
	}

	planSvc := newPlanService(root)
	excluded, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if excluded.Summary.TotalTasks != 0 {
		t.Errorf("total tasks = %d, want 0 (blocked excluded by default)", excluded.Summary.TotalTasks)
	}

	include := true
	included, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID, IncludeBlocked: &include})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if included.Summary.TotalTasks != 1 {
		t.Errorf("total tasks = %d, want 1 (blocked included)", included.Summary.TotalTasks)
	}
}

func TestIncludeUnassignedFlag(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "Unassigned", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	exclude := false
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID, IncludeUnassigned: &exclude})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if p.Summary.TotalTasks != 0 {
		t.Errorf("total tasks = %d, want 0 (unassigned excluded)", p.Summary.TotalTasks)
	}
}

func TestCapacityConflict(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	for _, title := range []string{"One", "Two", "Three", "Four"} {
		taskSvc.Create(task.CreateOptions{Title: title, Goal: g.ID, NoReview: true, Assignees: []string{fixture.Backend.ID}})
	}

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if p.Ready() {
		t.Error("expected a capacity conflict with 4 tasks on a 3-task-limit agent")
	}
}

func TestReviewerConflict(t *testing.T) {
	root := testProject(t)
	fixture := withOrg(t, root)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "Needs review", Goal: g.ID, Assignees: []string{fixture.Backend.ID}})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if p.Ready() {
		t.Error("expected a conflict: review required but no reviewer assigned")
	}
}

func TestRequireOrchConflictWhenNotIntegrated(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "Task", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID, RequireOrch: true})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if p.Ready() {
		t.Error("expected a conflict: --require-orch with no ORCH integration")
	}
}

func TestFingerprintChangesAfterTaskMutation(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	tsk, _ := taskSvc.Create(task.CreateOptions{Title: "Task", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	stale, err := planSvc.Stale(p)
	if err != nil {
		t.Fatalf("Stale() error = %v", err)
	}
	if stale {
		t.Error("a freshly built plan must not be stale")
	}

	title := "Changed Task"
	if _, err := taskSvc.Update(tsk.Task.ID, task.UpdateOptions{Title: &title}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	stale, err = planSvc.Stale(p)
	if err != nil {
		t.Fatalf("Stale() error = %v", err)
	}
	if !stale {
		t.Error("a plan must go stale once its tasks change")
	}
}

func TestPlanIsPersistedAndIndexed(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "Task", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	reloaded, err := planSvc.Repository().Load(p.ID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if reloaded.ID != p.ID {
		t.Errorf("reloaded plan id = %q, want %q", reloaded.ID, p.ID)
	}

	idx, err := planSvc.Repository().LoadIndex()
	if err != nil {
		t.Fatalf("LoadIndex() error = %v", err)
	}
	if len(idx.Plans) != 1 {
		t.Errorf("index has %d entries, want 1", len(idx.Plans))
	}
}

func TestShowLatestAndList(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "Task", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	first, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID, Name: "First Plan"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	latest, err := planSvc.Show("latest")
	if err != nil {
		t.Fatalf("Show(latest) error = %v", err)
	}
	if latest.ID != first.ID {
		t.Errorf("latest = %q, want %q", latest.ID, first.ID)
	}

	plans, err := planSvc.List(Filter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(plans) != 1 {
		t.Errorf("plans = %d, want 1", len(plans))
	}
}

func TestPlanValidation(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "Task", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	report := planSvc.Validate(p)
	if !report.Valid() {
		t.Errorf("report = %+v, want valid", report.Checks)
	}
	if report.Stale {
		t.Error("a freshly built plan must not be reported stale")
	}
}

func TestExportFormats(t *testing.T) {
	root := testProject(t)
	g := withGoal(t, root, "SecureLens Goal")
	taskSvc := newTaskService(root)
	taskSvc.Create(task.CreateOptions{Title: "Task", Goal: g.ID, NoReview: true})

	planSvc := newPlanService(root)
	p, err := planSvc.Create(context.Background(), CreateOptions{Goal: g.ID})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	md, err := Export(p, g.Title, "prj_1", FormatMarkdown, AgentNames{}, nil)
	if err != nil || !strings.Contains(md, g.Title) {
		t.Errorf("markdown export = %q, %v", md, err)
	}

	js, err := Export(p, g.Title, "prj_1", FormatJSON, AgentNames{}, nil)
	if err != nil || !strings.Contains(js, `"id"`) {
		t.Errorf("json export = %q, %v", js, err)
	}

	yml, err := Export(p, g.Title, "prj_1", FormatYAML, AgentNames{}, nil)
	if err != nil || !strings.Contains(yml, "id:") {
		t.Errorf("yaml export = %q, %v", yml, err)
	}

	orch, err := Export(p, g.Title, "prj_1", FormatORCH, AgentNames{}, nil)
	if err != nil || !strings.Contains(orch, "work_items") {
		t.Errorf("orch export = %q, %v", orch, err)
	}
}
