package organization

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/storage"
)

// checkFor finds a named check in a validation report.
func checkFor(t *testing.T, report ValidationReport, name string) Check {
	t.Helper()
	for _, check := range report.Checks {
		if check.Name == name {
			return check
		}
	}
	t.Fatalf("no check named %q in %+v", name, report.Checks)
	return Check{}
}

// writeRaw replaces an organization file with arbitrary content.
func writeRaw(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, ".foundry", "organization", rel)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFreshOrganizationValidates(t *testing.T) {
	_, service := initialized(t, allProviders())

	report := service.Validate(context.Background())

	if !report.Valid() {
		t.Fatalf("fresh organization invalid: %+v", report.Failures())
	}
	for _, name := range []string{
		checkMetadata, checkRoles, checkDeps, checkAgents, checkProviders, checkHierarchy, checkCapacity, checkLeaders,
	} {
		if !checkFor(t, report, name).OK {
			t.Errorf("check %q did not pass", name)
		}
	}
	if got := checkFor(t, report, checkRoles).Detail; got != "13 roles" {
		t.Errorf("role catalog detail = %q, want 13 roles", got)
	}
	if got := checkFor(t, report, checkDeps).Detail; got != "8 departments" {
		t.Errorf("departments detail = %q, want 8 departments", got)
	}
}

func TestValidateDetectsMissingAndMalformedFiles(t *testing.T) {
	t.Run("missing metadata", func(t *testing.T) {
		root, service := initialized(t, allProviders())
		if err := os.Remove(filepath.Join(root, ".foundry", "organization", "organization.yaml")); err != nil {
			t.Fatal(err)
		}

		report := service.Validate(context.Background())

		if report.Valid() {
			t.Fatal("a missing organization.yaml validated")
		}
		if detail := checkFor(t, report, checkMetadata).Detail; !strings.Contains(detail, "not initialized") {
			t.Errorf("detail = %q", detail)
		}
	})

	t.Run("malformed yaml", func(t *testing.T) {
		root, service := initialized(t, allProviders())
		writeRaw(t, root, "departments.yaml", "version: 1\ndepartments: [oops\n")

		report := service.Validate(context.Background())

		if report.Valid() {
			t.Fatal("malformed YAML validated")
		}
		// Malformed data is a finding, never a panic.
		if detail := checkFor(t, report, checkMetadata).Detail; detail != "malformed YAML" {
			t.Errorf("detail = %q, want \"malformed YAML\"", detail)
		}
	})

	t.Run("unsupported schema", func(t *testing.T) {
		root, service := initialized(t, allProviders())
		content, err := storage.ReadText(filepath.Join(root, ".foundry", "organization", "organization.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		writeRaw(t, root, "organization.yaml", strings.Replace(content, "version: 1", "version: 99", 1))

		report := service.Validate(context.Background())

		if report.Valid() {
			t.Fatal("an unsupported schema version validated")
		}
		if detail := checkFor(t, report, checkMetadata).Detail; !strings.Contains(detail, "unsupported schema version 99") {
			t.Errorf("detail = %q", detail)
		}
	})
}

func TestValidateDetectsProjectMismatch(t *testing.T) {
	root, service := initialized(t, allProviders())

	var file File
	path := filepath.Join(root, ".foundry", "organization", "organization.yaml")
	if err := storage.ReadYAML(path, &file); err != nil {
		t.Fatal(err)
	}
	file.Organization.ProjectID = "prj_someone_elses_project"
	if err := storage.WriteYAML(path, file); err != nil {
		t.Fatal(err)
	}

	report := service.Validate(context.Background())

	if report.Valid() {
		t.Fatal("an organization belonging to another project validated")
	}
	if detail := checkFor(t, report, checkMetadata).Detail; !strings.Contains(detail, "does not match") {
		t.Errorf("detail = %q", detail)
	}
}

func TestValidateDetectsBrokenAgentData(t *testing.T) {
	tests := map[string]struct {
		mutate func(t *testing.T, root string, service *Service)
		check  string
		want   string
	}{
		"unknown role": {
			mutate: func(t *testing.T, root string, service *Service) {
				hired := hire(t, service, HireOptions{Role: role.KeyBackend}).Agent
				rewriteAgent(t, root, hired.ID, "role: backend", "role: wizard")
			},
			check: checkAgents,
			want:  "unknown role",
		},
		"unknown provider": {
			mutate: func(t *testing.T, root string, service *Service) {
				hired := hire(t, service, HireOptions{Role: role.KeyBackend, Provider: "codex"}).Agent
				rewriteAgent(t, root, hired.ID, "provider: codex", "provider: hal9000")
			},
			check: checkProviders,
			want:  "unsupported provider",
		},
		"missing manager": {
			mutate: func(t *testing.T, root string, service *Service) {
				hired := hire(t, service, HireOptions{Role: role.KeyBackend}).Agent
				rewriteAgent(t, root, hired.ID, `reports_to: ""`, `reports_to: agt_ghost`)
			},
			check: checkHierarchy,
			want:  "unknown agent",
		},
		"capacity exceeded": {
			mutate: func(t *testing.T, root string, service *Service) {
				hire(t, service, HireOptions{Role: role.KeyBackend})
				hire(t, service, HireOptions{Role: role.KeyReviewer})

				path := filepath.Join(root, ".foundry", "organization", "organization.yaml")
				var file File
				if err := storage.ReadYAML(path, &file); err != nil {
					t.Fatal(err)
				}
				file.Policies.MaxActiveAgents = 1
				if err := storage.WriteYAML(path, file); err != nil {
					t.Fatal(err)
				}
			},
			check: checkCapacity,
			want:  "exceed the limit",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			root, service := initialized(t, allProviders())
			test.mutate(t, root, service)

			report := service.Validate(context.Background())

			if report.Valid() {
				t.Fatalf("%s validated", name)
			}
			if detail := checkFor(t, report, test.check).Detail; !strings.Contains(detail, test.want) {
				t.Errorf("%s detail = %q, want it to mention %q", test.check, detail, test.want)
			}
		})
	}
}

// A cycle written directly into the files must be caught, not followed.
func TestValidateDetectsReportingCycle(t *testing.T) {
	root, service := initialized(t, allProviders())
	cto := hire(t, service, HireOptions{Role: role.KeyCTO}).Agent
	manager := hire(t, service, HireOptions{Role: role.KeyEngineeringManager, ReportsTo: cto.ID}).Agent

	// Hand-edit the CTO to report to its own report.
	rewriteAgent(t, root, cto.ID, `reports_to: ""`, "reports_to: "+manager.ID)

	report := service.Validate(context.Background())

	if report.Valid() {
		t.Fatal("a reporting cycle validated")
	}
	detail := checkFor(t, report, checkHierarchy).Detail
	if !strings.Contains(detail, "cycle detected") && !strings.Contains(detail, "may not report") {
		t.Errorf("hierarchy detail = %q", detail)
	}
}

func TestValidateDetectsDuplicateActiveSlugs(t *testing.T) {
	root, service := initialized(t, allProviders())
	first := hire(t, service, HireOptions{Role: role.KeyBackend}).Agent
	second := hire(t, service, HireOptions{Role: role.KeyReviewer}).Agent

	rewriteAgent(t, root, second.ID, "slug: "+second.Slug, "slug: "+first.Slug)

	report := service.Validate(context.Background())

	if report.Valid() {
		t.Fatal("duplicate active slugs validated")
	}
	if detail := checkFor(t, report, checkAgents).Detail; !strings.Contains(detail, "duplicate active agent slug") {
		t.Errorf("detail = %q", detail)
	}
}

// An agent file must not be a symlink pointing outside the organization.
func TestLoadRefusesSymlinkedAgentFiles(t *testing.T) {
	root, service := initialized(t, allProviders())

	outside := filepath.Join(t.TempDir(), "elsewhere.yaml")
	if err := os.WriteFile(outside, []byte("version: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, ".foundry", "organization", "agents", "agt_link.yaml")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if _, err := service.Load(); err == nil {
		t.Error("a symlinked agent file was followed")
	}

	if report := service.Validate(context.Background()); report.Valid() {
		t.Error("a symlinked agent file validated")
	}
}

func TestAgentFileNameIsSafe(t *testing.T) {
	tests := map[string]string{
		"agt_123":        "agt_123_backend.yaml",
		"../escape":      "escape_backend.yaml",
		"agt/../../root": "agtroot_backend.yaml",
	}

	for id, want := range tests {
		if got := AgentFileName(id, "backend"); got != want {
			t.Errorf("AgentFileName(%q) = %q, want %q", id, got, want)
		}
	}

	// Anything that sanitises to nothing has no file name at all.
	if got := AgentFileName("../..", "///"); got != "" {
		t.Errorf("AgentFileName(unsafe) = %q, want empty", got)
	}
}

// rewriteAgent edits an agent's YAML file directly, simulating a hand edit.
func rewriteAgent(t *testing.T, root, id, from, to string) {
	t.Helper()

	dir := filepath.Join(root, ".foundry", "organization", "agents")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), id) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		content, err := storage.ReadText(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(content, from) {
			t.Fatalf("agent file does not contain %q:\n%s", from, content)
		}
		if err := storage.WriteText(path, strings.Replace(content, from, to, 1)); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("no agent file for %s", id)
}
