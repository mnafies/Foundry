package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/storage"
)

// initialized returns a repository with a freshly generated runtime.
func initialized(t *testing.T) string {
	t.Helper()
	root := testRepo(t)
	initRepo(t, root, testOptions())
	return root
}

// checkFor finds a named check in a report.
func checkFor(t *testing.T, report ValidationReport, name string) Check {
	t.Helper()
	for _, check := range report.Checks {
		if check.Name == name {
			return check
		}
	}
	t.Fatalf("no check named %q in report %+v", name, report.Checks)
	return Check{}
}

func TestValidateAcceptsAFreshRuntime(t *testing.T) {
	report := ValidateRuntime(initialized(t))

	if !report.Valid() {
		t.Fatalf("fresh runtime invalid: %+v", report.Failures())
	}
	for _, name := range []string{
		checkDirectory, checkConfig, checkProject, checkState, checkConstitution, checkContext,
		"Decision memory", "Fact memory", "Lesson memory",
	} {
		if !checkFor(t, report, name).OK {
			t.Errorf("check %q did not pass", name)
		}
	}
}

func TestValidateReportsMissingRuntime(t *testing.T) {
	report := ValidateRuntime(testRepo(t))

	if report.Valid() {
		t.Fatal("uninitialized repository reported as valid")
	}
	if !strings.Contains(checkFor(t, report, checkDirectory).Detail, DirName) {
		t.Errorf("detail = %q, want it to name the runtime directory", checkFor(t, report, checkDirectory).Detail)
	}
}

func TestValidateDetectsMissingFile(t *testing.T) {
	root := initialized(t)
	if err := os.Remove(filepath.Join(root, DirName, "state.yaml")); err != nil {
		t.Fatal(err)
	}

	report := ValidateRuntime(root)

	if report.Valid() {
		t.Fatal("report is valid despite a missing state file")
	}
	if got := checkFor(t, report, checkState); got.OK || got.Detail != "file not found" {
		t.Errorf("state check = %+v, want a not-found failure", got)
	}
}

func TestValidateDetectsMalformedYAML(t *testing.T) {
	root := initialized(t)
	writeRaw(t, filepath.Join(root, DirName, "state.yaml"), "version: 1\n  lifecycle: [oops\n")

	report := ValidateRuntime(root)

	if got := checkFor(t, report, checkState); got.OK || got.Detail != "malformed YAML" {
		t.Errorf("state check = %+v, want a malformed-YAML failure", got)
	}
}

func TestValidateDetectsUnsupportedSchemaVersion(t *testing.T) {
	root := initialized(t)
	writeRaw(t, filepath.Join(root, DirName, "state.yaml"), "version: 99\nlifecycle: active\nphase: foundation\n")

	report := ValidateRuntime(root)

	got := checkFor(t, report, checkState)
	if got.OK || !strings.Contains(got.Detail, "unsupported schema version 99") {
		t.Errorf("state check = %+v, want an unsupported-version failure", got)
	}
}

func TestValidateDetectsEmptyConstitution(t *testing.T) {
	root := initialized(t)
	writeRaw(t, filepath.Join(root, DirName, "constitution.md"), "\n   \n")

	report := ValidateRuntime(root)

	if got := checkFor(t, report, checkConstitution); got.OK {
		t.Errorf("constitution check = %+v, want a failure for an empty document", got)
	}
}

func TestValidateDetectsDuplicateMemoryIDs(t *testing.T) {
	root := initialized(t)
	writeRaw(t, filepath.Join(root, DirName, "memory", "decisions.yaml"), `version: 1
entries:
  - id: mem_duplicate
    title: First
    content: First entry
    source: human
    created_at: 2026-07-01T00:00:00Z
    updated_at: 2026-07-01T00:00:00Z
  - id: mem_duplicate
    title: Second
    content: Second entry
    source: human
    created_at: 2026-07-01T00:00:00Z
    updated_at: 2026-07-01T00:00:00Z
`)

	report := ValidateRuntime(root)

	got := checkFor(t, report, "Decision memory")
	if got.OK || !strings.Contains(got.Detail, "duplicate") {
		t.Errorf("decision memory check = %+v, want a duplicate-id failure", got)
	}
}

func TestValidateDetectsNegativeTaskCounts(t *testing.T) {
	root := initialized(t)
	writeRaw(t, filepath.Join(root, DirName, "state.yaml"), `version: 1
lifecycle: active
phase: foundation
current_goal: goal
current_milestone: v0.1
current_sprint: 1
progress:
  completed_tasks: -3
  active_tasks: 0
  blocked_tasks: 0
  total_tasks: 0
last_run:
  id: ""
  status: never
updated_at: 2026-07-01T00:00:00Z
`)

	report := ValidateRuntime(root)

	got := checkFor(t, report, checkState)
	if got.OK || !strings.Contains(got.Detail, "negative") {
		t.Errorf("state check = %+v, want a negative-count failure", got)
	}
}

// A configured path that escapes .foundry is a security finding, not a typo.
func TestValidateRejectsPathTraversalInConfig(t *testing.T) {
	root := initialized(t)
	writeRaw(t, filepath.Join(root, DirName, ConfigFile), `version: 1
runtime:
  provider: auto
  orchestrator: orch
project:
  state_file: ../../escape.yaml
  constitution_file: constitution.md
  context_file: context/current.md
memory:
  decisions_file: memory/decisions.yaml
  facts_file: memory/facts.yaml
  lessons_file: memory/lessons.yaml
`)

	report := ValidateRuntime(root)

	got := checkFor(t, report, checkConfig)
	if got.OK || !strings.Contains(got.Detail, "escapes "+DirName) {
		t.Errorf("config check = %+v, want an unsafe-path failure", got)
	}
}

func TestValidateRejectsDuplicateConfiguredPaths(t *testing.T) {
	root := initialized(t)
	writeRaw(t, filepath.Join(root, DirName, ConfigFile), `version: 1
runtime:
  provider: auto
  orchestrator: orch
project:
  state_file: state.yaml
  constitution_file: constitution.md
  context_file: context/current.md
memory:
  decisions_file: memory/decisions.yaml
  facts_file: memory/decisions.yaml
  lessons_file: memory/lessons.yaml
`)

	report := ValidateRuntime(root)

	if got := checkFor(t, report, checkConfig); got.OK {
		t.Errorf("config check = %+v, want a duplicate-path failure", got)
	}
}

func TestOpenRefusesMalformedMemory(t *testing.T) {
	root := initialized(t)
	writeRaw(t, filepath.Join(root, DirName, "memory", "facts.yaml"), "version: 1\nentries: {oops\n")

	if _, err := Open(root, LoadOptions{}); err == nil {
		t.Error("Open() = nil error, want a failure for malformed memory")
	}
}

func TestGeneratedGitignoreTracksDurableFiles(t *testing.T) {
	root := initialized(t)

	content, err := storage.ReadText(filepath.Join(root, DirName, GitignoreFile))
	if err != nil {
		t.Fatal(err)
	}

	for _, ignored := range []string{"runs/*", "locks/*", "backups/*"} {
		if !strings.Contains(content, ignored) {
			t.Errorf(".gitignore missing %q", ignored)
		}
	}
	for _, tracked := range []string{"state.yaml", "constitution.md", "memory/"} {
		if strings.Contains(content, tracked) {
			t.Errorf(".gitignore must not ignore %q: it is durable project data", tracked)
		}
	}
}

func writeRaw(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
