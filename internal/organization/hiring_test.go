package organization

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/runtime"
)

func hire(t *testing.T, service *Service, opts HireOptions) HireResult {
	t.Helper()

	result, err := service.Hire(context.Background(), opts)
	if err != nil {
		t.Fatalf("Hire(%+v) error = %v", opts, err)
	}
	return result
}

func TestHireBackendWithCodex(t *testing.T) {
	_, service := initialized(t, allProviders())

	result := hire(t, service, HireOptions{Role: role.KeyBackend, Provider: "codex"})

	hired := result.Agent
	if !strings.HasPrefix(hired.ID, "agt_") {
		t.Errorf("id = %q, want an agt_ prefix", hired.ID)
	}
	if hired.Name != "Backend Engineer" || hired.Slug != "backend-engineer" {
		t.Errorf("name/slug = %q/%q", hired.Name, hired.Slug)
	}
	if hired.Provider != agent.ProviderCodex || hired.Adapter != agent.AdapterCodex {
		t.Errorf("provider/adapter = %q/%q", hired.Provider, hired.Adapter)
	}
	if hired.Department != department.SlugEngineering {
		t.Errorf("department = %q", hired.Department)
	}
	if hired.Status != agent.StatusActive {
		t.Errorf("status = %q, want active", hired.Status)
	}
	// Role defaults are inherited.
	if len(hired.Responsibilities) == 0 || len(hired.Capabilities) == 0 {
		t.Error("role defaults were not inherited")
	}
	if !hired.WorkingRules.RequireTests || !hired.WorkingRules.RequireReview {
		t.Errorf("working rules = %+v, want the organization policy", hired.WorkingRules)
	}
	if hired.WorkingRules.AllowDirectMainChanges {
		t.Error("a new agent may push straight to main")
	}
}

func TestHireReviewerWithClaude(t *testing.T) {
	_, service := initialized(t, allProviders())

	result := hire(t, service, HireOptions{Role: role.KeyReviewer, Provider: "claude"})

	if result.Agent.Provider != agent.ProviderClaude {
		t.Errorf("provider = %q, want claude", result.Agent.Provider)
	}
	if result.Agent.Department != department.SlugQA {
		t.Errorf("department = %q, want the role's default", result.Agent.Department)
	}
}

func TestAutoProviderUsesTheRoleRecommendation(t *testing.T) {
	_, service := initialized(t, allProviders())

	result := hire(t, service, HireOptions{Role: role.KeyBackend, Provider: "auto"})

	// The backend role recommends Codex.
	if result.Agent.Provider != agent.ProviderCodex {
		t.Errorf("provider = %q, want the role recommendation", result.Agent.Provider)
	}
	if result.Agent.Provider == agent.ProviderAuto {
		t.Error("auto was stored on the agent; a concrete provider must be recorded")
	}
}

func TestAutoProviderFallsBackToAnInstalledProvider(t *testing.T) {
	// Only Claude is installed; backend recommends Codex.
	_, service := initialized(t, Availability{agent.ProviderClaude: true})

	result := hire(t, service, HireOptions{Role: role.KeyBackend})

	if result.Agent.Provider != agent.ProviderClaude {
		t.Errorf("provider = %q, want the installed fallback", result.Agent.Provider)
	}
	if len(result.Warnings) == 0 {
		t.Error("the fallback was not explained")
	}
	if result.Agent.Status != agent.StatusActive {
		t.Errorf("status = %q, want active for an installed provider", result.Agent.Status)
	}
}

func TestAutoProviderWithNothingInstalledHiresInactive(t *testing.T) {
	_, service := initialized(t, noProviders())

	result := hire(t, service, HireOptions{Role: role.KeyBackend})

	if result.Agent.Status != agent.StatusInactive {
		t.Errorf("status = %q, want inactive when no provider is installed", result.Agent.Status)
	}
	if result.Agent.Provider != agent.ProviderCodex {
		t.Errorf("provider = %q, want the recommendation recorded for portability", result.Agent.Provider)
	}
	if len(result.Warnings) == 0 || !strings.Contains(strings.Join(result.Warnings, " "), "no AI provider") {
		t.Errorf("warnings = %v, want a clear explanation", result.Warnings)
	}
}

func TestExplicitUnavailableProviderIsRefused(t *testing.T) {
	_, service := initialized(t, Availability{agent.ProviderClaude: true})

	_, err := service.Hire(context.Background(), HireOptions{Role: role.KeyBackend, Provider: "gemini"})

	if !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("error = %v, want ErrProviderUnavailable", err)
	}
	if !strings.Contains(err.Error(), "--allow-unavailable") {
		t.Errorf("error = %v, want it to name the override", err)
	}
}

func TestAllowUnavailableHiresWithAWarning(t *testing.T) {
	_, service := initialized(t, Availability{agent.ProviderClaude: true})

	result := hire(t, service, HireOptions{Role: role.KeyBackend, Provider: "gemini", AllowUnavailable: true})

	if result.Agent.Provider != agent.ProviderGemini {
		t.Errorf("provider = %q, want the explicit choice", result.Agent.Provider)
	}
	if result.Agent.Status != agent.StatusInactive {
		t.Errorf("status = %q, want inactive for an uninstalled provider", result.Agent.Status)
	}
	if len(result.Warnings) == 0 {
		t.Error("no warning explained the unavailable provider")
	}
}

func TestHireRejectsUnknownRoleAndDepartment(t *testing.T) {
	_, service := initialized(t, allProviders())

	if _, err := service.Hire(context.Background(), HireOptions{Role: "wizard"}); !errors.Is(err, role.ErrNotFound) {
		t.Errorf("unknown role error = %v, want role.ErrNotFound", err)
	}
	_, err := service.Hire(context.Background(), HireOptions{Role: role.KeyBackend, Department: "atlantis"})
	if !errors.Is(err, department.ErrNotFound) {
		t.Errorf("unknown department error = %v, want department.ErrNotFound", err)
	}
}

func TestHireRejectsDuplicateSlugs(t *testing.T) {
	_, service := initialized(t, allProviders())
	hire(t, service, HireOptions{Role: role.KeyBackend})

	_, err := service.Hire(context.Background(), HireOptions{Role: role.KeyBackend})

	if !errors.Is(err, ErrDuplicateSlug) {
		t.Fatalf("error = %v, want ErrDuplicateSlug", err)
	}

	// A distinct slug makes a second agent in the same role legitimate.
	second := hire(t, service, HireOptions{Role: role.KeyBackend, Slug: "backend-engineer-2"})
	if second.Agent.Slug != "backend-engineer-2" {
		t.Errorf("slug = %q", second.Agent.Slug)
	}
}

func TestHireAcceptsCustomNameSlugAndExtras(t *testing.T) {
	_, service := initialized(t, allProviders())

	result := hire(t, service, HireOptions{
		Role:             role.KeySecurity,
		Name:             "Application Security Engineer",
		Slug:             "appsec",
		Mission:          "Keep the scanner honest",
		Capabilities:     []string{"fuzzing", "security"}, // "security" duplicates a role default
		Responsibilities: []string{"Run the threat model"},
	})

	hired := result.Agent
	if hired.Name != "Application Security Engineer" || hired.Slug != "appsec" {
		t.Errorf("name/slug = %q/%q", hired.Name, hired.Slug)
	}
	if hired.Mission != "Keep the scanner honest" {
		t.Errorf("mission = %q", hired.Mission)
	}

	// Extras are merged with role defaults, and duplicates collapse.
	if count := countOf(hired.Capabilities, "security"); count != 1 {
		t.Errorf("capability \"security\" appears %d times, want 1", count)
	}
	if !contains(hired.Capabilities, "fuzzing") {
		t.Errorf("capabilities = %v, want the extra merged in", hired.Capabilities)
	}
	if !contains(hired.Responsibilities, "Run the threat model") {
		t.Errorf("responsibilities = %v", hired.Responsibilities)
	}
}

func TestHireEnforcesCapacity(t *testing.T) {
	root := testProject(t)
	service := newTestService(t, root, allProviders())
	if _, err := service.Init(context.Background(), InitOptions{MaxAgents: 1}); err != nil {
		t.Fatal(err)
	}

	hire(t, service, HireOptions{Role: role.KeyBackend})
	_, err := service.Hire(context.Background(), HireOptions{Role: role.KeyReviewer})

	if !errors.Is(err, ErrCapacityReached) {
		t.Fatalf("error = %v, want ErrCapacityReached", err)
	}
	if !strings.Contains(err.Error(), "max_active_agents") {
		t.Errorf("error = %v, want it to name the policy", err)
	}
}

func TestHireWithAManager(t *testing.T) {
	_, service := initialized(t, allProviders())
	cto := hire(t, service, HireOptions{Role: role.KeyCTO})

	result := hire(t, service, HireOptions{Role: role.KeyBackend, ReportsTo: cto.Agent.ID})

	if result.Agent.ReportsTo != cto.Agent.ID {
		t.Errorf("reports to %q, want %q", result.Agent.ReportsTo, cto.Agent.ID)
	}
	if result.Agent.ManagerRole != role.KeyCTO {
		t.Errorf("manager role = %q", result.Agent.ManagerRole)
	}
	if result.Manager == nil || result.Manager.ID != cto.Agent.ID {
		t.Error("the manager was not reported")
	}

	// A manager may also be named by slug.
	bySlug := hire(t, service, HireOptions{Role: role.KeyQA, ReportsTo: cto.Agent.Slug})
	if bySlug.Agent.ReportsTo != cto.Agent.ID {
		t.Errorf("slug reference resolved to %q", bySlug.Agent.ReportsTo)
	}
}

func TestHireRejectsInvalidManagers(t *testing.T) {
	_, service := initialized(t, allProviders())
	backend := hire(t, service, HireOptions{Role: role.KeyBackend})

	t.Run("unknown manager", func(t *testing.T) {
		_, err := service.Hire(context.Background(), HireOptions{Role: role.KeyQA, ReportsTo: "agt_nobody"})
		if !errors.Is(err, ErrAgentNotFound) {
			t.Errorf("error = %v, want ErrAgentNotFound", err)
		}
	})

	t.Run("manager may not manage", func(t *testing.T) {
		// A backend engineer does not manage agents.
		_, err := service.Hire(context.Background(), HireOptions{Role: role.KeyQA, ReportsTo: backend.Agent.ID})
		if !errors.Is(err, ErrManagerNotAllowed) {
			t.Errorf("error = %v, want ErrManagerNotAllowed", err)
		}
	})

	t.Run("role forbids this manager", func(t *testing.T) {
		// The CTO reports to the founder only.
		cto := hire(t, service, HireOptions{Role: role.KeyCTO})
		_, err := service.Hire(context.Background(), HireOptions{
			Role: role.KeyCTO, Slug: "second-cto", ReportsTo: cto.Agent.ID,
		})
		if !errors.Is(err, ErrManagerNotAllowed) {
			t.Errorf("error = %v, want ErrManagerNotAllowed", err)
		}
	})

	t.Run("inactive manager", func(t *testing.T) {
		inactive := hire(t, service, HireOptions{
			Role: role.KeyEngineeringManager, Slug: "sleeping-manager", Inactive: true,
		})
		_, err := service.Hire(context.Background(), HireOptions{
			Role: role.KeyFrontend, ReportsTo: inactive.Agent.ID,
		})
		if err == nil {
			t.Error("an inactive agent was accepted as a manager")
		}
	})
}

func TestHireRecordsMemory(t *testing.T) {
	root, service := initialized(t, allProviders())
	hire(t, service, HireOptions{Role: role.KeyBackend, Provider: "codex"})

	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := rt.Memory.LoadAll()
	if err != nil {
		t.Fatal(err)
	}

	var found bool
	for _, entry := range entries["fact"] {
		if strings.Contains(entry.Title, "Backend Engineer assigned to Codex") {
			found = true
		}
	}
	if !found {
		t.Errorf("the hire was not recorded in memory: %+v", entries["fact"])
	}
}

func TestSelfReportingAndCyclesAreImpossible(t *testing.T) {
	_, service := initialized(t, allProviders())

	cto := hire(t, service, HireOptions{Role: role.KeyCTO})
	manager := hire(t, service, HireOptions{Role: role.KeyEngineeringManager, ReportsTo: cto.Agent.ID})

	// Pointing the CTO at its own report closes a loop.
	ctoID := cto.Agent.ID
	managerID := manager.Agent.ID
	_, err := service.Update(context.Background(), ctoID, UpdateOptions{ReportsTo: &managerID})

	if err == nil {
		t.Fatal("a reporting cycle was accepted")
	}
	if !errors.Is(err, agent.ErrReportingCycle) && !errors.Is(err, ErrManagerNotAllowed) {
		t.Errorf("error = %v, want a cycle or relationship refusal", err)
	}

	// An agent can never report to itself.
	if _, err := service.Update(context.Background(), managerID, UpdateOptions{ReportsTo: &managerID}); err == nil {
		t.Error("self-reporting was accepted")
	}
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func countOf(values []string, want string) int {
	var n int
	for _, value := range values {
		if value == want {
			n++
		}
	}
	return n
}
