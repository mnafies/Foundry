package organization

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/storage"
)

func ptr(value string) *string { return &value }

func TestUpdateChangesOnlyWhatWasAsked(t *testing.T) {
	_, service := initialized(t, allProviders())
	before := hire(t, service, HireOptions{Role: role.KeyBackend, Provider: "codex"}).Agent

	result, err := service.Update(context.Background(), before.Slug, UpdateOptions{
		Provider: ptr("claude"),
		Mission:  ptr("Own the ingestion pipeline"),
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	after := result.Agent
	if after.Provider != agent.ProviderClaude || after.Adapter != agent.AdapterClaude {
		t.Errorf("provider/adapter = %q/%q", after.Provider, after.Adapter)
	}
	if after.Mission != "Own the ingestion pipeline" {
		t.Errorf("mission = %q", after.Mission)
	}
	// Everything untouched stays as it was.
	if after.ID != before.ID || !after.CreatedAt.Equal(before.CreatedAt) {
		t.Error("identity or creation time changed")
	}
	if after.Name != before.Name || after.Slug != before.Slug || after.Role != before.Role {
		t.Error("an unrelated field changed")
	}
	if !after.UpdatedAt.After(before.UpdatedAt) && !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Error("updated_at moved backwards")
	}
}

func TestUpdateManagerDepartmentAndLists(t *testing.T) {
	_, service := initialized(t, allProviders())
	cto := hire(t, service, HireOptions{Role: role.KeyCTO}).Agent
	engineer := hire(t, service, HireOptions{Role: role.KeyBackend}).Agent

	result, err := service.Update(context.Background(), engineer.ID, UpdateOptions{
		ReportsTo:              ptr(cto.ID),
		Department:             ptr(department.SlugDevOps),
		AddCapabilities:        []string{"profiling"},
		RemoveCapabilities:     []string{"debugging"},
		AddResponsibilities:    []string{"Own the deployment path"},
		RemoveResponsibilities: []string{"Add deterministic tests"},
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	after := result.Agent
	if after.ReportsTo != cto.ID || after.ManagerRole != role.KeyCTO {
		t.Errorf("manager = %q/%q", after.ReportsTo, after.ManagerRole)
	}
	if after.Department != department.SlugDevOps {
		t.Errorf("department = %q", after.Department)
	}
	if !contains(after.Capabilities, "profiling") || contains(after.Capabilities, "debugging") {
		t.Errorf("capabilities = %v", after.Capabilities)
	}
	if !contains(after.Responsibilities, "Own the deployment path") || contains(after.Responsibilities, "Add deterministic tests") {
		t.Errorf("responsibilities = %v", after.Responsibilities)
	}

	// Clearing the manager returns the agent to the founder.
	cleared, err := service.Update(context.Background(), engineer.ID, UpdateOptions{ClearManager: true})
	if err != nil {
		t.Fatalf("clearing the manager: %v", err)
	}
	if cleared.Agent.ReportsTo != "" {
		t.Errorf("reports_to = %q, want empty", cleared.Agent.ReportsTo)
	}
}

func TestUpdateRejectsInvalidChanges(t *testing.T) {
	_, service := initialized(t, allProviders())
	first := hire(t, service, HireOptions{Role: role.KeyBackend}).Agent
	second := hire(t, service, HireOptions{Role: role.KeyReviewer}).Agent

	t.Run("duplicate slug", func(t *testing.T) {
		_, err := service.Update(context.Background(), second.ID, UpdateOptions{Slug: ptr(first.Slug)})
		if !errors.Is(err, ErrDuplicateSlug) {
			t.Errorf("error = %v, want ErrDuplicateSlug", err)
		}
	})

	t.Run("unknown provider", func(t *testing.T) {
		_, err := service.Update(context.Background(), first.ID, UpdateOptions{Provider: ptr("hal9000")})
		if !errors.Is(err, agent.ErrUnsupportedProvider) {
			t.Errorf("error = %v, want ErrUnsupportedProvider", err)
		}
	})

	t.Run("unknown department", func(t *testing.T) {
		_, err := service.Update(context.Background(), first.ID, UpdateOptions{Department: ptr("atlantis")})
		if !errors.Is(err, department.ErrNotFound) {
			t.Errorf("error = %v, want department.ErrNotFound", err)
		}
	})

	t.Run("unknown status", func(t *testing.T) {
		_, err := service.Update(context.Background(), first.ID, UpdateOptions{Status: ptr("retired")})
		if err == nil {
			t.Error("an unknown status was accepted")
		}
	})

	t.Run("unknown agent", func(t *testing.T) {
		_, err := service.Update(context.Background(), "agt_nobody", UpdateOptions{Mission: ptr("x")})
		if !errors.Is(err, ErrAgentNotFound) {
			t.Errorf("error = %v, want ErrAgentNotFound", err)
		}
	})
}

// Termination is terminal: an agent's history is preserved rather than reused.
func TestTerminatedAgentsCannotBeRevived(t *testing.T) {
	_, service := initialized(t, allProviders())
	hired := hire(t, service, HireOptions{Role: role.KeyBackend}).Agent

	if _, err := service.Terminate(context.Background(), hired.ID, TerminateOptions{Reason: "scope changed"}); err != nil {
		t.Fatalf("Terminate() error = %v", err)
	}

	_, err := service.Update(context.Background(), hired.ID, UpdateOptions{Status: ptr("active")})
	if !errors.Is(err, agent.ErrInvalidTransition) {
		t.Errorf("error = %v, want ErrInvalidTransition", err)
	}
}

func TestTerminatePreservesTheAgentFile(t *testing.T) {
	root, service := initialized(t, allProviders())
	hired := hire(t, service, HireOptions{Role: role.KeyBackend}).Agent

	result, err := service.Terminate(context.Background(), hired.Slug, TerminateOptions{Reason: "role no longer needed"})
	if err != nil {
		t.Fatalf("Terminate() error = %v", err)
	}

	if result.Agent.Status != agent.StatusTerminated {
		t.Errorf("status = %q, want terminated", result.Agent.Status)
	}

	// The file is still on disk, holding the terminated record.
	entries, err := os.ReadDir(filepath.Join(root, ".foundry", "organization", "agents"))
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), hired.ID) {
			found = true
		}
	}
	if !found {
		t.Error("the agent file was deleted; history must be preserved")
	}

	// Terminated agents free their capacity and their slug.
	snapshot, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.ActiveAgents()) != 0 {
		t.Error("a terminated agent still counts as active capacity")
	}
	if _, err := service.Hire(context.Background(), HireOptions{Role: role.KeyBackend}); err != nil {
		t.Errorf("re-hiring into the freed slug failed: %v", err)
	}
}

func TestTerminateRecordsTheReason(t *testing.T) {
	root, service := initialized(t, allProviders())
	hired := hire(t, service, HireOptions{Role: role.KeyQA}).Agent

	if _, err := service.Terminate(context.Background(), hired.ID, TerminateOptions{
		Reason: "coverage moved to the reviewer",
	}); err != nil {
		t.Fatal(err)
	}

	found := memoryContains(t, root, "fact", "coverage moved to the reviewer")
	if !found {
		t.Error("the termination reason was not recorded in memory")
	}
}

func TestTerminateRefusesAManagerWithActiveReports(t *testing.T) {
	_, service := initialized(t, allProviders())
	cto := hire(t, service, HireOptions{Role: role.KeyCTO}).Agent
	hire(t, service, HireOptions{Role: role.KeyBackend, ReportsTo: cto.ID})

	_, err := service.Terminate(context.Background(), cto.ID, TerminateOptions{})

	if !errors.Is(err, ErrActiveReports) {
		t.Fatalf("error = %v, want ErrActiveReports", err)
	}
	if !strings.Contains(err.Error(), "--reassign-to") {
		t.Errorf("error = %v, want it to name the fix", err)
	}
}

func TestTerminateReassignsReports(t *testing.T) {
	_, service := initialized(t, allProviders())
	cto := hire(t, service, HireOptions{Role: role.KeyCTO}).Agent
	manager := hire(t, service, HireOptions{Role: role.KeyEngineeringManager, ReportsTo: cto.ID}).Agent
	engineer := hire(t, service, HireOptions{Role: role.KeyBackend, ReportsTo: manager.ID}).Agent

	result, err := service.Terminate(context.Background(), manager.ID, TerminateOptions{
		Reason:     "flattening the structure",
		ReassignTo: cto.ID,
	})
	if err != nil {
		t.Fatalf("Terminate() error = %v", err)
	}

	if len(result.Reassigned) != 1 || result.Reassigned[0].ID != engineer.ID {
		t.Fatalf("reassigned = %+v", result.Reassigned)
	}
	if result.Reassigned[0].ReportsTo != cto.ID {
		t.Errorf("report now reports to %q, want the CTO", result.Reassigned[0].ReportsTo)
	}

	// The organization is still coherent afterwards.
	if report := service.Validate(context.Background()); !report.Valid() {
		t.Errorf("organization invalid after reassignment: %s", report.FirstFailure())
	}
}

func TestTerminateRejectsInvalidReassignment(t *testing.T) {
	_, service := initialized(t, allProviders())
	cto := hire(t, service, HireOptions{Role: role.KeyCTO}).Agent
	hire(t, service, HireOptions{Role: role.KeyBackend, ReportsTo: cto.ID})

	t.Run("to itself", func(t *testing.T) {
		_, err := service.Terminate(context.Background(), cto.ID, TerminateOptions{ReassignTo: cto.ID})
		if !errors.Is(err, ErrManagerNotAllowed) {
			t.Errorf("error = %v, want ErrManagerNotAllowed", err)
		}
	})

	t.Run("to a terminated agent", func(t *testing.T) {
		gone := hire(t, service, HireOptions{Role: role.KeyArchitect}).Agent
		if _, err := service.Terminate(context.Background(), gone.ID, TerminateOptions{}); err != nil {
			t.Fatal(err)
		}
		_, err := service.Terminate(context.Background(), cto.ID, TerminateOptions{ReassignTo: gone.ID})
		if !errors.Is(err, ErrManagerNotAllowed) {
			t.Errorf("error = %v, want ErrManagerNotAllowed", err)
		}
	})
}

func TestTerminateClearsLeadership(t *testing.T) {
	_, service := initialized(t, allProviders())
	cto := hire(t, service, HireOptions{Role: role.KeyCTO}).Agent

	snapshot, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Organization.Leadership.CTOAgentID != cto.ID {
		t.Fatalf("leadership = %q, want the CTO", snapshot.Organization.Leadership.CTOAgentID)
	}

	if _, err := service.Terminate(context.Background(), cto.ID, TerminateOptions{Reason: "restructure"}); err != nil {
		t.Fatal(err)
	}

	snapshot, err = service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Organization.Leadership.CTOAgentID != "" {
		t.Errorf("leadership still points at a terminated agent: %q", snapshot.Organization.Leadership.CTOAgentID)
	}
	if report := service.Validate(context.Background()); !report.Valid() {
		t.Errorf("organization invalid after leadership change: %s", report.FirstFailure())
	}
}

func TestShowResolvesByIDAndSlug(t *testing.T) {
	_, service := initialized(t, allProviders())
	cto := hire(t, service, HireOptions{Role: role.KeyCTO}).Agent
	engineer := hire(t, service, HireOptions{Role: role.KeyBackend, ReportsTo: cto.ID}).Agent

	byID, err := service.Show(engineer.ID)
	if err != nil {
		t.Fatalf("Show(id) error = %v", err)
	}
	bySlug, err := service.Show(engineer.Slug)
	if err != nil {
		t.Fatalf("Show(slug) error = %v", err)
	}
	if byID.Agent.ID != bySlug.Agent.ID {
		t.Error("id and slug resolved to different agents")
	}
	if byID.Manager == nil || byID.Manager.ID != cto.ID {
		t.Error("the manager was not resolved")
	}
	if byID.DepartmentName != "Engineering" || byID.RoleName != "Backend Engineer" {
		t.Errorf("display names = %q/%q", byID.DepartmentName, byID.RoleName)
	}

	// The manager's own view lists its reports.
	manager, err := service.Show(cto.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(manager.DirectReports) != 1 || manager.DirectReports[0].ID != engineer.ID {
		t.Errorf("direct reports = %+v", manager.DirectReports)
	}

	if _, err := service.Show("agt_nobody"); !errors.Is(err, ErrAgentNotFound) {
		t.Errorf("unknown agent error = %v", err)
	}
}

func TestListIsDeterministicAndFilterable(t *testing.T) {
	_, service := initialized(t, allProviders())
	hire(t, service, HireOptions{Role: role.KeyReviewer, Provider: "claude"})
	hire(t, service, HireOptions{Role: role.KeyBackend, Provider: "codex"})
	inactive := hire(t, service, HireOptions{Role: role.KeyQA, Provider: "gemini", Inactive: true}).Agent

	all, err := service.List(Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("listed %d agents, want 3", len(all))
	}
	// Active agents come first.
	if !all[0].Counts() || all[len(all)-1].ID != inactive.ID {
		t.Errorf("ordering = %v", names(all))
	}

	// The same call twice gives the same order.
	again, err := service.List(Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names(all), ",") != strings.Join(names(again), ",") {
		t.Error("list ordering is not deterministic")
	}

	filters := map[string]Filter{
		"role": {Role: role.KeyBackend},
		// Engineering holds only the backend engineer; Quality Assurance is
		// home to both the reviewer and the QA role.
		"department": {Department: department.SlugEngineering},
		"provider":   {Provider: "claude"},
		"status":     {Status: "inactive"},
	}
	for name, filter := range filters {
		t.Run(name, func(t *testing.T) {
			got, err := service.List(filter)
			if err != nil {
				t.Fatalf("List(%+v) error = %v", filter, err)
			}
			if len(got) != 1 {
				t.Errorf("List(%+v) returned %d agents, want 1", filter, len(got))
			}
		})
	}

	if _, err := service.List(Filter{Provider: "hal9000"}); err == nil {
		t.Error("an unknown provider filter was accepted")
	}
}

// memoryContains reports whether a memory category holds an entry mentioning
// the given text.
func memoryContains(t *testing.T, root, category, text string) bool {
	t.Helper()

	path := filepath.Join(root, ".foundry", "memory", category+"s.yaml")
	content, err := storage.ReadText(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return strings.Contains(content, text)
}

func names(agents []agent.Agent) []string {
	out := make([]string, 0, len(agents))
	for _, a := range agents {
		out = append(out, a.Name)
	}
	return out
}
