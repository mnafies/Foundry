package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// orgProject gives a test a repository with a Foundry runtime, as the working
// directory.
func orgProject(t *testing.T) string {
	t.Helper()

	root := inRepo(t)
	if out, err := execute(t, "runtime", "init"); err != nil {
		t.Fatalf("runtime init error = %v\n%s", err, out)
	}
	return root
}

// orgInitialized also founds the organization.
func orgInitialized(t *testing.T) string {
	t.Helper()

	root := orgProject(t)
	if out, err := execute(t, "org", "init"); err != nil {
		t.Fatalf("org init error = %v\n%s", err, out)
	}
	return root
}

func TestOrgCommandHierarchyIsWired(t *testing.T) {
	out, err := execute(t, "org", "--help")
	if err != nil {
		t.Fatalf("org --help error = %v", err)
	}

	for _, sub := range []string{"init", "hire", "list", "chart", "show", "update", "fire", "validate"} {
		if !strings.Contains(out, sub) {
			t.Errorf("org help is missing %q\n%s", sub, out)
		}
	}

	root, err := execute(t, "--help")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(root, "Manage the project AI organization") {
		t.Errorf("root help does not describe org:\n%s", root)
	}
}

func TestOrgInitCreatesTheOrganization(t *testing.T) {
	root := orgProject(t)

	out, err := execute(t, "org", "init")
	if err != nil {
		t.Fatalf("org init error = %v\n%s", err, out)
	}

	for _, want := range []string{"AI Organization", "Organization Ready", "Default Provider", "Maximum Agents"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n%s", want, out)
		}
	}
	for _, rel := range []string{"organization.yaml", "roles.yaml", "departments.yaml", "agents/.gitkeep"} {
		if _, err := os.Stat(filepath.Join(root, ".foundry", "organization", rel)); err != nil {
			t.Errorf("missing %s", rel)
		}
	}
}

func TestOrgCommandsRequireAnOrganization(t *testing.T) {
	orgProject(t)

	for _, args := range [][]string{
		{"org", "list"},
		{"org", "chart"},
		{"org", "validate"},
		{"org", "hire", "backend"},
		{"org", "show", "anyone"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			if _, err := execute(t, args...); err == nil {
				t.Errorf("%v succeeded without an organization", args)
			}
		})
	}
}

func TestOrgHireListChartAndValidate(t *testing.T) {
	orgInitialized(t)

	// The documented primary workflow.
	if out, err := execute(t, "org", "hire", "backend", "--provider", "codex"); err != nil {
		t.Fatalf("hire backend error = %v\n%s", err, out)
	}
	if out, err := execute(t, "org", "hire", "reviewer", "--provider", "claude"); err != nil {
		t.Fatalf("hire reviewer error = %v\n%s", err, out)
	}

	list, err := execute(t, "org", "list")
	if err != nil {
		t.Fatalf("list error = %v", err)
	}
	for _, want := range []string{"Backend Engineer", "Code Reviewer", "codex", "claude", "2 Active"} {
		if !strings.Contains(list, want) {
			t.Errorf("list output missing %q\n%s", want, list)
		}
	}

	chart, err := execute(t, "org", "chart")
	if err != nil {
		t.Fatalf("chart error = %v", err)
	}
	for _, want := range []string{"Founder (Human)", "Backend Engineer (Codex)", "Code Reviewer (Claude Code)"} {
		if !strings.Contains(chart, want) {
			t.Errorf("chart output missing %q\n%s", want, chart)
		}
	}

	validate, err := execute(t, "org", "validate")
	if err != nil {
		t.Fatalf("validate error = %v\n%s", err, validate)
	}
	if !strings.Contains(validate, "Organization Valid") {
		t.Errorf("validate output:\n%s", validate)
	}
}

func TestOrgShowUpdateAndFire(t *testing.T) {
	orgInitialized(t)

	if _, err := execute(t, "org", "hire", "cto", "--provider", "claude"); err != nil {
		t.Fatal(err)
	}
	if _, err := execute(t, "org", "hire", "backend", "--provider", "codex"); err != nil {
		t.Fatal(err)
	}

	show, err := execute(t, "org", "show", "backend-engineer")
	if err != nil {
		t.Fatalf("show error = %v\n%s", err, show)
	}
	for _, want := range []string{"Backend Engineer", "Codex", "Responsibilities", "Capabilities", "Working Rules"} {
		if !strings.Contains(show, want) {
			t.Errorf("show output missing %q\n%s", want, show)
		}
	}

	if _, err := execute(t, "org", "show", "nobody"); err == nil {
		t.Error("show accepted an unknown agent")
	}

	update, err := execute(t, "org", "update", "backend-engineer",
		"--reports-to", "chief-technology-officer", "--add-capability", "profiling")
	if err != nil {
		t.Fatalf("update error = %v\n%s", err, update)
	}
	if !strings.Contains(update, "manager") || !strings.Contains(update, "capabilities") {
		t.Errorf("update output does not list the changes:\n%s", update)
	}

	// The CTO now has a report, so terminating it must be refused.
	if _, err := execute(t, "org", "fire", "chief-technology-officer"); err == nil {
		t.Error("a manager with active reports was terminated")
	}

	fire, err := execute(t, "org", "fire", "backend-engineer", "--reason", "scope changed")
	if err != nil {
		t.Fatalf("fire error = %v\n%s", err, fire)
	}
	if !strings.Contains(fire, "Agent Terminated") || !strings.Contains(fire, "preserved") {
		t.Errorf("fire output:\n%s", fire)
	}

	if out, err := execute(t, "org", "validate"); err != nil {
		t.Errorf("organization invalid after termination: %v\n%s", err, out)
	}
}

func TestOrgValidateExitsNonZeroWhenInvalid(t *testing.T) {
	root := orgInitialized(t)

	// A hand-broken file must fail the gate rather than crash it.
	path := filepath.Join(root, ".foundry", "organization", "departments.yaml")
	if err := os.WriteFile(path, []byte("version: 1\ndepartments: [oops\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := execute(t, "org", "validate")

	if err == nil {
		t.Error("validate exited zero with a broken organization")
	}
	if !strings.Contains(out, "Organization Invalid") {
		t.Errorf("output missing the verdict:\n%s", out)
	}
}

func TestOrgJSONOutputsAreJSONOnly(t *testing.T) {
	orgInitialized(t)
	if _, err := execute(t, "org", "hire", "backend", "--provider", "codex"); err != nil {
		t.Fatal(err)
	}

	cases := map[string][]string{
		"list":     {"org", "list", "--json"},
		"chart":    {"org", "chart", "--json"},
		"validate": {"org", "validate", "--json"},
		"show":     {"org", "show", "backend-engineer", "--json"},
	}

	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			out, err := execute(t, args...)
			if err != nil {
				t.Fatalf("%v error = %v\n%s", args, err, out)
			}

			var decoded map[string]any
			if err := json.Unmarshal([]byte(out), &decoded); err != nil {
				t.Fatalf("output is not valid JSON: %v\n%s", err, out)
			}
			if decoded["version"] != float64(orgResultVersion) {
				t.Errorf("version = %v, want %d", decoded["version"], orgResultVersion)
			}
			for _, decoration := range []string{"✓", "✗", "\033[", "---", "├"} {
				if strings.Contains(out, decoration) {
					t.Errorf("JSON contains decoration %q", decoration)
				}
			}
		})
	}
}

func TestOrgJSONErrorsAreStructured(t *testing.T) {
	orgInitialized(t)

	out, err := execute(t, "org", "hire", "wizard", "--json")

	if err == nil {
		t.Fatal("an unknown role was accepted")
	}

	var decoded map[string]any
	if jsonErr := json.Unmarshal([]byte(out), &decoded); jsonErr != nil {
		t.Fatalf("error output is not JSON: %v\n%s", jsonErr, out)
	}
	if decoded["status"] != "error" || decoded["code"] != "role_not_found" {
		t.Errorf("structured error = %v", decoded)
	}
}

// The org command layer parses, delegates and renders — nothing more.
func TestOrgCommandRemainsThin(t *testing.T) {
	source, err := os.ReadFile("org.go")
	if err != nil {
		t.Fatal(err)
	}

	forbidden := map[string]string{
		"os.WriteFile": "the command must not write files",
		"os.MkdirAll":  "the command must not create directories",
		"storage.":     "the command must not touch storage directly",
		"yaml.":        "the command must not parse YAML",
		"exec.Command": "the command must not run processes",
	}
	for pattern, why := range forbidden {
		if strings.Contains(string(source), pattern) {
			t.Errorf("cmd/org.go contains %q: %s", pattern, why)
		}
	}
}

func TestStatusAndResumeIncludeTheOrganization(t *testing.T) {
	orgInitialized(t)
	if _, err := execute(t, "org", "hire", "backend", "--provider", "codex"); err != nil {
		t.Fatal(err)
	}

	status, err := execute(t, "status")
	if err != nil {
		t.Fatalf("status error = %v", err)
	}
	for _, want := range []string{"Organization", "Initialized", "Agents", "Review Policy"} {
		if !strings.Contains(status, want) {
			t.Errorf("status output missing %q\n%s", want, status)
		}
	}

	briefing, err := execute(t, "resume", "--format", "markdown")
	if err != nil {
		t.Fatalf("resume error = %v", err)
	}
	for _, want := range []string{"## AI Organization", "Active agents: 1", "### Team", "Backend Engineer — Codex"} {
		if !strings.Contains(briefing, want) {
			t.Errorf("briefing missing %q\n%s", want, briefing)
		}
	}
}

// A project with no organization keeps working, and says what to run.
func TestStatusAndResumeWithoutAnOrganization(t *testing.T) {
	orgProject(t)

	status, err := execute(t, "status")
	if err != nil {
		t.Fatalf("status error = %v", err)
	}
	if !strings.Contains(status, "Not initialized") || !strings.Contains(status, "foundry org init") {
		t.Errorf("status does not explain the missing organization:\n%s", status)
	}

	briefing, err := execute(t, "resume", "--format", "markdown")
	if err != nil {
		t.Fatalf("resume error = %v", err)
	}
	if !strings.Contains(briefing, "Not initialized. Run `foundry org init`.") {
		t.Errorf("briefing does not explain the missing organization:\n%s", briefing)
	}

	// The runtime itself is still valid: the organization is optional.
	if out, err := execute(t, "runtime", "validate"); err != nil {
		t.Errorf("runtime invalid without an organization: %v\n%s", err, out)
	}
}

// A corrupt organization degrades status and refuses to mislead a briefing.
func TestStatusAndResumeWithACorruptOrganization(t *testing.T) {
	root := orgInitialized(t)
	path := filepath.Join(root, ".foundry", "organization", "roles.yaml")
	if err := os.WriteFile(path, []byte("version: 1\nroles: [oops\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	status, err := execute(t, "status")
	if err != nil {
		t.Fatalf("status error = %v", err)
	}
	if !strings.Contains(status, "Invalid") {
		t.Errorf("status does not report the corruption:\n%s", status)
	}

	briefing, err := execute(t, "resume", "--format", "markdown")
	if err != nil {
		t.Fatalf("resume error = %v", err)
	}
	if strings.Contains(briefing, "### Team") {
		t.Errorf("the briefing invented a team from unreadable files:\n%s", briefing)
	}
	if !strings.Contains(briefing, "could not be read") && !strings.Contains(briefing, "invalid") {
		t.Errorf("the briefing does not explain the problem:\n%s", briefing)
	}
}
