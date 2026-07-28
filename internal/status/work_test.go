package status

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/goal"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/task"
)

// sharedWorkIDs is one counter shared by every service constructed in these
// tests, so goal and task services writing to the same project's memory
// files never mint colliding mem_ IDs from independent fresh counters.
var sharedWorkIDs = id.Sequence()

func newWorkGoalService(root string) *goal.Service {
	return goal.NewService(root, goal.Options{Clock: clock.Fixed(testTime), IDs: sharedWorkIDs})
}

func newWorkTaskService(root string) *task.Service {
	return task.NewService(root, task.Options{Clock: clock.Fixed(testTime), IDs: sharedWorkIDs})
}

func createGoal(t *testing.T, root, title string) goal.Goal {
	t.Helper()
	result, err := newWorkGoalService(root).Create(goal.CreateOptions{Title: title})
	if err != nil {
		t.Fatalf("goal Create() error = %v", err)
	}
	return result.Goal
}

func createTask(t *testing.T, root string, opts task.CreateOptions) task.Task {
	t.Helper()
	result, err := newWorkTaskService(root).Create(opts)
	if err != nil {
		t.Fatalf("task Create(%+v) error = %v", opts, err)
	}
	return result.Task
}

// TestFiveAssignedTasksAreNotInProgress reproduces the exact SecureLens
// regression end to end: five real tasks are created against a real hired
// agent (--assignee at create time moves a task to "assigned"), and none are
// ever started. Before the fix, describeWork folded StatusAssigned into
// InProgress, so the Work section reported "In Progress 5" for work nobody
// had begun.
func TestFiveAssignedTasksAreNotInProgress(t *testing.T) {
	root := initializedRepo(t)
	orgService := organization.NewService(root, organization.Options{
		Clock: clock.Fixed(testTime), IDs: sharedWorkIDs, Exec: fakeHost{},
	})
	if _, err := orgService.Init(context.Background(), organization.InitOptions{}); err != nil {
		t.Fatalf("org Init() error = %v", err)
	}
	hired, err := orgService.Hire(context.Background(), organization.HireOptions{Role: role.KeyBackend, Provider: "shell"})
	if err != nil {
		t.Fatalf("Hire() error = %v", err)
	}

	g := createGoal(t, root, "Build SecureLens MVP")
	titles := []string{
		"Define SecureLens MVP product scope",
		"Design repository scanning architecture",
		"Implement repository scanning API",
		"Test repository scanning API",
		"Review repository scanning implementation",
	}
	for _, title := range titles {
		tsk := createTask(t, root, task.CreateOptions{
			Title: title, Goal: g.ID, NoReview: true, Assignees: []string{hired.Agent.ID},
		})
		if tsk.Status != task.StatusAssigned {
			t.Fatalf("precondition: %q status = %q, want assigned", title, tsk.Status)
		}
	}

	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil {
		t.Fatalf("runtime.Open() error = %v", err)
	}
	work := describeWork(rt)

	if work.TotalTasks != 5 {
		t.Errorf("TotalTasks = %d, want 5", work.TotalTasks)
	}
	if work.Assigned != 5 {
		t.Errorf("Assigned = %d, want 5", work.Assigned)
	}
	if work.Ready != 0 {
		t.Errorf("Ready = %d, want 0", work.Ready)
	}
	if work.InProgress != 0 {
		t.Errorf("InProgress = %d, want 0: no task was ever started", work.InProgress)
	}
}

// TestAssignedStatusIsNeverCountedAsInProgress directly exercises the
// regression by forcing a task's status to "assigned" and confirming
// describeWork reports it under Assigned, never under InProgress.
func TestAssignedStatusIsNeverCountedAsInProgress(t *testing.T) {
	root := initializedRepo(t)
	g := createGoal(t, root, "Goal")

	for i := 0; i < 5; i++ {
		tsk := createTask(t, root, task.CreateOptions{
			Title: "Task", Slug: taskSlug(i), Goal: g.ID, NoReview: true,
		})
		// Force the status a real assignment would produce, without needing
		// an organization fixture: describeWork must classify purely from
		// what is on disk.
		tsk.Status = task.StatusAssigned
		tsk.Assignment.AgentIDs = []string{"agt_fake"}
		if err := newWorkTaskService(root).Repository().Save(tsk); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
	}

	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil {
		t.Fatalf("runtime.Open() error = %v", err)
	}
	work := describeWork(rt)

	if work.Assigned != 5 {
		t.Errorf("Assigned = %d, want 5", work.Assigned)
	}
	if work.InProgress != 0 {
		t.Errorf("InProgress = %d, want 0 — an assigned-but-not-started task is not in progress", work.InProgress)
	}
	if work.Ready != 0 {
		t.Errorf("Ready = %d, want 0", work.Ready)
	}
}

func taskSlug(i int) string {
	return []string{"task-a", "task-b", "task-c", "task-d", "task-e"}[i]
}

// TestMixedStatusesAggregateIndependently confirms every status category is
// counted in its own bucket, with no cross-contamination.
func TestMixedStatusesAggregateIndependently(t *testing.T) {
	root := initializedRepo(t)
	g := createGoal(t, root, "Goal")
	svc := newWorkTaskService(root)

	statuses := []task.Status{
		task.StatusDraft, task.StatusReady, task.StatusAssigned,
		task.StatusInProgress, task.StatusBlocked, task.StatusInReview,
		task.StatusCompleted, task.StatusCancelled, task.StatusArchived,
	}
	for i, want := range statuses {
		tsk := createTask(t, root, task.CreateOptions{
			Title: "Task", Slug: "task-" + string(rune('a'+i)), Goal: g.ID, NoReview: true, Status: "draft",
		})
		tsk.Status = want
		if want == task.StatusBlocked {
			tsk.Blocker.Reason = "blocked for test"
		}
		if want == task.StatusCompleted {
			tsk.Result.Summary = "done"
			now := testTime
			tsk.CompletedAt = &now
		}
		if want == task.StatusCancelled {
			now := testTime
			tsk.CancelledAt = &now
		}
		if err := svc.Repository().Save(tsk); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
	}

	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil {
		t.Fatalf("runtime.Open() error = %v", err)
	}
	work := describeWork(rt)

	checks := map[string]int{
		"Draft": work.Draft, "Ready": work.Ready, "Assigned": work.Assigned,
		"InProgress": work.InProgress, "Blocked": work.Blocked, "InReview": work.InReview,
		"Completed": work.Completed, "Cancelled": work.Cancelled, "Archived": work.Archived,
	}
	for name, got := range checks {
		if got != 1 {
			t.Errorf("%s = %d, want exactly 1", name, got)
		}
	}
	if work.TotalTasks != 9 {
		t.Errorf("TotalTasks = %d, want 9", work.TotalTasks)
	}
}

// TestLegacyActiveCountIncludesAssignedTasks confirms the backward-compatible
// state.yaml rollup (ActiveTasks) still counts assigned work as active, even
// though the Work section now reports it under its own exact category.
func TestLegacyActiveCountIncludesAssignedTasks(t *testing.T) {
	root := initializedRepo(t)
	g := createGoal(t, root, "Goal")
	svc := newWorkTaskService(root)

	tsk := createTask(t, root, task.CreateOptions{Title: "Task", Goal: g.ID, NoReview: true})
	tsk.Status = task.StatusAssigned
	tsk.Assignment.AgentIDs = []string{"agt_fake"}
	if err := svc.Repository().Save(tsk); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	current := buildStatus(t, root, fakeHost{installed: map[string]string{}})
	if current.Tasks.ActiveTasks != 1 {
		t.Errorf("ActiveTasks = %d, want 1: an assigned task is active work", current.Tasks.ActiveTasks)
	}
}

// TestCancelledAndArchivedTasksAreNotActive confirms the legacy rollup
// excludes finished/abandoned work, matching ActiveCount's documented
// definition.
func TestCancelledAndArchivedTasksAreNotActive(t *testing.T) {
	root := initializedRepo(t)
	g := createGoal(t, root, "Goal")
	svc := newWorkTaskService(root)

	cancelled := createTask(t, root, task.CreateOptions{Title: "Cancelled", Goal: g.ID, NoReview: true})
	cancelled.Status = task.StatusCancelled
	now := testTime
	cancelled.CancelledAt = &now
	if err := svc.Repository().Save(cancelled); err != nil {
		t.Fatal(err)
	}

	archived := createTask(t, root, task.CreateOptions{Title: "Archived", Slug: "archived-task", Goal: g.ID, NoReview: true})
	archived.Status = task.StatusArchived
	if err := svc.Repository().Save(archived); err != nil {
		t.Fatal(err)
	}

	current := buildStatus(t, root, fakeHost{installed: map[string]string{}})
	if current.Tasks.ActiveTasks != 0 {
		t.Errorf("ActiveTasks = %d, want 0: cancelled/archived tasks are not active", current.Tasks.ActiveTasks)
	}
	if current.Work.TotalTasks != 2 {
		t.Errorf("TotalTasks = %d, want 2", current.Work.TotalTasks)
	}
}

// TestStatusJSONContainsExactWorkCounts confirms the JSON encoding exposes
// every category under a stable field name — a consumer must be able to
// read "assigned" without it having been merged into "in_progress".
func TestStatusJSONContainsExactWorkCounts(t *testing.T) {
	root := initializedRepo(t)
	g := createGoal(t, root, "Goal")
	svc := newWorkTaskService(root)

	tsk := createTask(t, root, task.CreateOptions{Title: "Task", Goal: g.ID, NoReview: true})
	tsk.Status = task.StatusAssigned
	tsk.Assignment.AgentIDs = []string{"agt_fake"}
	if err := svc.Repository().Save(tsk); err != nil {
		t.Fatal(err)
	}

	current := buildStatus(t, root, fakeHost{installed: map[string]string{}})
	data, err := json.Marshal(current)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	work, ok := decoded["work"].(map[string]any)
	if !ok {
		t.Fatalf("work section missing or wrong shape: %v", decoded["work"])
	}
	if work["assigned"] != float64(1) {
		t.Errorf("work.assigned = %v, want 1", work["assigned"])
	}
	if work["in_progress"] != float64(0) {
		t.Errorf("work.in_progress = %v, want 0", work["in_progress"])
	}
}

// TestDescribeWorkWithoutInitializationRemainsCompatible confirms a project
// with no goals or tasks at all still reports the pre-existing "not
// initialized" shape — this fix must not change behaviour for a project that
// predates work management.
func TestDescribeWorkWithoutInitializationRemainsCompatible(t *testing.T) {
	root := initializedRepo(t)

	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil {
		t.Fatalf("runtime.Open() error = %v", err)
	}
	work := describeWork(rt)

	if work.Initialized {
		t.Error("Initialized = true, want false: no goal/task command has run yet")
	}
	if work.TotalTasks != 0 || work.Assigned != 0 || work.InProgress != 0 {
		t.Errorf("work = %+v, want an entirely zero-value summary", work)
	}
}

func TestActiveCountDefinition(t *testing.T) {
	w := Work{Ready: 1, Assigned: 2, InProgress: 3, Blocked: 4, InReview: 5, Completed: 100, Cancelled: 100, Archived: 100}
	if got := w.ActiveCount(); got != 15 {
		t.Errorf("ActiveCount() = %d, want 15 (ready+assigned+in_progress+blocked+in_review only)", got)
	}
}
