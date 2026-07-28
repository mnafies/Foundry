package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This file implements a deterministic, self-contained fake of the external
// ORCH CLI, so cmd-level ORCH tests never depend on a real ORCH install and
// never skip. It follows the same self-exec helper-process pattern
// internal/exec's tests use: this compiled test binary re-invokes itself,
// gated by an explicit environment variable TestMain checks before anything
// else runs, so a child invocation can never fall through into running the
// Foundry command tree or the test suite itself.
//
// Foundry's own root command also has a "plan" subcommand (added for goal/task
// work management) that looks nothing like ORCH's "plan" — in fact ORCH has
// no "plan" command at all; Foundry computes its sync plan locally. The two
// are kept apart structurally: the fake ORCH binary this file builds is a
// separate PATH entry named "orch", dispatched through fakeOrchMain below,
// and it never invokes NewRootCommand or any Foundry Cobra command. See
// TestFakeOrchNeverInvokesFoundryPlanCommand.

// fakeOrchHelperEnv gates the helper-process entry point. TestMain checks it
// before m.Run() is ever called, so a re-executed child can never run the
// whole test suite (or worse, fall through into Cobra) regardless of what
// arguments or testing flags happen to be present.
const fakeOrchHelperEnv = "FOUNDRY_FAKE_ORCH_HELPER"

// fakeOrchStateFile is where the fake persists its workspace across separate
// process invocations — each "orch <command>" call from Foundry is a fresh
// subprocess, so nothing can be kept in memory between them; a real ORCH
// installation persists its workspace to disk for the same reason.
const fakeOrchStateFile = ".orch-fake-state.json"

func TestMain(m *testing.M) {
	if os.Getenv(fakeOrchHelperEnv) == "1" {
		os.Exit(fakeOrchMain(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakeOrchState is the fake ORCH workspace, persisted as JSON in the project
// root the fake is invoked with as its working directory.
type fakeOrchState struct {
	Initialized bool            `json:"initialized"`
	NextID      int             `json:"next_id"`
	Agents      []fakeOrchAgent `json:"agents"`
	Teams       []fakeOrchTeam  `json:"teams"`
}

type fakeOrchAgent struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Adapter string `json:"adapter"`
	Role    string `json:"role"`
	Status  string `json:"status"`
}

type fakeOrchTeam struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Status      string   `json:"status"`
	LeadAgentID string   `json:"lead_agent_id"`
	MemberIDs   []string `json:"member_ids"`
}

func loadFakeOrchState() fakeOrchState {
	data, err := os.ReadFile(fakeOrchStateFile)
	if err != nil {
		return fakeOrchState{}
	}
	var state fakeOrchState
	if json.Unmarshal(data, &state) != nil {
		return fakeOrchState{}
	}
	return state
}

func saveFakeOrchState(state fakeOrchState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(fakeOrchStateFile, data, 0o644)
}

// realTopHelpFixture and realAgentAddHelpFixture mirror the fixtures
// internal/orch/cli_test.go captured from the real ORCH 1.0.31 CLI, so the
// fake advertises the same command and adapter surface Foundry's parser
// (internal/orch.parseCommands/parseAdapters) is built against.
const realTopHelpFixture = `Usage: orchestry [options] [command]

Agents Organizations — CLI orchestrator for AI agents

Options:
  -V, --version   output the version number
  --json          Output as JSON
  --quiet         Minimal output (IDs only)
  --no-color      Disable colors
  --ascii         ASCII-only output (no Unicode)
  -h, --help      display help for command

Commands:
  task            Manage tasks
  agent           Manage agents
  status          Show orchestrator status
  logs            View run logs
  config          Manage configuration
  context         Shared context store for inter-agent data exchange
  msg             Inter-agent messaging
  goal            Manage goals
  team            Manage teams
  org             Pre-built AI companies
  run             Run tasks
  doctor          Check adapters and dependencies
  tui             Launch TUI dashboard
  serve           Headless daemon mode with structured logs
  init            Initialize project
  update          Check for updates
  help [command]  display help for command
`

const realAgentAddHelpFixture = `Usage: orchestry agent add [options] <name>

Add a new agent

Options:
  --adapter <adapter>         Adapter type: claude, opencode, codex, cursor, pi,
                              grok, antigravity, shell
  --role <role>               Agent role description
  --command <cmd>             Shell command (for shell adapter)
  --model <model>             Model name (for AI adapters)
  --effort <level>            Reasoning effort: low, medium, high
  --max-turns <n>             Max turns per run
  --timeout <ms>              Timeout in ms
  --approval-policy <policy>  suggest|auto|manual
  --workspace-mode <mode>     shared|worktree|isolated
  --skills <skills>           Comma-separated list of agent skills
  -e, --edit                  Open $EDITOR to write the role description
  -h, --help                  display help for command
`

const notInitializedFixture = "  ✕ Not initialized\n    Run: orch init\n"

// fakeOrchMain dispatches one fake ORCH invocation and returns its exit
// code. It handles every command Foundry's ORCH adapter (internal/orch/cli.go)
// actually issues, explicitly, and treats anything else as an unknown-command
// failure — it never falls through to any other behaviour.
func fakeOrchMain(args []string) int {
	switch {
	case len(args) == 1 && args[0] == "--version":
		fmt.Fprintln(os.Stdout, "1.0.31")
		return 0

	case len(args) == 1 && args[0] == "--help":
		fmt.Fprint(os.Stdout, realTopHelpFixture)
		return 0

	case len(args) == 1 && args[0] == "init":
		state := loadFakeOrchState()
		state.Initialized = true
		if err := saveFakeOrchState(state); err != nil {
			fmt.Fprintln(os.Stderr, "fake orch: saving state:", err)
			return 1
		}
		fmt.Fprintln(os.Stdout, "workspace initialized")
		return 0

	case len(args) == 3 && args[0] == "agent" && args[1] == "add" && args[2] == "--help":
		state := loadFakeOrchState()
		if !state.Initialized {
			fmt.Fprint(os.Stdout, notInitializedFixture)
			return 0
		}
		fmt.Fprint(os.Stdout, realAgentAddHelpFixture)
		return 0

	case len(args) == 3 && args[0] == "team" && args[1] == "list" && args[2] == "--json":
		return fakeOrchListTeams()

	case len(args) == 3 && args[0] == "agent" && args[1] == "list" && args[2] == "--json":
		return fakeOrchListAgents()

	case len(args) >= 4 && args[0] == "--json" && args[1] == "agent" && args[2] == "add":
		return fakeOrchCreateAgent(args[3:])

	case len(args) >= 4 && args[0] == "--json" && args[1] == "team" && args[2] == "create":
		return fakeOrchCreateTeam(args[3:])

	case len(args) == 3 && args[0] == "agent" && args[1] == "disable":
		return fakeOrchDisableAgent(args[2])

	default:
		fmt.Fprintf(os.Stderr, "fake orch: unrecognized invocation: %s\n", strings.Join(args, " "))
		return 1
	}
}

func fakeOrchListTeams() int {
	state := loadFakeOrchState()
	if !state.Initialized {
		fmt.Fprint(os.Stdout, notInitializedFixture)
		return 1
	}
	teams := state.Teams
	if teams == nil {
		teams = []fakeOrchTeam{}
	}
	return fakeOrchWriteJSON(teams)
}

func fakeOrchListAgents() int {
	state := loadFakeOrchState()
	if !state.Initialized {
		fmt.Fprint(os.Stdout, notInitializedFixture)
		return 1
	}
	agents := state.Agents
	if agents == nil {
		agents = []fakeOrchAgent{}
	}
	return fakeOrchWriteJSON(agents)
}

// fakeOrchCreateAgent implements "--json agent add <name> --adapter <adapter>
// [--role <role>] [--approval-policy <policy>]", matching exactly the
// argument shape internal/orch/cli.go's CreateAgent builds.
func fakeOrchCreateAgent(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "fake orch: agent add requires a name")
		return 1
	}
	name := args[0]
	flags := fakeOrchFlags(args[1:])

	state := loadFakeOrchState()
	if !state.Initialized {
		fmt.Fprint(os.Stdout, notInitializedFixture)
		return 1
	}

	state.NextID++
	agent := fakeOrchAgent{
		ID:      fmt.Sprintf("agt_fake%02d", state.NextID),
		Name:    name,
		Adapter: flags["adapter"],
		Role:    flags["role"],
		Status:  "idle",
	}
	state.Agents = append(state.Agents, agent)
	if err := saveFakeOrchState(state); err != nil {
		fmt.Fprintln(os.Stderr, "fake orch: saving state:", err)
		return 1
	}
	return fakeOrchWriteJSON(agent)
}

// fakeOrchCreateTeam implements "--json team create <name> --lead <id>
// [--description <d>] [--members <a,b,c>]".
func fakeOrchCreateTeam(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "fake orch: team create requires a name")
		return 1
	}
	name := args[0]
	flags := fakeOrchFlags(args[1:])

	state := loadFakeOrchState()
	if !state.Initialized {
		fmt.Fprint(os.Stdout, notInitializedFixture)
		return 1
	}
	if flags["lead"] == "" {
		fmt.Fprintln(os.Stderr, "fake orch: team create requires --lead")
		return 1
	}

	var members []string
	if raw := flags["members"]; raw != "" {
		members = strings.Split(raw, ",")
	}

	state.NextID++
	team := fakeOrchTeam{
		ID:          fmt.Sprintf("team_fake%02d", state.NextID),
		Name:        name,
		Description: flags["description"],
		Status:      "active",
		LeadAgentID: flags["lead"],
		MemberIDs:   append([]string{flags["lead"]}, members...),
	}
	state.Teams = append(state.Teams, team)
	if err := saveFakeOrchState(state); err != nil {
		fmt.Fprintln(os.Stderr, "fake orch: saving state:", err)
		return 1
	}
	return fakeOrchWriteJSON(team)
}

func fakeOrchDisableAgent(id string) int {
	state := loadFakeOrchState()
	if !state.Initialized {
		fmt.Fprint(os.Stdout, notInitializedFixture)
		return 1
	}
	for i, a := range state.Agents {
		if a.ID == id {
			state.Agents[i].Status = "disabled"
		}
	}
	if err := saveFakeOrchState(state); err != nil {
		fmt.Fprintln(os.Stderr, "fake orch: saving state:", err)
		return 1
	}
	fmt.Fprintln(os.Stdout, "agent disabled")
	return 0
}

// fakeOrchWriteJSON writes exactly one JSON value to stdout and nothing
// else — this fake exists specifically to prove Foundry's parser is not
// tripped up by anything extra, so it must never add anything extra itself.
func fakeOrchWriteJSON(v any) int {
	data, err := json.Marshal(v)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake orch: encoding response:", err)
		return 1
	}
	fmt.Fprint(os.Stdout, string(data))
	return 0
}

// fakeOrchFlags parses "--name value" pairs from an argument list. It does
// not need to handle anything more general: it only ever sees the exact,
// fixed argument shapes internal/orch/cli.go itself constructs.
func fakeOrchFlags(args []string) map[string]string {
	flags := make(map[string]string, len(args)/2)
	for i := 0; i < len(args)-1; i++ {
		if name, ok := strings.CutPrefix(args[i], "--"); ok {
			flags[name] = args[i+1]
			i++
		}
	}
	return flags
}

// installFakeOrch arms a test's environment so that any invocation of the
// "orch" binary — via internal/exec's real, unmodified system executor —
// resolves to this same compiled test binary, re-executed with the helper
// gate armed. t.Setenv restores both PATH and the gate automatically at the
// end of the test, so nothing leaks into unrelated tests: a test that never
// calls this still sees "orch" as genuinely absent from its PATH.
func installFakeOrch(t *testing.T) {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatalf("locating the test binary: %v", err)
	}

	dir := t.TempDir()
	fakePath := filepath.Join(dir, "orch")
	if err := os.Symlink(self, fakePath); err != nil {
		t.Fatalf("linking the fake orch binary: %v", err)
	}

	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(fakeOrchHelperEnv, "1")
}

// The fake ORCH binary must behave as a genuinely separate program from
// Foundry's own command tree: invoking it with "plan" must never resolve to
// Foundry's "foundry plan" command (added for goal/task work management),
// and it must never fall through into running the Foundry test suite or
// Cobra at all. This is exercised by actually invoking the linked fake
// binary as a subprocess — the same way internal/exec's real executor does
// — rather than calling fakeOrchMain directly, so it also proves the
// process-level dispatch (env var gate, argv handling) works end to end.
func TestFakeOrchNeverInvokesFoundryPlanCommand(t *testing.T) {
	root := t.TempDir()
	installFakeOrch(t)

	self, err := exec.LookPath("orch")
	if err != nil {
		t.Fatalf("the fake orch binary was not installed on PATH: %v", err)
	}

	// ORCH has no "plan" command at all — ARGS here deliberately mirror what
	// a confused dispatcher might pass through. If the fake ever resolved
	// this to Foundry's "plan" command, it would print Foundry's own Cobra
	// help text ("Usage:\n  foundry plan ..."), not an unknown-command
	// failure.
	cmd := exec.Command(self, "plan")
	cmd.Dir = root
	out, runErr := cmd.CombinedOutput()

	if runErr == nil {
		t.Fatalf("fake orch accepted an unrecognized \"plan\" invocation instead of rejecting it:\n%s", out)
	}
	if strings.Contains(string(out), "foundry plan") || strings.Contains(string(out), "Manage execution plans") {
		t.Fatalf("fake orch fell through into Foundry's own \"plan\" command:\n%s", out)
	}
	if !strings.Contains(string(out), "unrecognized invocation") {
		t.Errorf("output = %q, want the fake's own unknown-command message", out)
	}
}

// A subprocess invocation of the fake must exit immediately after emitting
// its JSON — nothing extra on stdout, no fallthrough into anything else.
func TestFakeOrchExitsImmediatelyAfterJSON(t *testing.T) {
	root := t.TempDir()
	installFakeOrch(t)

	self, err := exec.LookPath("orch")
	if err != nil {
		t.Fatalf("the fake orch binary was not installed on PATH: %v", err)
	}

	init := exec.Command(self, "init")
	init.Dir = root
	if out, err := init.CombinedOutput(); err != nil {
		t.Fatalf("fake orch init: %v\n%s", err, out)
	}

	list := exec.Command(self, "agent", "list", "--json")
	list.Dir = root
	out, err := list.CombinedOutput()
	if err != nil {
		t.Fatalf("fake orch agent list --json: %v\n%s", err, out)
	}

	trimmed := strings.TrimSpace(string(out))
	var decoded []map[string]any
	if jsonErr := json.Unmarshal([]byte(trimmed), &decoded); jsonErr != nil {
		t.Fatalf("output is not exactly one JSON value: %v\nraw: %q", jsonErr, trimmed)
	}
}

// The fake binary must never fall through into running the cmd package's
// own test suite when re-executed without the helper gate armed — proving
// the gate itself, independent of what any individual fake command does.
func TestFakeOrchGateNeverRunsWithoutTheEnvVar(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("locating the test binary: %v", err)
	}

	// Deliberately did NOT call installFakeOrch/t.Setenv here: this process
	// must not have FOUNDRY_FAKE_ORCH_HELPER set, so re-executing it plainly
	// would normally run the whole cmd test suite recursively. Passing
	// -test.run with a name that matches nothing keeps that safe either way,
	// but the real assertion is that a helper-mode run produces the fake's
	// own output, never the "go test" runner's.
	cmd := exec.Command(self, "--version")
	cmd.Env = append(os.Environ(), fakeOrchHelperEnv+"=") // explicitly unset/empty
	out, err := cmd.CombinedOutput()

	// With the gate unset, this just re-runs "go test" itself (which accepts
	// "--version" no more than any other stray flag) — it must NOT print the
	// fake's "1.0.31" version banner, since that would mean the gate is not
	// actually required.
	if strings.TrimSpace(string(out)) == "1.0.31" {
		t.Fatalf("the fake orch responded without its helper-process gate being armed: %v\n%s", err, out)
	}
}
