package orch

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/exec"
)

// Fixtures captured verbatim from the real ORCH 1.0.31 CLI, so parsing is
// tested against what the binary actually prints rather than an invented
// approximation of it.
const realTopHelp = `Usage: orchestry [options] [command]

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

const realAgentAddHelp = `Usage: orchestry agent add [options] <name>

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

const notInitializedOutput = "  ✕ Not initialized\n    Run: orch init\n"

func TestParseCommandsFindsTheRealTopLevelCommands(t *testing.T) {
	commands := parseCommands(realTopHelp)

	for _, want := range []string{"task", "agent", "status", "goal", "team", "init"} {
		if !containsString(commands, want) {
			t.Errorf("parseCommands() = %v, missing %q", commands, want)
		}
	}
	// "help [command]" must not become the command name "help [command]".
	if containsString(commands, "help [command]") {
		t.Errorf("parseCommands() kept the usage suffix: %v", commands)
	}
}

func TestParseAdaptersFindsTheRealAdapterList(t *testing.T) {
	adapters := parseAdapters(realAgentAddHelp)

	for _, want := range []string{"claude", "opencode", "codex", "cursor", "pi", "grok", "antigravity", "shell"} {
		if !containsString(adapters, want) {
			t.Errorf("parseAdapters() = %v, missing %q", adapters, want)
		}
	}
	// Gemini is not among ORCH's advertised adapters — this is the fact the
	// whole conflict-detection design depends on.
	if containsString(adapters, "gemini") {
		t.Error("parseAdapters() invented a gemini adapter ORCH does not advertise")
	}
}

func TestParseCommandsHandlesMalformedHelp(t *testing.T) {
	for _, malformed := range []string{"", "garbage\n\n\n", "Commands:\n", "not even close to help text"} {
		if got := parseCommands(malformed); len(got) != 0 {
			t.Errorf("parseCommands(%q) = %v, want none", malformed, got)
		}
	}
}

func TestParseAdaptersHandlesMalformedHelp(t *testing.T) {
	for _, malformed := range []string{"", "no adapter flag here", "--adapter\n"} {
		if got := parseAdapters(malformed); len(got) != 0 {
			t.Errorf("parseAdapters(%q) = %v, want none", malformed, got)
		}
	}
}

// scriptedHost answers ORCH commands from a table, so capability detection is
// tested without the real binary.
type scriptedHost struct {
	missing   bool
	responses map[string]string
	failures  map[string]bool
}

func (s scriptedHost) LookPath(name string) (string, error) {
	if s.missing {
		return "", errors.New("not found")
	}
	return "/fake/bin/" + name, nil
}

func (s scriptedHost) Output(_ context.Context, name string, args ...string) (string, error) {
	if name != Binary {
		return "", errors.New("unexpected binary: " + name)
	}
	key := strings.Join(args, " ")
	if s.failures[key] {
		return "", errors.New("exit status 1")
	}
	if out, ok := s.responses[key]; ok {
		return out, nil
	}
	return "", errors.New("unscripted command: " + key)
}

func fullHost() scriptedHost {
	return scriptedHost{responses: map[string]string{
		"--version":         "1.0.31",
		"--help":            realTopHelp,
		"agent add --help":  realAgentAddHelp,
		"team list --json":  "[]",
		"agent list --json": "[]",
	}}
}

// splitResponse is one command's scripted stdout, stderr and exit outcome.
type splitResponse struct {
	stdout   string
	stderr   string
	exitCode int
}

// splitHost is a scriptedHost that also implements exec.SplitExecutor, so a
// test can verify CLI.run prefers separated streams when the executor
// offers them, and that a stderr diagnostic never corrupts stdout parsing.
type splitHost struct {
	scriptedHost
	split map[string]splitResponse
}

func (s splitHost) Run(_ context.Context, name string, args ...string) (exec.Result, error) {
	if name != Binary {
		return exec.Result{}, errors.New("unexpected binary: " + name)
	}
	key := strings.Join(args, " ")
	response, ok := s.split[key]
	if !ok {
		return exec.Result{}, errors.New("unscripted split command: " + key)
	}
	result := exec.Result{Stdout: response.stdout, Stderr: response.stderr, ExitCode: response.exitCode}
	if response.exitCode != 0 {
		return result, errors.New("exit status 1")
	}
	return result, nil
}

// A stderr diagnostic accompanying a successful command must never be mixed
// into the stdout JSON a caller decodes.
func TestRunKeepsStderrWarningsSeparateFromStdout(t *testing.T) {
	host := splitHost{
		scriptedHost: fullHost(),
		split: map[string]splitResponse{
			"team list --json": {stdout: `[{"id":"team_1"}]`, stderr: "warning: cache is stale\n"},
		},
	}

	teams, err := NewCLI(host).ListTeams(context.Background(), "/project")
	if err != nil {
		t.Fatalf("ListTeams() error = %v", err)
	}
	if len(teams) != 1 || teams[0].ID != "team_1" {
		t.Errorf("teams = %+v, want the stdout JSON parsed cleanly despite the stderr warning", teams)
	}
}

// A failed ORCH command must still report a diagnostic built from what it
// actually printed on each stream, not silently drop stderr.
func TestFailedCommandPreservesStdoutAndStderr(t *testing.T) {
	host := splitHost{
		scriptedHost: fullHost(),
		split: map[string]splitResponse{
			"agent list --json": {stdout: "", stderr: "boom: disk full", exitCode: 1},
		},
	}

	_, err := NewCLI(host).ListAgents(context.Background(), "/project")
	if err == nil {
		t.Fatal("ListAgents() error = nil, want the scripted failure")
	}
	if !strings.Contains(err.Error(), "boom: disk full") {
		t.Errorf("error = %q, want it to include the stderr diagnostic", err.Error())
	}
}

func TestInspectDetectsARealisticOrch(t *testing.T) {
	capabilities, err := NewCLI(fullHost()).Inspect(context.Background(), "/project")

	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if capabilities.Version != "1.0.31" {
		t.Errorf("Version = %q", capabilities.Version)
	}
	if !capabilities.Teams || !capabilities.Agents {
		t.Errorf("Teams/Agents = %v/%v, want both true", capabilities.Teams, capabilities.Agents)
	}
	if !capabilities.WorkspaceInitialized {
		t.Error("WorkspaceInitialized = false with a working agent-add help")
	}
	if !capabilities.SupportsAdapter("codex") || capabilities.SupportsAdapter("gemini") {
		t.Errorf("adapters = %v", capabilities.Adapters)
	}
	if !capabilities.Ready() {
		t.Error("Ready() = false for a fully working ORCH")
	}
}

func TestInspectReportsAnUninitializedWorkspaceWithoutFailing(t *testing.T) {
	host := fullHost()
	host.responses["agent add --help"] = notInitializedOutput

	capabilities, err := NewCLI(host).Inspect(context.Background(), "/project")

	if err != nil {
		t.Fatalf("Inspect() error = %v, want a truthful partial result instead", err)
	}
	if capabilities.WorkspaceInitialized {
		t.Error("WorkspaceInitialized = true despite \"Not initialized\"")
	}
	if !capabilities.Available || capabilities.Version != "1.0.31" {
		t.Error("the rest of the capabilities were lost")
	}
	if capabilities.Ready() {
		t.Error("Ready() = true without a workspace")
	}
}

func TestInspectReportsMissingBinary(t *testing.T) {
	_, err := NewCLI(scriptedHost{missing: true}).Inspect(context.Background(), "/project")

	if !errors.Is(err, ErrBinaryNotFound) {
		t.Errorf("error = %v, want ErrBinaryNotFound", err)
	}
}

func TestDecodeRejectsMalformedJSON(t *testing.T) {
	var target []struct{}
	err := decode("not json at all", &target)

	if !errors.Is(err, ErrMalformedOutput) {
		t.Errorf("error = %v, want ErrMalformedOutput", err)
	}
}

func TestDecodeToleratesALeadingStatusLine(t *testing.T) {
	var target []map[string]string
	if err := decode("  ✓ ok\n[{\"id\":\"a\"}]", &target); err != nil {
		t.Fatalf("decode() error = %v", err)
	}
	if len(target) != 1 || target[0]["id"] != "a" {
		t.Errorf("target = %v", target)
	}
}

// A single valid JSON document, with no surrounding noise, is the ordinary
// case and must parse cleanly.
func TestDecodeAcceptsASingleValidDocument(t *testing.T) {
	var target map[string]string
	if err := decode(`{"id":"a"}`, &target); err != nil {
		t.Fatalf("decode() error = %v", err)
	}
	if target["id"] != "a" {
		t.Errorf("target = %v", target)
	}
}

// Leading and trailing whitespace around the document is not "trailing
// content" and must not be rejected.
func TestDecodeAcceptsSurroundingWhitespace(t *testing.T) {
	var target map[string]string
	if err := decode("  \n\t{\"id\":\"a\"}\n\n  ", &target); err != nil {
		t.Fatalf("decode() error = %v", err)
	}
	if target["id"] != "a" {
		t.Errorf("target = %v", target)
	}
}

// This is the exact failure mode reported against TestOrchFullWorkflow: valid
// JSON followed by Cobra/Commander usage text. It must be rejected with an
// actionable, bounded error — never silently accepted by parsing only the
// leading document and discarding the rest.
func TestDecodeRejectsJSONFollowedByUsageText(t *testing.T) {
	var target map[string]string
	err := decode("{\"id\":\"a\"}\nUsage:\n  orch team list [options]\n", &target)

	if !errors.Is(err, ErrMalformedOutput) {
		t.Fatalf("error = %v, want ErrMalformedOutput", err)
	}
	if !strings.Contains(err.Error(), "trailing") {
		t.Errorf("error = %q, want it to name the trailing content", err.Error())
	}
	if !strings.Contains(err.Error(), "Usage:") {
		t.Errorf("error = %q, want the offending text quoted", err.Error())
	}
}

// A second JSON document after the first is exactly as invalid as trailing
// prose: decode must never pick "the first one" and move on.
func TestDecodeRejectsASecondJSONDocument(t *testing.T) {
	var target map[string]string
	err := decode(`{"id":"a"}{"id":"b"}`, &target)

	if !errors.Is(err, ErrMalformedOutput) {
		t.Fatalf("error = %v, want ErrMalformedOutput", err)
	}
	if !strings.Contains(err.Error(), "trailing") {
		t.Errorf("error = %q, want it to name the trailing content", err.Error())
	}
}

// The trailing-content preview must be bounded, so a pathological or
// hostile response cannot turn a parse error into an unbounded dump.
func TestDecodePreviewIsBounded(t *testing.T) {
	var target map[string]string
	huge := strings.Repeat("x", previewLimit*10)
	err := decode(`{"id":"a"}`+huge, &target)

	if !errors.Is(err, ErrMalformedOutput) {
		t.Fatalf("error = %v, want ErrMalformedOutput", err)
	}
	if len(err.Error()) > previewLimit*2 {
		t.Errorf("error message is %d bytes, want it bounded near the preview limit", len(err.Error()))
	}
}

func TestListTeamsAndAgentsParseRealShapes(t *testing.T) {
	host := fullHost()
	host.responses["team list --json"] = `[{"id":"team_1","name":"Engineering","description":"d","status":"active","lead_agent_id":"agt_1","members":[{"agent_id":"agt_1","role":"lead","joined_at":"2026-01-01T00:00:00Z"}],"task_pool":[]}]`
	host.responses["agent list --json"] = `[{"id":"agt_1","name":"Backend Engineer","adapter":"codex","role":"r","status":"idle"}]`

	cli := NewCLI(host)

	teams, err := cli.ListTeams(context.Background(), "/project")
	if err != nil {
		t.Fatalf("ListTeams() error = %v", err)
	}
	if len(teams) != 1 || teams[0].ID != "team_1" || len(teams[0].MemberIDs) != 1 {
		t.Errorf("teams = %+v", teams)
	}

	agents, err := cli.ListAgents(context.Background(), "/project")
	if err != nil {
		t.Fatalf("ListAgents() error = %v", err)
	}
	if len(agents) != 1 || agents[0].Adapter != "codex" {
		t.Errorf("agents = %+v", agents)
	}
}

// ORCH reports an uninitialized workspace as combined output containing
// "Not initialized" rather than as a distinguishable exit code, so the
// adapter's own translation is exercised directly.
func TestEntityErrorRecognisesUninitializedWorkspace(t *testing.T) {
	cli := NewCLI(fullHost())

	err := cli.entityError("team list", notInitializedOutput, "", errors.New("exit status 1"))

	if !errors.Is(err, ErrWorkspaceMissing) {
		t.Errorf("error = %v, want ErrWorkspaceMissing", err)
	}
	if !strings.Contains(err.Error(), "orch init") {
		t.Errorf("error = %v, want it to name the fix", err)
	}
}

func TestCreateTeamRequiresALeadAgent(t *testing.T) {
	_, err := NewCLI(fullHost()).CreateTeam(context.Background(), "/project", TeamSpec{Name: "Engineering"})

	if !errors.Is(err, ErrCapabilityMissing) {
		t.Errorf("error = %v, want ErrCapabilityMissing", err)
	}
}

func TestCreateAgentAndTeamParseRealResponses(t *testing.T) {
	host := fullHost()
	// The exact argument order the adapter builds (see CreateAgent/CreateTeam).
	host.responses["--json agent add Backend Engineer --adapter codex --role r --approval-policy manual"] = `{"id":"agt_new","name":"Backend Engineer","adapter":"codex","role":"r","status":"idle"}`
	host.responses["--json team create Engineering --lead agt_new --description d"] = `{"id":"team_new","name":"Engineering","description":"d","status":"active","lead_agent_id":"agt_new"}`

	cli := NewCLI(host)

	agent, err := cli.CreateAgent(context.Background(), "/project", AgentSpec{
		Name: "Backend Engineer", Adapter: "codex", Role: "r", ApprovalPolicy: "manual",
	})
	if err != nil {
		t.Fatalf("CreateAgent() error = %v", err)
	}
	if agent.ID != "agt_new" {
		t.Errorf("agent = %+v", agent)
	}

	team, err := cli.CreateTeam(context.Background(), "/project", TeamSpec{
		Name: "Engineering", Description: "d", LeadAgentID: agent.ID,
	})
	if err != nil {
		t.Fatalf("CreateTeam() error = %v", err)
	}
	if team.ID != "team_new" || team.LeadAgentID != agent.ID {
		t.Errorf("team = %+v", team)
	}
}

func TestRunHonoursItsOwnTimeoutIndependently(t *testing.T) {
	// A slow inspect call must not consume budget from a later call: each
	// invocation gets its own bounded context, derived fresh.
	host := fullHost()
	cli := NewCLI(host)

	start := time.Now()
	for i := 0; i < 3; i++ {
		if _, err := cli.Inspect(context.Background(), "/project"); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
	if elapsed := time.Since(start); elapsed > InspectTimeout {
		t.Errorf("three calls took %v, want well under one timeout budget", elapsed)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
