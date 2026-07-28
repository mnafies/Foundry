package cmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// orchInitialized gives a test a project with a runtime, an organization and
// one hired agent, as the working directory. It drives the real ORCH
// adapter (internal/orch.CLI) against a deterministic fake ORCH binary
// (cmd/orch_fake_test.go), so this exercises the genuine subprocess and
// JSON-parsing path — argument construction, decoding, error handling —
// without depending on a real ORCH install, and without ever skipping.
func orchInitialized(t *testing.T) string {
	t.Helper()
	installFakeOrch(t)

	root := orgInitialized(t)
	// The shell provider is used instead of an AI provider so hiring never
	// depends on which tools happen to be installed on the machine running
	// the test: an AI provider that is not installed is hired inactive
	// (correctly), but an inactive agent is then skipped by ORCH
	// synchronization — and the provider choice itself is not what any of
	// these tests assert on.
	if _, err := execute(t, "org", "hire", "backend", "--provider", "shell"); err != nil {
		t.Fatal(err)
	}
	if out, err := execute(t, "orch", "init"); err != nil {
		t.Fatalf("orch init error = %v\n%s", err, out)
	}
	// Sync requires a clean working tree by default; commit everything the
	// setup above produced so the safety check has something to compare
	// against, rather than testing an artefact of the test harness.
	commitEverything(t, root)
	return root
}

func commitEverything(t *testing.T, root string) {
	t.Helper()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	// inRepo only creates an empty .git marker directory — enough for
	// project.Discover to find a root, but not a real repository a commit
	// can land in. Turn it into one here, scoped to the tests that actually
	// commit. This is checked, not unconditional: commitEverything runs more
	// than once per test, and re-running "git init" over an existing real
	// repository is safe, but blindly removing .git first would destroy the
	// first commit's history before the second one ever lands.
	if _, err := os.Stat(filepath.Join(root, ".git", "HEAD")); err != nil {
		if err := os.RemoveAll(filepath.Join(root, ".git")); err != nil {
			t.Fatal(err)
		}
		run("init", "-q")
		run("config", "user.name", "Foundry Test")
		run("config", "user.email", "test@foundry.invalid")
	}

	run("add", "-A")
	run("commit", "-q", "-m", "checkpoint")
}

func TestOrchCommandHierarchyIsWired(t *testing.T) {
	out, err := execute(t, "orch", "--help")
	if err != nil {
		t.Fatalf("orch --help error = %v", err)
	}
	for _, sub := range []string{"init", "plan", "sync", "diff", "status", "validate", "agents", "teams"} {
		if !strings.Contains(out, sub) {
			t.Errorf("orch help is missing %q\n%s", sub, out)
		}
	}

	root, err := execute(t, "--help")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(root, "Manage the ORCH execution backend") {
		t.Errorf("root help does not describe orch:\n%s", root)
	}
}

func TestOrchCommandsRequireOrgFirst(t *testing.T) {
	orgProject(t) // runtime + no organization

	// init and plan need an organization to project onto ORCH.
	for _, args := range [][]string{
		{"orch", "init"},
		{"orch", "plan"},
	} {
		if _, err := execute(t, args...); err == nil {
			t.Errorf("%v succeeded without an organization", args)
		}
	}

	// status degrades gracefully instead, exactly like "foundry status" does
	// for an absent organization: absence is a state, not a fault.
	out, err := execute(t, "orch", "status")
	if err != nil {
		t.Fatalf("orch status error = %v", err)
	}
	if !strings.Contains(out, "Not initialized") {
		t.Errorf("status output:\n%s", out)
	}
}

// Status and resume must degrade gracefully without ORCH installed at all,
// which is the one path every CI environment actually exercises.
func TestOrchStatusIsNotInitializedByDefault(t *testing.T) {
	orgInitialized(t)

	out, err := execute(t, "orch", "status")
	if err != nil {
		t.Fatalf("orch status error = %v", err)
	}
	if !strings.Contains(out, "Not initialized") || !strings.Contains(out, "foundry orch init") {
		t.Errorf("output missing the not-initialized explanation:\n%s", out)
	}
}

func TestOrchValidateFailsCleanlyWhenNotInitialized(t *testing.T) {
	orgInitialized(t)

	if _, err := execute(t, "orch", "validate"); err == nil {
		t.Error("orch validate succeeded without an integration")
	}
}

func TestOrchFullWorkflow(t *testing.T) {
	root := orchInitialized(t)

	plan, err := execute(t, "orch", "plan")
	if err != nil {
		t.Fatalf("orch plan error = %v\n%s", err, plan)
	}
	if !strings.Contains(plan, "Plan Ready") {
		t.Errorf("plan output:\n%s", plan)
	}
	// Planning writes last-plan.yaml, which is itself an uncommitted change;
	// commit it so the clean-tree safety check isn't tripped by Foundry's own
	// bookkeeping rather than by real uncommitted work.
	commitEverything(t, root)

	if _, err := execute(t, "orch", "sync"); err == nil {
		t.Error("sync without --approve mutated ORCH")
	}

	sync, err := execute(t, "orch", "sync", "--approve")
	if err != nil {
		t.Fatalf("orch sync --approve error = %v\n%s", err, sync)
	}
	if !strings.Contains(sync, "ORCH Synchronized") {
		t.Errorf("sync output:\n%s", sync)
	}

	// A second plan is idempotent.
	again, err := execute(t, "orch", "plan")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(again, "0 Create") || !strings.Contains(again, "0 Update") {
		t.Errorf("repeated plan is not idempotent:\n%s", again)
	}

	diff, err := execute(t, "orch", "diff")
	if err != nil {
		t.Fatalf("orch diff error = %v\n%s", err, diff)
	}

	validate, err := execute(t, "orch", "validate")
	if err != nil {
		t.Fatalf("orch validate error = %v\n%s", err, validate)
	}
	if !strings.Contains(validate, "ORCH Integration Valid") {
		t.Errorf("validate output:\n%s", validate)
	}

	agents, err := execute(t, "orch", "agents")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(agents, "backend-engineer") {
		t.Errorf("agents output:\n%s", agents)
	}

	teams, err := execute(t, "orch", "teams")
	if err != nil {
		t.Fatal(err)
	}
	_ = diff
	_ = teams
}

func TestOrchJSONOutputsAreJSONOnly(t *testing.T) {
	root := orchInitialized(t)
	if _, err := execute(t, "orch", "plan"); err != nil {
		t.Fatal(err)
	}
	commitEverything(t, root)
	if _, err := execute(t, "orch", "sync", "--approve"); err != nil {
		t.Fatal(err)
	}

	cases := map[string][]string{
		"status":   {"orch", "status", "--json"},
		"plan":     {"orch", "plan", "--json"},
		"diff":     {"orch", "diff", "--json"},
		"agents":   {"orch", "agents", "--json"},
		"teams":    {"orch", "teams", "--json"},
		"validate": {"orch", "validate", "--json"},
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
			if decoded["version"] != float64(orchResultVersion) {
				t.Errorf("version = %v, want %d", decoded["version"], orchResultVersion)
			}
			for _, decoration := range []string{"✓", "✗", "\033[", "---"} {
				if strings.Contains(out, decoration) {
					t.Errorf("JSON contains decoration %q", decoration)
				}
			}
		})
	}
}

func TestOrchJSONErrorsAreStructured(t *testing.T) {
	orgInitialized(t) // no orch integration yet

	out, err := execute(t, "orch", "status", "--json")
	if err != nil {
		t.Fatalf("orch status --json error = %v", err)
	}
	var decoded map[string]any
	if jsonErr := json.Unmarshal([]byte(out), &decoded); jsonErr != nil {
		t.Fatalf("output is not JSON: %v\n%s", jsonErr, out)
	}
	integration, ok := decoded["integration"].(map[string]any)
	if !ok || integration["initialized"] != false {
		t.Errorf("integration = %v, want initialized=false", decoded["integration"])
	}
}

// The orch command layer parses, delegates and renders — nothing more.
func TestOrchCommandRemainsThin(t *testing.T) {
	source, err := os.ReadFile("orch.go")
	if err != nil {
		t.Fatal(err)
	}

	forbidden := map[string]string{
		"os.WriteFile": "the command must not write files",
		"os.MkdirAll":  "the command must not create directories",
		"storage.":     "the command must not touch storage directly",
		"yaml.":        "the command must not parse YAML",
		"exec.Command": "the command must not run processes",
		"\"orch\", \"": "the command must not build ORCH argument arrays itself",
	}
	for pattern, why := range forbidden {
		if strings.Contains(string(source), pattern) {
			t.Errorf("cmd/orch.go contains %q: %s", pattern, why)
		}
	}
}

func TestExistingCommandsStillWorkWithOrch(t *testing.T) {
	orgProject(t)

	for _, args := range [][]string{
		{"--version"}, {"doctor"}, {"runtime", "--help"}, {"org", "--help"}, {"status"},
	} {
		if _, err := execute(t, args...); err != nil {
			t.Errorf("%v error = %v", args, err)
		}
	}
}

func TestGeneratorSkipsOrchByDefault(t *testing.T) {
	dir := initWorkspace(t)

	out, err := execute(t, "init", "NoOrch", "--stack", "blank", "--deployment", "none")
	if err != nil {
		t.Fatalf("init error = %v\n%s", err, out)
	}

	if _, err := os.Stat(filepath.Join(dir, "NoOrch", ".foundry", "integrations", "orch")); err == nil {
		t.Error("ORCH was wired in without --with-orch")
	}
	if _, err := os.Stat(filepath.Join(dir, "NoOrch", ".foundry", "organization")); err != nil {
		t.Error("the organization was not generated")
	}
}

func TestGeneratorWithOrchRequiresAllowUnavailableWhenOrchIsAbsent(t *testing.T) {
	if _, err := exec.LookPath("orch"); err == nil {
		t.Skip("orch is installed on this machine; the failure path cannot be exercised here")
	}
	dir := initWorkspace(t)

	if _, err := execute(t, "init", "WithOrch", "--stack", "blank", "--deployment", "none", "--with-orch"); err == nil {
		t.Error("--with-orch succeeded without ORCH installed and without --orch-allow-unavailable")
	}

	out, err := execute(t, "init", "WithOrchDegraded", "--stack", "blank", "--deployment", "none",
		"--with-orch", "--orch-allow-unavailable")
	if err != nil {
		t.Fatalf("--with-orch --orch-allow-unavailable error = %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "WithOrchDegraded", ".foundry", "integrations", "orch", "config.yaml")); err != nil {
		t.Error("the integration was not recorded in degraded mode")
	}
}
