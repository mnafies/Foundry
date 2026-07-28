package organization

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
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

var testTime = time.Date(2026, 7, 28, 9, 0, 0, 0, time.UTC)

// fakeHost is a machine with no tools at all unless a test says otherwise, so
// nothing here depends on the developer having Claude, Codex or Gemini.
type fakeHost struct{}

func (fakeHost) LookPath(string) (string, error) { return "", errors.New("not found") }
func (fakeHost) Output(context.Context, string, ...string) (string, error) {
	return "", errors.New("not found")
}

// allProviders is a machine with every AI provider installed.
func allProviders() Availability {
	return Availability{agent.ProviderClaude: true, agent.ProviderCodex: true, agent.ProviderGemini: true}
}

// noProviders is a machine with none.
func noProviders() Availability { return Availability{} }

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
		Clock: clock.Fixed(testTime),
		IDs:   id.Sequence(),
		Exec:  fakeHost{},
	}); err != nil {
		t.Fatal(err)
	}
	return resolved
}

// newTestService builds a service over a project with a controllable host.
func newTestService(t *testing.T, root string, available Availability) *Service {
	t.Helper()
	return NewService(root, Options{
		Clock:        clock.Fixed(testTime),
		IDs:          id.Sequence(),
		Exec:         fakeHost{},
		Availability: available,
	})
}

// initialized returns a project with a founded organization.
func initialized(t *testing.T, available Availability) (string, *Service) {
	t.Helper()

	root := testProject(t)
	service := newTestService(t, root, available)
	if _, err := service.Init(context.Background(), InitOptions{}); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	return root, service
}

func TestInitCreatesTheOrganizationStructure(t *testing.T) {
	root := testProject(t)
	service := newTestService(t, root, allProviders())

	result, err := service.Init(context.Background(), InitOptions{})
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	for _, rel := range []string{
		"organization.yaml", "roles.yaml", "departments.yaml", filepath.Join("agents", ".gitkeep"),
	} {
		if _, err := os.Stat(filepath.Join(root, ".foundry", "organization", rel)); err != nil {
			t.Errorf("missing %s", rel)
		}
	}
	if got := result.Count(ActionCreated); got != 4 {
		t.Errorf("created %d resources, want 4", got)
	}
	if result.CTO != nil {
		t.Error("init hired a CTO without --with-cto")
	}

	meta := result.Organization.Organization
	if !strings.HasPrefix(meta.ID, "org_") {
		t.Errorf("organization id = %q, want an org_ prefix", meta.ID)
	}
	if !meta.CreatedAt.Equal(testTime) {
		t.Errorf("CreatedAt = %v, want the injected clock value", meta.CreatedAt)
	}
	if result.Organization.Policies.MaxActiveAgents != DefaultMaxAgents {
		t.Errorf("max agents = %d, want %d", result.Organization.Policies.MaxActiveAgents, DefaultMaxAgents)
	}
	if result.Organization.Leadership.Founder != FounderHuman {
		t.Errorf("founder = %q", result.Organization.Leadership.Founder)
	}
}

func TestInitRequiresARuntime(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := newTestService(t, root, allProviders()).Init(context.Background(), InitOptions{})

	if !errors.Is(err, runtime.ErrNotInitialized) {
		t.Errorf("Init() error = %v, want the runtime to be required", err)
	}
}

func TestInitIsIdempotentAndPreservesIdentity(t *testing.T) {
	root, service := initialized(t, allProviders())

	first, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}

	second := newTestService(t, root, allProviders())
	result, err := second.Init(context.Background(), InitOptions{})
	if err != nil {
		t.Fatalf("second Init() error = %v", err)
	}

	if got := result.Count(ActionPreserved); got != len(result.Resources) {
		t.Errorf("preserved %d of %d resources, want all", got, len(result.Resources))
	}
	if result.Organization.Organization.ID != first.Organization.Organization.ID {
		t.Errorf("organization id changed: %q → %q",
			first.Organization.Organization.ID, result.Organization.Organization.ID)
	}
	if !result.Organization.Organization.CreatedAt.Equal(first.Organization.Organization.CreatedAt) {
		t.Error("founding date changed on re-initialization")
	}
}

func TestInitPreservesEditsAndForceBacksThemUp(t *testing.T) {
	root, service := initialized(t, allProviders())
	rolesPath := filepath.Join(root, ".foundry", "organization", "roles.yaml")

	// A valid but deliberately different catalog: init validates what it
	// leaves behind, so an edit must still be a working organization.
	edited := "version: 1\nroles:\n    - key: custom\n      name: Custom\n      department: engineering\n      responsibilities:\n        - Do the custom thing\n"
	if err := storage.WriteText(rolesPath, edited); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Init(context.Background(), InitOptions{}); err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	content, err := storage.ReadText(rolesPath)
	if err != nil {
		t.Fatal(err)
	}
	if content != edited {
		t.Error("an edited roles.yaml was overwritten without --force")
	}

	forced := newTestService(t, root, allProviders())
	result, err := forced.Init(context.Background(), InitOptions{Force: true})
	if err != nil {
		t.Fatalf("forced Init() error = %v", err)
	}
	if result.Count(ActionReplaced) == 0 || result.BackupDir == "" {
		t.Fatalf("force did not replace and back up: %+v", result)
	}

	backup := filepath.Join(root, result.BackupDir, "roles.yaml")
	restored, err := storage.ReadText(backup)
	if err != nil {
		t.Fatalf("no backup at %s: %v", backup, err)
	}
	if restored != edited {
		t.Errorf("backup = %q, want the replaced content", restored)
	}
}

func TestInitAppliesCustomOptions(t *testing.T) {
	root := testProject(t)
	service := newTestService(t, root, allProviders())

	result, err := service.Init(context.Background(), InitOptions{
		Name:            "SecureLens AI Engineering",
		Mission:         "Ship the scanner",
		DefaultProvider: "claude",
		MaxAgents:       5,
	})
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	if result.Organization.Organization.Name != "SecureLens AI Engineering" {
		t.Errorf("name = %q", result.Organization.Organization.Name)
	}
	if result.Organization.Policies.DefaultProvider != agent.ProviderClaude {
		t.Errorf("default provider = %q", result.Organization.Policies.DefaultProvider)
	}
	if result.Organization.Policies.MaxActiveAgents != 5 {
		t.Errorf("max agents = %d, want 5", result.Organization.Policies.MaxActiveAgents)
	}
}

func TestInitRejectsInvalidPolicies(t *testing.T) {
	root := testProject(t)

	for name, opts := range map[string]InitOptions{
		"unknown provider": {DefaultProvider: "hal9000"},
		"zero agents":      {MaxAgents: -1},
		"beyond hard cap":  {MaxAgents: agent.MaxActiveAgentsHardCap + 1},
	} {
		t.Run(name, func(t *testing.T) {
			service := newTestService(t, root, allProviders())
			if _, err := service.Init(context.Background(), opts); err == nil {
				t.Errorf("Init(%+v) = nil error, want a refusal", opts)
			}
		})
	}
}

func TestInitLinksTheProject(t *testing.T) {
	root, service := initialized(t, allProviders())

	snapshot, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if snapshot.Organization.Organization.ProjectID != rt.Project.ID {
		t.Errorf("organization project id = %q, want %q",
			snapshot.Organization.Organization.ProjectID, rt.Project.ID)
	}
}

func TestInitWithCTOHiresOne(t *testing.T) {
	root := testProject(t)
	service := newTestService(t, root, allProviders())

	result, err := service.Init(context.Background(), InitOptions{WithCTO: true, CTOProvider: "claude"})
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}

	if result.CTO == nil {
		t.Fatal("no CTO was hired with --with-cto")
	}
	if result.CTO.Role != role.KeyCTO || result.CTO.Provider != agent.ProviderClaude {
		t.Errorf("CTO = %+v", result.CTO)
	}

	snapshot, err := service.Load()
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Organization.Leadership.CTOAgentID != result.CTO.ID {
		t.Error("leadership does not record the hired CTO")
	}
}

func TestInitRecordsMemory(t *testing.T) {
	root, _ := initialized(t, allProviders())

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
		if strings.Contains(entry.Title, "organization initialized") {
			found = true
		}
	}
	if !found {
		t.Error("initialization was not recorded in memory")
	}
}

func TestInitUpdatesTheManagedContextSection(t *testing.T) {
	root, _ := initialized(t, allProviders())

	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	context, err := storage.ReadText(rt.Paths.Context)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(context, contextBegin) || !strings.Contains(context, contextEnd) {
		t.Errorf("context has no managed organization block:\n%s", context)
	}
	// The human's original content survives.
	if !strings.Contains(context, "# Current Context") {
		t.Error("the operator's context document was destroyed")
	}
}

func TestApplyContextSectionPreservesHumanContent(t *testing.T) {
	document := "# Current Context\n\n## Blockers\n\nNone.\n"

	first := ApplyContextSection(document, "<!-- foundry:organization:begin -->\nA\n<!-- foundry:organization:end -->")
	if !strings.Contains(first, "## Blockers") {
		t.Fatal("human content was lost")
	}

	second := ApplyContextSection(first, "<!-- foundry:organization:begin -->\nB\n<!-- foundry:organization:end -->")
	if strings.Contains(second, "\nA\n") {
		t.Error("the managed block was not replaced")
	}
	if !strings.Contains(second, "## Blockers") || strings.Count(second, contextBegin) != 1 {
		t.Errorf("second application damaged the document:\n%s", second)
	}
}
