package goal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/runtime"
)

var testTime = time.Date(2026, 7, 28, 9, 0, 0, 0, time.UTC)

// sharedIDs is one counter shared by every service constructed in this
// package's tests, so two services writing to the same memory file never
// mint colliding mem_ IDs from independent fresh counters.
var sharedIDs = id.Sequence()

type fakeExec struct{}

func (fakeExec) LookPath(string) (string, error) { return "", errors.New("not found") }
func (fakeExec) Output(context.Context, string, ...string) (string, error) {
	return "", errors.New("not found")
}

// testProject creates a repository with an initialized Foundry runtime.
func testProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(resolved, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Init(context.Background(), resolved, runtime.Options{
		Clock: clock.Fixed(testTime), IDs: sharedIDs, Exec: fakeExec{},
	}); err != nil {
		t.Fatal(err)
	}
	return resolved
}

func newTestService(root string) *Service {
	return NewService(root, Options{Clock: clock.Fixed(testTime), IDs: sharedIDs})
}

// withOrg founds an organization with one active agent, for owner tests.
func withOrg(t *testing.T, root string) agent.Agent {
	t.Helper()
	orgService := organization.NewService(root, organization.Options{
		Clock: clock.Fixed(testTime), IDs: sharedIDs, Exec: fakeExec{},
	})
	if _, err := orgService.Init(context.Background(), organization.InitOptions{}); err != nil {
		t.Fatalf("org Init() error = %v", err)
	}
	result, err := orgService.Hire(context.Background(), organization.HireOptions{
		Role: role.KeyProduct, Provider: "shell",
	})
	if err != nil {
		t.Fatalf("Hire() error = %v", err)
	}
	return result.Agent
}

func create(t *testing.T, service *Service, opts CreateOptions) CreateResult {
	t.Helper()
	result, err := service.Create(opts)
	if err != nil {
		t.Fatalf("Create(%+v) error = %v", opts, err)
	}
	return result
}

func TestCreateActiveGoal(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Build SecureLens MVP"})

	if result.Goal.Status != StatusActive {
		t.Errorf("status = %q, want active", result.Goal.Status)
	}
	if result.Goal.ID == "" || result.Goal.Slug != "build-securelens-mvp" {
		t.Errorf("id/slug = %q/%q", result.Goal.ID, result.Goal.Slug)
	}
	if result.File == "" {
		t.Error("file path was not reported")
	}
}

func TestCreateDraftGoal(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Draft goal", Draft: true})
	if result.Goal.Status != StatusDraft {
		t.Errorf("status = %q, want draft", result.Goal.Status)
	}
}

func TestCreateGeneratesSlugFromTitle(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Ship the V2 API!!"})
	if result.Goal.Slug != "ship-the-v2-api" {
		t.Errorf("slug = %q", result.Goal.Slug)
	}
}

func TestCreateDuplicateSlugRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	create(t, service, CreateOptions{Title: "Build SecureLens MVP"})
	_, err := service.Create(CreateOptions{Title: "Build SecureLens MVP"})
	if !errors.Is(err, ErrDuplicateSlug) {
		t.Errorf("error = %v, want ErrDuplicateSlug", err)
	}
}

func TestCreateCustomPriority(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Goal", Priority: "critical"})
	if result.Goal.Priority != PriorityCritical {
		t.Errorf("priority = %q, want critical", result.Goal.Priority)
	}
}

func TestCreateInheritsProjectMilestoneAndSprint(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Goal"})
	if result.Goal.Timeframe.Milestone != "v0.1" {
		t.Errorf("milestone = %q, want v0.1 (the project default)", result.Goal.Timeframe.Milestone)
	}
	if result.Goal.Timeframe.Sprint != 1 {
		t.Errorf("sprint = %d, want 1", result.Goal.Timeframe.Sprint)
	}
}

func TestCreateWithValidOwnerAgent(t *testing.T) {
	root := testProject(t)
	owner := withOrg(t, root)
	service := newTestService(root)

	result := create(t, service, CreateOptions{Title: "Goal", OwnerAgent: owner.ID})
	if result.Goal.Owner.AgentID != owner.ID {
		t.Errorf("owner = %q, want %q", result.Goal.Owner.AgentID, owner.ID)
	}
}

func TestCreateWithInvalidOwnerAgentRejected(t *testing.T) {
	root := testProject(t)
	withOrg(t, root)
	service := newTestService(root)

	_, err := service.Create(CreateOptions{Title: "Goal", OwnerAgent: "no-such-agent"})
	if !errors.Is(err, ErrOwnerNotFound) {
		t.Errorf("error = %v, want ErrOwnerNotFound", err)
	}
}

func TestCreateTargetDateValidation(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	if _, err := service.Create(CreateOptions{Title: "Goal", TargetDate: "not-a-date"}); !errors.Is(err, ErrInvalidGoal) {
		t.Errorf("error = %v, want ErrInvalidGoal", err)
	}

	result := create(t, service, CreateOptions{Title: "Goal 2", TargetDate: "2026-12-31"})
	if result.Goal.Timeframe.TargetDate == nil || result.Goal.Timeframe.TargetDate.Format("2006-01-02") != "2026-12-31" {
		t.Errorf("target date = %v", result.Goal.Timeframe.TargetDate)
	}
}

func TestCreateSuccessCriteriaDeduplicated(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	result := create(t, service, CreateOptions{
		Title:           "Goal",
		SuccessCriteria: []string{"A", "a", "B", ""},
	})
	if len(result.Goal.SuccessCriteria) != 2 {
		t.Errorf("success criteria = %v, want 2 deduplicated entries", result.Goal.SuccessCriteria)
	}
}

func TestCreateUpdatesTheIndex(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	create(t, service, CreateOptions{Title: "Goal One"})
	create(t, service, CreateOptions{Title: "Goal Two"})

	idx, err := service.Repository().LoadIndex()
	if err != nil {
		t.Fatalf("LoadIndex() error = %v", err)
	}
	if len(idx.Goals) != 2 {
		t.Errorf("index has %d entries, want 2", len(idx.Goals))
	}
}

// --- Lifecycle ---

func TestLifecycleDraftToActive(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	g := create(t, service, CreateOptions{Title: "Goal", Draft: true}).Goal

	status := "active"
	result, err := service.Update(g.ID, UpdateOptions{Status: &status})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if result.Goal.Status != StatusActive {
		t.Errorf("status = %q", result.Goal.Status)
	}
}

func TestLifecycleActiveToPausedToActive(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	g := create(t, service, CreateOptions{Title: "Goal"}).Goal

	paused := "paused"
	result, err := service.Update(g.ID, UpdateOptions{Status: &paused})
	if err != nil {
		t.Fatalf("pause error = %v", err)
	}
	if result.Goal.Status != StatusPaused {
		t.Fatalf("status = %q, want paused", result.Goal.Status)
	}

	active := "active"
	result, err = service.Update(g.ID, UpdateOptions{Status: &active})
	if err != nil {
		t.Fatalf("reactivate error = %v", err)
	}
	if result.Goal.Status != StatusActive {
		t.Errorf("status = %q, want active", result.Goal.Status)
	}
}

func TestLifecycleInvalidTransitionRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	g := create(t, service, CreateOptions{Title: "Goal", Draft: true}).Goal

	achieved := "achieved"
	if _, err := service.Update(g.ID, UpdateOptions{Status: &achieved}); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("error = %v, want ErrInvalidTransition (draft -> achieved is not allowed)", err)
	}
}

func TestCloseAchievedWithUnfinishedTasksRejected(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	g := create(t, service, CreateOptions{Title: "Goal"}).Goal

	unfinished := func(string) (int, error) { return 2, nil }
	_, err := service.Close(g.ID, CloseOptions{}, unfinished)
	if !errors.Is(err, ErrUnfinishedTasks) {
		t.Errorf("error = %v, want ErrUnfinishedTasks", err)
	}
}

func TestCloseForcedRecordsWarning(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	g := create(t, service, CreateOptions{Title: "Goal"}).Goal

	unfinished := func(string) (int, error) { return 1, nil }
	result, err := service.Close(g.ID, CloseOptions{Force: true}, unfinished)
	if err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if len(result.Warnings) == 0 {
		t.Error("expected a warning about unfinished tasks")
	}
	if result.Goal.Status != StatusAchieved {
		t.Errorf("status = %q, want achieved", result.Goal.Status)
	}
	if result.Goal.ClosedAt == nil {
		t.Error("closed_at was not set")
	}
}

func TestCloseCancelledIgnoresUnfinishedTasks(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	g := create(t, service, CreateOptions{Title: "Goal"}).Goal

	unfinished := func(string) (int, error) { return 5, nil }
	result, err := service.Close(g.ID, CloseOptions{Status: StatusCancelled}, unfinished)
	if err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if result.Goal.Status != StatusCancelled {
		t.Errorf("status = %q, want cancelled", result.Goal.Status)
	}
}

func TestArchivedLifecycle(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	g := create(t, service, CreateOptions{Title: "Goal"}).Goal

	result, err := service.Close(g.ID, CloseOptions{Status: StatusCancelled}, nil)
	if err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	archived := "archived"
	updated, err := service.Update(result.Goal.ID, UpdateOptions{Status: &archived})
	if err != nil {
		t.Fatalf("archive error = %v", err)
	}
	if updated.Goal.Status != StatusArchived {
		t.Errorf("status = %q, want archived", updated.Goal.Status)
	}
}

// --- Query ---

func TestListIsDeterministic(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	create(t, service, CreateOptions{Title: "B Goal"})
	create(t, service, CreateOptions{Title: "A Goal"})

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
	// Both are active + medium priority: title breaks the tie.
	if first[0].Title != "A Goal" {
		t.Errorf("first = %q, want A Goal first", first[0].Title)
	}
}

func TestListFiltersByStatus(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	create(t, service, CreateOptions{Title: "Active Goal"})
	create(t, service, CreateOptions{Title: "Draft Goal", Draft: true})

	drafts, err := service.List(Filter{Status: "draft"})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(drafts) != 1 || drafts[0].Title != "Draft Goal" {
		t.Errorf("drafts = %+v", drafts)
	}
}

func TestShowByIDAndSlug(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	g := create(t, service, CreateOptions{Title: "Findable Goal"}).Goal

	byID, err := service.Show(g.ID)
	if err != nil || byID.ID != g.ID {
		t.Errorf("Show(id) = %+v, %v", byID, err)
	}
	bySlug, err := service.Show(g.Slug)
	if err != nil || bySlug.ID != g.ID {
		t.Errorf("Show(slug) = %+v, %v", bySlug, err)
	}
}

func TestUpdateOwnerAndClearOwner(t *testing.T) {
	root := testProject(t)
	owner := withOrg(t, root)
	service := newTestService(root)
	g := create(t, service, CreateOptions{Title: "Goal"}).Goal

	result, err := service.Update(g.ID, UpdateOptions{OwnerAgent: &owner.ID})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if result.Goal.Owner.AgentID != owner.ID {
		t.Errorf("owner = %q", result.Goal.Owner.AgentID)
	}

	cleared, err := service.Update(g.ID, UpdateOptions{ClearOwner: true})
	if err != nil {
		t.Fatalf("clear owner error = %v", err)
	}
	if cleared.Goal.Owner.Type != OwnerHuman || cleared.Goal.Owner.AgentID != "" {
		t.Errorf("owner after clear = %+v", cleared.Goal.Owner)
	}
}

func TestValidateFreshWorkStatePasses(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)
	create(t, service, CreateOptions{Title: "Goal"})

	report := service.Validate()
	if !report.Valid() {
		t.Errorf("report = %+v, want valid", report.Checks)
	}
}

func TestValidateWithoutWorkManagementStillPasses(t *testing.T) {
	root := testProject(t)
	service := newTestService(root)

	report := service.Validate()
	if !report.Valid() {
		t.Errorf("report = %+v, want valid for an uninitialized work store", report.Checks)
	}
}
