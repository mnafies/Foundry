package orchsync

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/orch"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

var testTime = time.Date(2026, 7, 28, 10, 0, 0, 0, time.UTC)

// fakeHost is a machine with every AI provider installed and nothing else.
type fakeHost struct{}

func (fakeHost) LookPath(name string) (string, error)                      { return "/fake/bin/" + name, nil }
func (fakeHost) Output(context.Context, string, ...string) (string, error) { return "", nil }

// project builds a repository with a runtime, an organization and the agents a
// test asks for, and returns the ORCH integration service over it.
func project(t *testing.T, roles ...string) (string, *Service, *fakeAdapter) {
	t.Helper()

	root := t.TempDir()
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(resolved, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	// One shared ID generator for the whole test: two independently-seeded
	// sequences would both start at 1 and collide the moment they write to the
	// same memory files.
	ids := id.Sequence()

	ctx := context.Background()
	if _, err := runtime.Init(ctx, resolved, runtime.Options{
		Clock: clock.Fixed(testTime), IDs: ids, Exec: fakeHost{},
	}); err != nil {
		t.Fatal(err)
	}

	available := organization.Availability{
		agent.ProviderClaude: true, agent.ProviderCodex: true, agent.ProviderGemini: true,
	}
	orgService := organization.NewService(resolved, organization.Options{
		Clock: clock.Fixed(testTime), IDs: ids, Exec: fakeHost{}, Availability: available,
	})
	if _, err := orgService.Init(ctx, organization.InitOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, key := range roles {
		if _, err := orgService.Hire(ctx, organization.HireOptions{Role: key}); err != nil {
			t.Fatalf("hiring %s: %v", key, err)
		}
	}

	adapter := newFakeAdapter()
	service := NewService(resolved, Options{
		Clock: clock.Fixed(testTime), IDs: ids, Exec: fakeHost{}, Adapter: adapter,
	})
	return resolved, service, adapter
}

// initialized returns a project with the integration already wired in.
func initialized(t *testing.T, roles ...string) (string, *Service, *fakeAdapter) {
	t.Helper()

	root, service, adapter := project(t, roles...)
	if _, err := service.Init(context.Background(), InitOptions{}); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	return root, service, adapter
}

func TestInitCreatesTheIntegration(t *testing.T) {
	root, service, adapter := project(t, role.KeyBackend)

	result, err := service.Init(context.Background(), InitOptions{})
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	for _, rel := range []string{
		"config.yaml", "state.yaml", "mappings.yaml",
		filepath.Join("snapshots", ".gitkeep"), filepath.Join("locks", ".gitkeep"),
	} {
		if _, err := os.Stat(filepath.Join(root, ".foundry", "integrations", "orch", rel)); err != nil {
			t.Errorf("missing %s", rel)
		}
	}
	if result.State.Status != StatusReady {
		t.Errorf("status = %q, want ready", result.State.Status)
	}
	if result.Config.Synchronization.Direction != Direction {
		t.Errorf("direction = %q", result.Config.Synchronization.Direction)
	}
	// Execution stays off: this release never runs anything.
	if result.Config.Execution.AllowProviderInvocation || result.Config.Execution.AllowTaskExecution {
		t.Error("generation enabled execution")
	}
	if !containsCall(adapter.mutations(), "initialize") {
		t.Error("the ORCH workspace was not prepared")
	}
}

func TestInitRequiresRuntimeAndOrganization(t *testing.T) {
	t.Run("no runtime", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		service := NewService(root, Options{Clock: clock.Fixed(testTime), IDs: id.Sequence(),
			Exec: fakeHost{}, Adapter: newFakeAdapter()})

		if _, err := service.Init(context.Background(), InitOptions{}); !errors.Is(err, runtime.ErrNotInitialized) {
			t.Errorf("error = %v, want the runtime to be required", err)
		}
	})

	t.Run("no organization", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := runtime.Init(context.Background(), root, runtime.Options{
			Clock: clock.Fixed(testTime), IDs: id.Sequence(), Exec: fakeHost{},
		}); err != nil {
			t.Fatal(err)
		}
		service := NewService(root, Options{Clock: clock.Fixed(testTime), IDs: id.Sequence(),
			Exec: fakeHost{}, Adapter: newFakeAdapter()})

		if _, err := service.Init(context.Background(), InitOptions{}); !errors.Is(err, organization.ErrNotInitialized) {
			t.Errorf("error = %v, want the organization to be required", err)
		}
	})
}

func TestInitIsIdempotentAndForceBacksUp(t *testing.T) {
	root, service, _ := initialized(t, role.KeyBackend)

	again, err := service.Init(context.Background(), InitOptions{})
	if err != nil {
		t.Fatalf("second Init() error = %v", err)
	}
	if got := again.Count(ActionPreserved); got != len(again.Resources) {
		t.Errorf("preserved %d of %d resources", got, len(again.Resources))
	}

	configPath := filepath.Join(root, ".foundry", "integrations", "orch", "config.yaml")
	edited, err := storage.ReadText(configPath)
	if err != nil {
		t.Fatal(err)
	}
	edited = strings.Replace(edited, "prune: false", "prune: false # reviewed", 1)
	if err := storage.WriteText(configPath, edited); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Init(context.Background(), InitOptions{}); err != nil {
		t.Fatal(err)
	}
	if content, _ := storage.ReadText(configPath); !strings.Contains(content, "# reviewed") {
		t.Error("an edited config was overwritten without --force")
	}

	forced, err := service.Init(context.Background(), InitOptions{Force: true})
	if err != nil {
		t.Fatalf("forced Init() error = %v", err)
	}
	if forced.Count(ActionReplaced) == 0 || forced.BackupDir == "" {
		t.Fatalf("force did not replace and back up: %+v", forced)
	}
	backup := filepath.Join(root, forced.BackupDir, "config.yaml")
	if content, err := storage.ReadText(backup); err != nil || !strings.Contains(content, "# reviewed") {
		t.Errorf("the backup does not hold the replaced config: %v", err)
	}
}

func TestInitDegradesWhenOrchIsUnavailable(t *testing.T) {
	_, service, adapter := project(t, role.KeyBackend)
	adapter.inspectErr = orch.ErrBinaryNotFound

	if _, err := service.Init(context.Background(), InitOptions{}); err == nil {
		t.Fatal("initialization succeeded with ORCH missing and no --allow-unavailable")
	}

	result, err := service.Init(context.Background(), InitOptions{AllowUnavailable: true})
	if err != nil {
		t.Fatalf("Init(--allow-unavailable) error = %v", err)
	}
	if result.State.Status != StatusDegraded {
		t.Errorf("status = %q, want degraded", result.State.Status)
	}
	if len(result.Warnings) == 0 {
		t.Error("a degraded integration was not explained")
	}
}

func TestSkipOrchWorkspaceTouchesNothing(t *testing.T) {
	_, service, adapter := project(t, role.KeyBackend)

	result, err := service.Init(context.Background(), InitOptions{SkipOrchWorkspace: true})
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	if !result.Workspace.Skipped {
		t.Error("the workspace was not reported as skipped")
	}
	if containsCall(adapter.mutations(), "initialize") {
		t.Error("--skip-orch-workspace still initialized ORCH")
	}
}

func TestPlanCreatesEverythingForAnEmptyBackend(t *testing.T) {
	_, service, adapter := initialized(t, role.KeyCTO, role.KeyBackend, role.KeyReviewer)

	plan, err := service.Plan(context.Background(), false)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}

	// Three agents and the three departments that hold them.
	if plan.Summary.Create != 6 {
		t.Errorf("create = %d, want 6\n%+v", plan.Summary.Create, plan.Operations)
	}
	if plan.Summary.Conflict != 0 {
		t.Errorf("conflicts = %d", plan.Summary.Conflict)
	}
	if plan.Fingerprint == "" || plan.ID == "" {
		t.Error("the plan has no identity or fingerprint")
	}

	// Agents must be planned before teams: ORCH cannot create a team without
	// a lead agent that already exists.
	firstTeam, lastAgent := -1, -1
	for _, operation := range plan.Operations {
		switch operation.Type {
		case OpCreateAgent:
			lastAgent = operation.Sequence
		case OpCreateTeam:
			if firstTeam < 0 {
				firstTeam = operation.Sequence
			}
		}
	}
	if firstTeam < lastAgent {
		t.Errorf("teams are planned before agents (team %d, agent %d)", firstTeam, lastAgent)
	}

	// Planning never touches ORCH.
	if len(adapter.mutations()) > 1 {
		t.Errorf("planning mutated ORCH: %v", adapter.mutations())
	}
}

func TestPlanIsDeterministicAndStored(t *testing.T) {
	root, service, _ := initialized(t, role.KeyCTO, role.KeyBackend)

	first, err := service.Plan(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Plan(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}

	if first.Fingerprint != second.Fingerprint {
		t.Error("the fingerprint is not stable across identical plans")
	}
	if names(first.Operations) != names(second.Operations) {
		t.Errorf("operation order is not deterministic:\n%s\n%s", names(first.Operations), names(second.Operations))
	}

	stored := filepath.Join(root, ".foundry", "integrations", "orch", "last-plan.yaml")
	if _, err := os.Stat(stored); err != nil {
		t.Errorf("the plan was not stored: %v", err)
	}
}

// A provider ORCH cannot drive is a conflict, never a silent substitution.
func TestPlanReportsAdapterConflict(t *testing.T) {
	_, service, adapter := initialized(t, role.KeyQA) // QA recommends Gemini
	// ORCH 1.0.31 advertises no gemini adapter.
	adapter.capabilities.Adapters = []string{"claude", "codex", "shell"}

	plan, err := service.Plan(context.Background(), false)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}

	if plan.Summary.Conflict != 1 {
		t.Fatalf("conflicts = %d, want 1\n%+v", plan.Summary.Conflict, plan.Operations)
	}
	var conflict Operation
	for _, operation := range plan.Operations {
		if operation.Type == OpConflict {
			conflict = operation
		}
	}
	if !strings.Contains(conflict.Reason, "gemini") {
		t.Errorf("reason = %q", conflict.Reason)
	}
	if !strings.Contains(conflict.Guidance, "foundry org update") {
		t.Errorf("guidance = %q, want a corrective command", conflict.Guidance)
	}
	if !plan.HasConflicts() {
		t.Error("the plan does not report itself as conflicted")
	}
}

func TestPlanSkipsTerminatedAndInactiveAgents(t *testing.T) {
	root, service, _ := initialized(t, role.KeyBackend, role.KeyReviewer)

	// Reuse the service's own store by loading and terminating through a
	// fresh organization.Service that shares no generator: termination does
	// not mint new memory-affecting IDs the way Hire does, so this is safe.
	orgService := organization.NewService(root, organization.Options{
		Clock: clock.Fixed(testTime), IDs: id.Sequence(), Exec: fakeHost{},
		Availability: organization.Availability{agent.ProviderClaude: true, agent.ProviderCodex: true},
	})
	if _, err := orgService.Terminate(context.Background(), "code-reviewer", organization.TerminateOptions{
		Reason: "not needed",
	}); err != nil {
		t.Fatal(err)
	}

	plan, err := service.Plan(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}

	var skipped bool
	for _, operation := range plan.Operations {
		if operation.Type == OpSkipAgent && strings.Contains(operation.Reason, "terminated") {
			skipped = true
		}
		if operation.Type == OpCreateAgent && operation.FoundrySlug == "code-reviewer" {
			t.Error("a terminated agent was planned for creation")
		}
	}
	if !skipped {
		t.Errorf("the terminated agent was not reported:\n%+v", plan.Operations)
	}
}

func TestSyncRequiresApprovalAndAPlan(t *testing.T) {
	_, service, adapter := initialized(t, role.KeyBackend)

	if _, err := service.Sync(context.Background(), SyncOptions{Approve: true}); !errors.Is(err, ErrPlanRequired) {
		t.Errorf("error = %v, want ErrPlanRequired", err)
	}

	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Sync(context.Background(), SyncOptions{}); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("error = %v, want ErrApprovalRequired", err)
	}
	if len(adapter.mutations()) > 1 {
		t.Errorf("a refused sync mutated ORCH: %v", adapter.mutations())
	}
}

func TestDryRunMutatesNothing(t *testing.T) {
	_, service, adapter := initialized(t, role.KeyBackend)
	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	result, err := service.Sync(context.Background(), SyncOptions{DryRun: true})
	if err != nil {
		t.Fatalf("Sync(--dry-run) error = %v", err)
	}

	if result.Applied != 0 || result.Skipped == 0 {
		t.Errorf("dry run applied %d operations", result.Applied)
	}
	for _, call := range adapter.mutations() {
		if strings.HasPrefix(call, "create_") {
			t.Errorf("the dry run created something: %s", call)
		}
	}
}

// A plan describes a state of the world; if the organization moves on, the
// plan must be refused rather than applied.
func TestSyncRejectsAStalePlan(t *testing.T) {
	root, service, _ := initialized(t, role.KeyBackend)
	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	orgService := organization.NewService(root, organization.Options{
		Clock: clock.Fixed(testTime), IDs: id.Sequence(), Exec: fakeHost{},
		Availability: organization.Availability{agent.ProviderClaude: true, agent.ProviderCodex: true},
	})
	if _, err := orgService.Hire(context.Background(), organization.HireOptions{Role: role.KeyReviewer}); err != nil {
		t.Fatal(err)
	}

	_, err := service.Sync(context.Background(), SyncOptions{Approve: true})

	if !errors.Is(err, ErrPlanStale) {
		t.Fatalf("error = %v, want ErrPlanStale", err)
	}
	if !strings.Contains(err.Error(), "foundry orch plan") {
		t.Errorf("error = %v, want it to name the fix", err)
	}
}

func TestSyncRejectsAConflictedPlan(t *testing.T) {
	_, service, adapter := initialized(t, role.KeyQA)
	adapter.capabilities.Adapters = []string{"claude", "codex", "shell"}

	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	_, err := service.Sync(context.Background(), SyncOptions{Approve: true})

	if !errors.Is(err, ErrPlanConflict) {
		t.Errorf("error = %v, want ErrPlanConflict", err)
	}
}

func TestSyncCreatesAgentsThenTeamsAndIsIdempotent(t *testing.T) {
	_, service, adapter := initialized(t, role.KeyCTO, role.KeyBackend, role.KeyReviewer)

	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	result, err := service.Sync(context.Background(), SyncOptions{Approve: true})
	if err != nil {
		t.Fatalf("Sync() error = %v", err)
	}

	if result.Applied != 6 || result.Failed != 0 {
		t.Fatalf("applied %d, failed %d\n%+v", result.Applied, result.Failed, result.Operations)
	}
	if result.Snapshot == "" {
		t.Error("no snapshot was recorded")
	}

	// Every team was created after the agents that populate it.
	calls := adapter.mutations()
	firstTeam := indexOfPrefix(calls, "create_team:")
	lastAgent := lastIndexOfPrefix(calls, "create_agent:")
	if firstTeam < lastAgent {
		t.Errorf("a team was created before its agents: %v", calls)
	}

	// Re-planning after a successful sync proposes nothing.
	plan, err := service.Plan(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Summary.Create != 0 || plan.Summary.Update != 0 {
		t.Errorf("a second plan is not idempotent: %+v", plan.Summary)
	}
	if plan.Summary.Preserve != 6 {
		t.Errorf("preserve = %d, want 6", plan.Summary.Preserve)
	}

	// And a second sync creates no duplicates.
	before := len(adapter.agents)
	if _, err := service.Sync(context.Background(), SyncOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}
	if len(adapter.agents) != before {
		t.Errorf("a repeated sync created %d duplicate agents", len(adapter.agents)-before)
	}
}

func TestSyncReportsPartialFailure(t *testing.T) {
	_, service, adapter := initialized(t, role.KeyCTO, role.KeyBackend)
	adapter.failCreateAgent["Backend Engineer"] = errors.New("orch refused")

	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	result, err := service.Sync(context.Background(), SyncOptions{Approve: true, ContinueOnError: true})

	if !errors.Is(err, ErrPartialSync) {
		t.Fatalf("error = %v, want ErrPartialSync", err)
	}
	if result.Failed == 0 {
		t.Error("the failure was not reported")
	}
	if result.Applied == 0 {
		t.Error("the successful operations were not reported")
	}
	// What did succeed is still recorded, so a re-plan can continue.
	mappings, err := service.Repository().LoadMappings()
	if err != nil {
		t.Fatal(err)
	}
	if len(mappings.Agents) == 0 {
		t.Error("no mapping survived a partial synchronization")
	}
}

func TestSyncLockIsExclusiveAndCleanedUp(t *testing.T) {
	root, service, _ := initialized(t, role.KeyBackend)
	locks := filepath.Join(root, ".foundry", "integrations", "orch", "locks")

	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	// A lock held by this live process blocks a second synchronization.
	held, err := Acquire(locks, "sync_other", os.Getpid(), "test-host", testTime)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Sync(context.Background(), SyncOptions{Approve: true}); !errors.Is(err, ErrLocked) {
		t.Errorf("error = %v, want ErrLocked", err)
	}
	held.Release()

	if _, err := service.Sync(context.Background(), SyncOptions{Approve: true}); err != nil {
		t.Fatalf("Sync() after release error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(locks, LockFile)); !os.IsNotExist(err) {
		t.Error("the lock was not cleaned up after a successful sync")
	}
}

func TestStaleLockIsReclaimed(t *testing.T) {
	dir := t.TempDir()

	// A lock from a process that no longer exists, older than the threshold.
	if _, err := Acquire(dir, "sync_dead", 999999, "old-host", testTime.Add(-2*StaleLockAge)); err != nil {
		t.Fatal(err)
	}

	held, err := Acquire(dir, "sync_new", os.Getpid(), "this-host", testTime)
	if err != nil {
		t.Fatalf("a stale lock was not reclaimed: %v", err)
	}
	if held.Lock.OperationID != "sync_new" {
		t.Errorf("lock = %+v", held.Lock)
	}
	held.Release()
}

func TestDiffClassifiesDrift(t *testing.T) {
	_, service, adapter := initialized(t, role.KeyBackend)
	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Sync(context.Background(), SyncOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	t.Run("in sync", func(t *testing.T) {
		diff, err := service.Diff(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !diff.InSync() {
			t.Errorf("status = %q, entries = %+v", diff.Status, diff.Entries)
		}
	})

	t.Run("orch changed", func(t *testing.T) {
		adapter.removeAgent(adapter.agents[0].ID)

		diff, err := service.Diff(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if diff.Status != DriftOrch {
			t.Errorf("status = %q, want %q", diff.Status, DriftOrch)
		}
		if diff.OrchChanges == 0 {
			t.Error("the ORCH-side change was not counted")
		}
	})

	t.Run("extra in orch is reported and left alone", func(t *testing.T) {
		foreign := adapter.addForeignAgent("Someone Else's Agent")

		diff, err := service.Diff(context.Background())
		if err != nil {
			t.Fatal(err)
		}

		var found bool
		for _, entry := range diff.Entries {
			if entry.OrchID == foreign.ID && entry.Status == DriftExtraInOrch {
				found = true
				if !strings.Contains(entry.Detail, "left untouched") {
					t.Errorf("detail = %q", entry.Detail)
				}
			}
		}
		if !found {
			t.Errorf("the foreign agent was not reported: %+v", diff.Entries)
		}
	})
}

func TestValidateAcceptsAFreshIntegrationAndDetectsFaults(t *testing.T) {
	root, service, _ := initialized(t, role.KeyBackend)

	report := service.Validate(context.Background())
	if !report.Valid() {
		t.Fatalf("a fresh integration is invalid: %s", report.FirstFailure())
	}

	t.Run("malformed yaml", func(t *testing.T) {
		path := filepath.Join(root, ".foundry", "integrations", "orch", "state.yaml")
		if err := os.WriteFile(path, []byte("version: 1\nstatus: [oops\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if service.Validate(context.Background()).Valid() {
			t.Error("malformed YAML validated")
		}
	})

	t.Run("unsafe workspace path", func(t *testing.T) {
		_, fresh, _ := initialized(t, role.KeyBackend)
		config, err := fresh.Repository().LoadConfig()
		if err != nil {
			t.Fatal(err)
		}
		config.Workspace.OrchDirectory = "../../escape"
		if err := fresh.Repository().SaveConfig(config); err != nil {
			t.Fatal(err)
		}

		report := fresh.Validate(context.Background())
		if report.Valid() {
			t.Fatal("a traversing workspace path validated")
		}
		if !strings.Contains(report.FirstFailure(), "unsafe") {
			t.Errorf("failure = %q", report.FirstFailure())
		}
	})

	t.Run("execution enabled", func(t *testing.T) {
		_, fresh, _ := initialized(t, role.KeyBackend)
		config, _ := fresh.Repository().LoadConfig()
		config.Execution.AllowTaskExecution = true
		if err := fresh.Repository().SaveConfig(config); err != nil {
			t.Fatal(err)
		}

		if fresh.Validate(context.Background()).Valid() {
			t.Error("an integration claiming task execution validated")
		}
	})
}

func TestStatusSummarisesTheIntegration(t *testing.T) {
	_, service, _ := initialized(t, role.KeyBackend)

	summary, err := service.Status(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if !summary.Initialized || summary.Direction != Direction {
		t.Errorf("summary = %+v", summary)
	}

	if _, err := service.Plan(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Sync(context.Background(), SyncOptions{Approve: true}); err != nil {
		t.Fatal(err)
	}

	summary, err = service.Status(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Status != StatusSynchronized {
		t.Errorf("status = %q, want synchronized", summary.Status)
	}
	if summary.Agents != 1 || summary.Teams != 1 {
		t.Errorf("counts = %d agents, %d teams", summary.Agents, summary.Teams)
	}
}

func TestAdapterMappingMatchesVerifiedOrchAdapters(t *testing.T) {
	for provider, want := range map[agent.Provider]string{
		agent.ProviderClaude: "claude",
		agent.ProviderCodex:  "codex",
		agent.ProviderShell:  "shell",
	} {
		got, ok := AdapterFor(provider)
		if !ok || got != want {
			t.Errorf("AdapterFor(%q) = %q, %v; want %q", provider, got, ok, want)
		}
	}

	// Gemini maps to a name ORCH does not advertise, which is why planning
	// checks the adapter against the backend's own list.
	if _, ok := AdapterFor(agent.ProviderGemini); !ok {
		t.Error("gemini has no mapping at all; it should map and then conflict")
	}
}

func containsCall(calls []string, want string) bool {
	for _, call := range calls {
		if call == want {
			return true
		}
	}
	return false
}

func indexOfPrefix(calls []string, prefix string) int {
	for i, call := range calls {
		if strings.HasPrefix(call, prefix) {
			return i
		}
	}
	return -1
}

func lastIndexOfPrefix(calls []string, prefix string) int {
	last := -1
	for i, call := range calls {
		if strings.HasPrefix(call, prefix) {
			last = i
		}
	}
	return last
}

func names(operations []Operation) string {
	var out []string
	for _, operation := range operations {
		out = append(out, operation.Type+":"+operation.TargetName)
	}
	return strings.Join(out, ",")
}
