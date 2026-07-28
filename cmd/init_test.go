package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// initWorkspace gives a test an empty working directory to generate into.
func initWorkspace(t *testing.T) string {
	t.Helper()

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return dir
}

func TestInitIsWiredIntoTheCommandTree(t *testing.T) {
	out, err := execute(t, "--help")
	if err != nil {
		t.Fatalf("--help error = %v", err)
	}
	if !strings.Contains(out, "init") {
		t.Errorf("root help does not list init:\n%s", out)
	}

	help, err := execute(t, "init", "--help")
	if err != nil {
		t.Fatalf("init --help error = %v", err)
	}
	for _, flag := range []string{
		"--directory", "--module", "--description", "--stack", "--deployment",
		"--provider", "--orchestrator", "--non-interactive", "--dry-run",
		"--force", "--no-git", "--json",
	} {
		if !strings.Contains(help, flag) {
			t.Errorf("init help is missing %s", flag)
		}
	}
	for _, shown := range []string{"go-api", "docker-compose", "auto", "orch"} {
		if !strings.Contains(help, shown) {
			t.Errorf("init help does not document the default %q", shown)
		}
	}
}

func TestInitRequiresAProjectName(t *testing.T) {
	initWorkspace(t)

	if _, err := execute(t, "init"); err == nil {
		t.Error("init accepted a missing project name")
	}
}

func TestInitDryRunWritesNothing(t *testing.T) {
	dir := initWorkspace(t)

	out, err := execute(t, "init", "SecureLens", "--dry-run")
	if err != nil {
		t.Fatalf("init --dry-run error = %v\n%s", err, out)
	}

	for _, want := range []string{"Project Plan", "SecureLens", "securelens", "go-api", "Dry Run Complete", "No files were written."} {
		if !strings.Contains(out, want) {
			t.Errorf("dry-run output missing %q\n%s", want, out)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("the dry run created %d entries in %s", len(entries), dir)
	}
}

func TestInitDryRunJSONEmitsOnlyJSON(t *testing.T) {
	initWorkspace(t)

	out, err := execute(t, "init", "SecureLens", "--dry-run", "--json",
		"--module", "github.com/mnafies/securelens")
	if err != nil {
		t.Fatalf("init --dry-run --json error = %v\n%s", err, out)
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}

	for _, key := range []string{"version", "status", "dry_run", "project", "stack", "deployment", "files_created", "files"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("JSON is missing %q", key)
		}
	}
	if decoded["status"] != "planned" {
		t.Errorf("status = %v, want planned", decoded["status"])
	}

	project, ok := decoded["project"].(map[string]any)
	if !ok {
		t.Fatal("project is not an object")
	}
	if project["module"] != "github.com/mnafies/securelens" {
		t.Errorf("module = %v", project["module"])
	}

	for _, decoration := range []string{"✓", "✗", "\033[", "----"} {
		if strings.Contains(out, decoration) {
			t.Errorf("JSON output contains decoration %q", decoration)
		}
	}
}

func TestInitRejectsUnsupportedOptions(t *testing.T) {
	initWorkspace(t)

	tests := map[string][]string{
		"stack":        {"init", "X", "--stack", "rust", "--dry-run"},
		"deployment":   {"init", "X", "--deployment", "k8s", "--dry-run"},
		"provider":     {"init", "X", "--provider", "hal", "--dry-run"},
		"orchestrator": {"init", "X", "--orchestrator", "maestro", "--dry-run"},
		"blank plus compose": {"init", "X", "--stack", "blank",
			"--deployment", "docker-compose", "--dry-run"},
		"no-git":      {"init", "X", "--no-git", "--dry-run"},
		"bad module":  {"init", "X", "--module", "https://github.com/a/b", "--dry-run"},
		"bad name":    {"init", "../escape", "--dry-run"},
		"nested name": {"init", "a/b", "--dry-run"},
	}

	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := execute(t, args...); err == nil {
				t.Errorf("init accepted %v", args)
			}
		})
	}
}

// A failure in JSON mode is still machine-readable.
func TestInitJSONErrorsAreStructured(t *testing.T) {
	initWorkspace(t)

	out, err := execute(t, "init", "X", "--stack", "rust", "--dry-run", "--json")
	if err == nil {
		t.Fatal("init accepted an unsupported stack")
	}

	var decoded map[string]any
	if jsonErr := json.Unmarshal([]byte(out), &decoded); jsonErr != nil {
		t.Fatalf("error output is not valid JSON: %v\n%s", jsonErr, out)
	}
	if decoded["status"] != "error" {
		t.Errorf("status = %v, want error", decoded["status"])
	}
	if decoded["code"] != "unsupported_stack" {
		t.Errorf("code = %v, want unsupported_stack", decoded["code"])
	}
	if decoded["message"] == "" {
		t.Error("the structured error carries no message")
	}
}

// The command layer stays thin: it parses, delegates and renders. Anything
// resembling generation logic in cmd/ is a regression.
func TestInitCommandRemainsThin(t *testing.T) {
	source, err := os.ReadFile("init.go")
	if err != nil {
		t.Fatal(err)
	}

	forbidden := map[string]string{
		"os.MkdirAll":   "the command must not create directories",
		"os.WriteFile":  "the command must not write files",
		"text/template": "the command must not render templates",
		"exec.Command":  "the command must not run processes",
		"filepath.Walk": "the command must not walk the filesystem",
	}
	for pattern, why := range forbidden {
		if strings.Contains(string(source), pattern) {
			t.Errorf("cmd/init.go contains %q: %s", pattern, why)
		}
	}
}

func TestExistingCommandsStillWork(t *testing.T) {
	initWorkspace(t)

	// The generator must not have disturbed the commands that came before it.
	for _, args := range [][]string{
		{"--version"},
		{"version"},
		{"doctor"},
		{"runtime", "--help"},
		{"memory", "--help"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			if _, err := execute(t, args...); err != nil {
				t.Errorf("%v error = %v", args, err)
			}
		})
	}
}
