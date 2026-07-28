package orch

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/exec"
)

// Binary is the ORCH executable name.
const Binary = "orch"

// Timeouts for ORCH commands. Inspection is cheap; mutation talks to a Node
// process that may compile templates, so it is given more room.
const (
	InspectTimeout = 30 * time.Second
	MutateTimeout  = 2 * time.Minute
)

// MaxOutputBytes bounds how much ORCH output is parsed. Output is untrusted
// data from another program, not a promise.
const MaxOutputBytes = 4 << 20

// CLI drives the real ORCH command line.
//
// Every invocation is an argument array run through the Foundry executor: no
// shell, no interpolation, and therefore nothing a project name or role
// description can inject.
type CLI struct {
	exec exec.Executor
}

// NewCLI returns an adapter over the installed ORCH.
func NewCLI(e exec.Executor) *CLI {
	if e == nil {
		e = exec.System()
	}
	return &CLI{exec: e}
}

// adapterPattern extracts the adapters "orch agent add --help" advertises.
var adapterPattern = regexp.MustCompile(`--adapter <adapter>\s+Adapter type:\s*([^\n]+(?:\n\s{20,}[^\n]+)*)`)

// commandPattern extracts the command names from an ORCH help listing.
var commandPattern = regexp.MustCompile(`(?m)^\s{2}([a-z][a-z-]*)\s{2,}\S`)

// Inspect discovers what ORCH can do, without mutating anything.
//
// ORCH refuses most subcommands — including their help text — until a
// workspace exists, so an uninitialized project yields a truthful, partial
// picture rather than an error.
func (c *CLI) Inspect(ctx context.Context, root string) (Capabilities, error) {
	if _, err := c.exec.LookPath(Binary); err != nil {
		return Capabilities{}, fmt.Errorf("%w: install ORCH or run with --allow-unavailable", ErrBinaryNotFound)
	}

	version, _, err := c.run(ctx, root, InspectTimeout, "--version")
	if err != nil {
		return Capabilities{}, fmt.Errorf("%w: reading the version: %w", ErrCommandFailed, err)
	}

	capabilities := Capabilities{
		Available: true,
		Version:   firstLine(version),
	}

	help, _, err := c.run(ctx, root, InspectTimeout, "--help")
	if err != nil {
		return capabilities, fmt.Errorf("%w: reading the command list: %w", ErrCommandFailed, err)
	}
	capabilities.Commands = parseCommands(help)
	capabilities.Teams = capabilities.Supports("team")
	capabilities.Agents = capabilities.Supports("agent")
	capabilities.Goals = capabilities.Supports("goal")
	capabilities.Tasks = capabilities.Supports("task")

	// A workspace is what unlocks the entity commands. Asking for the agent
	// help is a read-only way to find out.
	agentHelp, agentHelpErrOut, err := c.run(ctx, root, InspectTimeout, "agent", "add", "--help")
	if err != nil || strings.Contains(agentHelp, "Not initialized") || strings.Contains(agentHelpErrOut, "Not initialized") {
		capabilities.WorkspaceInitialized = false
		return capabilities, nil
	}
	capabilities.WorkspaceInitialized = true
	capabilities.Adapters = parseAdapters(agentHelp)

	return capabilities, nil
}

// Initialize creates the ORCH workspace when the project has none.
//
// An existing workspace is never re-initialized: ORCH owns its own directory,
// and Foundry's job is to leave it intact.
func (c *CLI) Initialize(ctx context.Context, root string, spec InitSpec) (InitResult, error) {
	if spec.Skip {
		return InitResult{Skipped: true, Detail: "left the ORCH workspace untouched"}, nil
	}

	capabilities, err := c.Inspect(ctx, root)
	if err != nil {
		return InitResult{}, err
	}
	if capabilities.WorkspaceInitialized {
		return InitResult{Initialized: true, Detail: "an ORCH workspace already exists"}, nil
	}

	if _, _, err := c.run(ctx, root, MutateTimeout, "init"); err != nil {
		return InitResult{}, fmt.Errorf("%w: orch init: %w", ErrCommandFailed, err)
	}
	return InitResult{Initialized: true, Detail: "created the ORCH workspace"}, nil
}

// ListTeams reads ORCH's teams.
func (c *CLI) ListTeams(ctx context.Context, root string) ([]RemoteTeam, error) {
	stdout, stderr, err := c.run(ctx, root, InspectTimeout, "team", "list", "--json")
	if err != nil {
		return nil, c.entityError("team list", stdout, stderr, err)
	}

	var teams []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Status      string `json:"status"`
		LeadAgentID string `json:"lead_agent_id"`
		Members     []struct {
			AgentID string `json:"agent_id"`
		} `json:"members"`
	}
	if err := decode(stdout, &teams); err != nil {
		return nil, err
	}

	result := make([]RemoteTeam, 0, len(teams))
	for _, team := range teams {
		remote := RemoteTeam{
			ID:          team.ID,
			Name:        team.Name,
			Description: team.Description,
			Status:      team.Status,
			LeadAgentID: team.LeadAgentID,
		}
		for _, member := range team.Members {
			remote.MemberIDs = append(remote.MemberIDs, member.AgentID)
		}
		result = append(result, remote)
	}
	return result, nil
}

// ListAgents reads ORCH's agents.
func (c *CLI) ListAgents(ctx context.Context, root string) ([]RemoteAgent, error) {
	stdout, stderr, err := c.run(ctx, root, InspectTimeout, "agent", "list", "--json")
	if err != nil {
		return nil, c.entityError("agent list", stdout, stderr, err)
	}

	var agents []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Adapter string `json:"adapter"`
		Role    string `json:"role"`
		Status  string `json:"status"`
	}
	if err := decode(stdout, &agents); err != nil {
		return nil, err
	}

	result := make([]RemoteAgent, 0, len(agents))
	for _, a := range agents {
		result = append(result, RemoteAgent{
			ID: a.ID, Name: a.Name, Adapter: a.Adapter, Role: a.Role, Status: a.Status,
		})
	}
	return result, nil
}

// CreateAgent adds an agent to ORCH.
func (c *CLI) CreateAgent(ctx context.Context, root string, spec AgentSpec) (RemoteAgent, error) {
	args := []string{"--json", "agent", "add", spec.Name, "--adapter", spec.Adapter}
	if spec.Role != "" {
		args = append(args, "--role", spec.Role)
	}
	if spec.ApprovalPolicy != "" {
		args = append(args, "--approval-policy", spec.ApprovalPolicy)
	}

	stdout, stderr, err := c.run(ctx, root, MutateTimeout, args...)
	if err != nil {
		return RemoteAgent{}, c.entityError("agent add", stdout, stderr, err)
	}

	var created struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Adapter string `json:"adapter"`
		Role    string `json:"role"`
		Status  string `json:"status"`
	}
	if err := decode(stdout, &created); err != nil {
		return RemoteAgent{}, err
	}
	if created.ID == "" {
		return RemoteAgent{}, fmt.Errorf("%w: agent add returned no identifier", ErrMalformedOutput)
	}
	return RemoteAgent{ID: created.ID, Name: created.Name, Adapter: created.Adapter, Role: created.Role, Status: created.Status}, nil
}

// CreateTeam adds a team to ORCH.
//
// ORCH requires a lead agent, so callers create the agents first and pass one
// of them here.
func (c *CLI) CreateTeam(ctx context.Context, root string, spec TeamSpec) (RemoteTeam, error) {
	if spec.LeadAgentID == "" {
		return RemoteTeam{}, fmt.Errorf("%w: ORCH requires a lead agent to create team %q", ErrCapabilityMissing, spec.Name)
	}

	args := []string{"--json", "team", "create", spec.Name, "--lead", spec.LeadAgentID}
	if spec.Description != "" {
		args = append(args, "--description", spec.Description)
	}
	if len(spec.MemberAgentIDs) > 0 {
		args = append(args, "--members", strings.Join(spec.MemberAgentIDs, ","))
	}

	stdout, stderr, err := c.run(ctx, root, MutateTimeout, args...)
	if err != nil {
		return RemoteTeam{}, c.entityError("team create", stdout, stderr, err)
	}

	var created struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Status      string `json:"status"`
		LeadAgentID string `json:"lead_agent_id"`
	}
	if err := decode(stdout, &created); err != nil {
		return RemoteTeam{}, err
	}
	if created.ID == "" {
		return RemoteTeam{}, fmt.Errorf("%w: team create returned no identifier", ErrMalformedOutput)
	}
	return RemoteTeam{
		ID: created.ID, Name: created.Name, Description: created.Description,
		Status: created.Status, LeadAgentID: created.LeadAgentID,
	}, nil
}

// JoinTeam places an agent in a team.
func (c *CLI) JoinTeam(ctx context.Context, root, teamID, agentID string) error {
	stdout, stderr, err := c.run(ctx, root, MutateTimeout, "team", "join", teamID, agentID)
	if err != nil {
		return c.entityError("team join", stdout, stderr, err)
	}
	return nil
}

// DisableAgent stands an agent down. It is never removed: ORCH state that
// Foundry did not create is not Foundry's to delete.
func (c *CLI) DisableAgent(ctx context.Context, root, agentID string) error {
	stdout, stderr, err := c.run(ctx, root, MutateTimeout, "agent", "disable", agentID)
	if err != nil {
		return c.entityError("agent disable", stdout, stderr, err)
	}
	return nil
}

// run executes ORCH in a project directory, and reports stdout and stderr
// separately.
//
// The executor may or may not support separating the two streams: the
// system executor does (via exec.SplitExecutor), but a fake host that only
// implements the plain exec.Executor.Output method does not, and every
// existing test built on such a fake must keep working. In that fallback
// case, stdout carries Output's combined result exactly as before, and
// stderr is empty — that combined string was already what every caller
// parsed prior to this method returning two values, so nothing downstream
// regresses; it only stops happening for the real, split-capable executor.
func (c *CLI) run(ctx context.Context, root string, timeout time.Duration, args ...string) (stdout, stderr string, err error) {
	stageCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// ORCH resolves its workspace from the working directory and offers no
	// directory flag, so the command is run *in* the project root rather than
	// pointed at it.
	runner := exec.InDir(exec.WithTimeout(c.exec, timeout), root)

	if splitter, ok := runner.(exec.SplitExecutor); ok {
		result, runErr := splitter.Run(stageCtx, Binary, args...)
		return result.Stdout, result.Stderr, runErr
	}

	out, runErr := runner.Output(stageCtx, Binary, args...)
	return out, "", runErr
}

// entityError turns an ORCH failure into something actionable, recognising the
// uninitialized-workspace case ORCH reports in prose rather than in an exit
// code. It checks both streams: ORCH's own prose diagnostics have appeared on
// either one depending on the command, and a fallback (non-split) executor
// reports everything through stdout regardless.
func (c *CLI) entityError(command, stdout, stderr string, err error) error {
	if strings.Contains(stdout, "Not initialized") || strings.Contains(stderr, "Not initialized") {
		return fmt.Errorf("%w: run \"orch init\" in the project, or \"foundry orch init\"", ErrWorkspaceMissing)
	}
	if strings.TrimSpace(stderr) != "" {
		return fmt.Errorf("%w: %s: %w (stderr: %s)", ErrCommandFailed, command, err, preview(stderr))
	}
	return fmt.Errorf("%w: %s: %w", ErrCommandFailed, command, err)
}

// previewLimit bounds how much untrusted process output a diagnostic message
// ever quotes, so a malformed or hostile response cannot turn an error into a
// multi-megabyte dump.
const previewLimit = 200

// preview bounds and escapes untrusted output for an error message. Escaping
// (via strconv.Quote) is what keeps a control character or an embedded
// newline from corrupting the surrounding error text or a terminal.
func preview(s string) string {
	if len(s) > previewLimit {
		s = s[:previewLimit] + "…"
	}
	return strconv.Quote(s)
}

// decode parses ORCH JSON strictly: exactly one JSON value, optionally
// preceded by a status line ORCH sometimes writes before the document, and
// nothing else.
//
// A leading prefix is tolerated because ORCH is observed doing this on
// success (see TestDecodeToleratesALeadingStatusLine); trailing content
// never is. A second JSON document, Cobra/Commander usage text, or any other
// stray output after the first value is exactly the failure mode this
// function exists to catch — silently accepting it would let the caller
// build behaviour on whichever value happened to parse, or on a document
// that merely looks complete but is followed by more that was never meant to
// be there.
func decode(out string, target any) error {
	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return fmt.Errorf("%w: empty output", ErrMalformedOutput)
	}
	if len(trimmed) > MaxOutputBytes {
		return fmt.Errorf("%w: output exceeds %d bytes", ErrMalformedOutput, MaxOutputBytes)
	}

	body := trimmed
	if start := strings.IndexAny(trimmed, "[{"); start > 0 {
		body = trimmed[start:]
	}

	decoder := json.NewDecoder(strings.NewReader(body))
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("%w: %v (raw output: %s)", ErrMalformedOutput, err, preview(trimmed))
	}

	if remainder := strings.TrimSpace(body[decoder.InputOffset():]); remainder != "" {
		return fmt.Errorf("%w: unexpected trailing output after JSON: %s", ErrMalformedOutput, preview(remainder))
	}
	return nil
}

// parseCommands reads the command names out of an ORCH help listing.
func parseCommands(help string) []string {
	var commands []string
	seen := make(map[string]bool)

	inCommands := false
	for _, line := range strings.Split(help, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "Commands:") {
			inCommands = true
			continue
		}
		if !inCommands {
			continue
		}
		matches := commandPattern.FindStringSubmatch(line)
		if len(matches) != 2 {
			continue
		}
		if name := matches[1]; !seen[name] {
			seen[name] = true
			commands = append(commands, name)
		}
	}
	return commands
}

// parseAdapters reads the adapter names "orch agent add --help" advertises.
func parseAdapters(help string) []string {
	matches := adapterPattern.FindStringSubmatch(help)
	if len(matches) != 2 {
		return nil
	}

	var adapters []string
	for _, candidate := range strings.Split(strings.ReplaceAll(matches[1], "\n", " "), ",") {
		if name := strings.TrimSpace(candidate); name != "" {
			adapters = append(adapters, name)
		}
	}
	return adapters
}

func firstLine(out string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	return strings.TrimSpace(line)
}
