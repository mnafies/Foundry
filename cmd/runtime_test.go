package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// inRepo runs a test inside a fresh temporary Git repository, so CLI tests
// never touch the developer's checkout.
func inRepo(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	return root
}

// initialized runs "runtime init" in a fresh repository.
func initialized(t *testing.T) string {
	t.Helper()

	root := inRepo(t)
	if out, err := execute(t, "runtime", "init"); err != nil {
		t.Fatalf("runtime init error = %v\n%s", err, out)
	}
	return root
}

func TestRuntimeCommandHierarchyIsWired(t *testing.T) {
	out, err := execute(t, "runtime", "--help")
	if err != nil {
		t.Fatalf("runtime --help error = %v", err)
	}
	for _, want := range []string{"init", "validate"} {
		if !strings.Contains(out, want) {
			t.Errorf("runtime help missing subcommand %q\n%s", want, out)
		}
	}
}

func TestMemoryCommandHierarchyIsWired(t *testing.T) {
	out, err := execute(t, "memory", "--help")
	if err != nil {
		t.Fatalf("memory --help error = %v", err)
	}
	for _, want := range []string{"add", "list"} {
		if !strings.Contains(out, want) {
			t.Errorf("memory help missing subcommand %q\n%s", want, out)
		}
	}
}

func TestRootHelpListsEveryCommand(t *testing.T) {
	out, err := execute(t, "--help")
	if err != nil {
		t.Fatalf("--help error = %v", err)
	}
	for _, want := range []string{"doctor", "memory", "resume", "runtime", "status", "version"} {
		if !strings.Contains(out, want) {
			t.Errorf("root help missing command %q\n%s", want, out)
		}
	}
}

func TestRuntimeInitCreatesTheRuntime(t *testing.T) {
	root := inRepo(t)

	out, err := execute(t, "runtime", "init")
	if err != nil {
		t.Fatalf("runtime init error = %v\n%s", err, out)
	}

	if !strings.Contains(out, "Runtime Ready") {
		t.Errorf("output missing the ready line:\n%s", out)
	}
	for _, rel := range []string{"config.yaml", "project.yaml", "state.yaml", "constitution.md"} {
		if _, err := os.Stat(filepath.Join(root, ".foundry", rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
}

func TestRuntimeInitRefusesOutsideARepository(t *testing.T) {
	t.Chdir(t.TempDir())

	if _, err := execute(t, "runtime", "init"); err == nil {
		t.Error("runtime init succeeded outside a repository")
	}
}

func TestRuntimeValidateReportsAValidRuntime(t *testing.T) {
	initialized(t)

	out, err := execute(t, "runtime", "validate")
	if err != nil {
		t.Fatalf("runtime validate error = %v\n%s", err, out)
	}
	if !strings.Contains(out, "Runtime Valid") {
		t.Errorf("output missing the valid verdict:\n%s", out)
	}
}

func TestRuntimeValidateFailsOnABrokenRuntime(t *testing.T) {
	root := initialized(t)
	if err := os.Remove(filepath.Join(root, ".foundry", "state.yaml")); err != nil {
		t.Fatal(err)
	}

	out, err := execute(t, "runtime", "validate")

	if err == nil {
		t.Error("runtime validate exited zero with a broken runtime")
	}
	if !strings.Contains(out, "Runtime Invalid") {
		t.Errorf("output missing the invalid verdict:\n%s", out)
	}
}

func TestStatusRendersTheProject(t *testing.T) {
	initialized(t)

	out, err := execute(t, "status")
	if err != nil {
		t.Fatalf("status error = %v\n%s", err, out)
	}
	for _, want := range []string{"Project Status", "Lifecycle", "Tasks", "Providers", "Orchestrator", "Last Run"} {
		if !strings.Contains(out, want) {
			t.Errorf("status output missing %q\n%s", want, out)
		}
	}
}

func TestStatusJSONEmitsOnlyJSON(t *testing.T) {
	initialized(t)

	out, err := execute(t, "status", "--json")
	if err != nil {
		t.Fatalf("status --json error = %v\n%s", err, out)
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if _, ok := decoded["ready"]; !ok {
		t.Error("status JSON has no \"ready\" field")
	}
}

func TestMemoryAddAndListRoundTrip(t *testing.T) {
	initialized(t)

	if out, err := execute(t, "memory", "add", "decision",
		"--title", "Use YAML runtime",
		"--content", "YAML is the v0.1 source of truth.",
		"--tag", "architecture"); err != nil {
		t.Fatalf("memory add error = %v\n%s", err, out)
	}

	out, err := execute(t, "memory", "list")
	if err != nil {
		t.Fatalf("memory list error = %v\n%s", err, out)
	}
	if !strings.Contains(out, "Use YAML runtime") {
		t.Errorf("memory list missing the entry:\n%s", out)
	}

	jsonOut, err := execute(t, "memory", "list", "--json")
	if err != nil {
		t.Fatalf("memory list --json error = %v", err)
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(jsonOut), &entries); err != nil {
		t.Fatalf("memory list --json is not valid JSON: %v\n%s", err, jsonOut)
	}
	if len(entries) != 1 {
		t.Fatalf("decoded %d entries, want 1", len(entries))
	}
	if entries[0]["category"] != "decision" {
		t.Errorf("category = %v, want decision", entries[0]["category"])
	}
}

func TestMemoryAddRejectsAnUnknownCategory(t *testing.T) {
	initialized(t)

	if _, err := execute(t, "memory", "add", "opinion", "--title", "t", "--content", "c"); err == nil {
		t.Error("memory add accepted an unknown category")
	}
}

func TestMemoryAddRequiresTitleAndContent(t *testing.T) {
	initialized(t)

	if _, err := execute(t, "memory", "add", "fact", "--content", "c"); err == nil {
		t.Error("memory add accepted a missing --title")
	}
	if _, err := execute(t, "memory", "add", "fact", "--title", "t"); err == nil {
		t.Error("memory add accepted a missing --content")
	}
}

func TestMemoryCommandsRequireAnInitializedRuntime(t *testing.T) {
	inRepo(t)

	if _, err := execute(t, "memory", "list"); err == nil {
		t.Error("memory list succeeded without a runtime")
	}
}

func TestResumeJSONEmitsOnlyJSON(t *testing.T) {
	initialized(t)

	out, err := execute(t, "resume", "--format", "json")
	if err != nil {
		t.Fatalf("resume --format json error = %v\n%s", err, out)
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	for _, key := range []string{"project", "state", "git", "operational_rules", "recommended_next_action"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("resume JSON missing %q", key)
		}
	}
}

func TestResumeRejectsAnUnsupportedFormat(t *testing.T) {
	initialized(t)

	if _, err := execute(t, "resume", "--format", "xml"); err == nil {
		t.Error("resume accepted an unsupported format")
	}
}

func TestResumeWritesAnOutputFile(t *testing.T) {
	root := initialized(t)
	path := filepath.Join(root, "briefing.md")

	if _, err := execute(t, "resume", "--format", "markdown", "--output", path); err != nil {
		t.Fatalf("resume --output error = %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading artifact: %v", err)
	}
	if !strings.Contains(string(content), "# Resume Briefing:") {
		t.Errorf("artifact does not look like a briefing:\n%s", content)
	}
}

func TestResumePreservesAnExistingOutputFileWithoutForce(t *testing.T) {
	root := initialized(t)
	path := filepath.Join(root, "briefing.md")
	if err := os.WriteFile(path, []byte("hand written\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := execute(t, "resume", "--format", "markdown", "--output", path); err == nil {
		t.Fatal("resume overwrote an existing file without --force")
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "hand written\n" {
		t.Errorf("existing file was modified: %q", content)
	}
}

func TestResumeForceReplacesTheOutputFile(t *testing.T) {
	root := initialized(t)
	path := filepath.Join(root, "briefing.md")
	if err := os.WriteFile(path, []byte("hand written\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := execute(t, "resume", "--format", "markdown", "--output", path, "--force"); err != nil {
		t.Fatalf("resume --force error = %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "# Resume Briefing:") {
		t.Errorf("file was not replaced:\n%s", content)
	}
}

func TestResumeRefusesToWriteOverADirectory(t *testing.T) {
	root := initialized(t)
	dir := filepath.Join(root, "artifacts")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := execute(t, "resume", "--output", dir, "--force"); err == nil {
		t.Error("resume accepted a directory as --output")
	}
}
