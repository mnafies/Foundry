// Package orch is Foundry's boundary with the ORCH orchestrator.
//
// Everything Foundry knows about how to talk to ORCH lives here: the adapter
// interface, the capability inspector, and the CLI implementation. The rest of
// Foundry depends on the interface, never on the command line, which is what
// makes synchronisation testable without ORCH installed and what will let a
// second orchestrator be added without touching the integration domain.
//
// Nothing in this package executes a task, invokes a provider, or reads a
// credential.
package orch

import (
	"context"
	"errors"
)

// MinimumVersion is the oldest ORCH this adapter is written against. The
// commands and flags below were verified against 1.0.31.
const MinimumVersion = "1.0.0"

// Errors reported by the ORCH boundary. Each says what to do next.
var (
	ErrBinaryNotFound     = errors.New("orch binary not found")
	ErrUnsupportedVersion = errors.New("unsupported orch version")
	ErrCapabilityMissing  = errors.New("required orch capability missing")
	ErrWorkspaceMissing   = errors.New("orch workspace is not initialized")
	ErrMalformedOutput    = errors.New("orch output could not be parsed")
	ErrCommandFailed      = errors.New("orch command failed")
)

// Capabilities is what this machine's ORCH can actually do.
//
// It is discovered by asking ORCH, never assumed from a version string: the
// same version can be built with different features, and a help text is the
// only honest source for which flags exist.
type Capabilities struct {
	// Available reports whether the binary was found and answered.
	Available bool `json:"available"`

	// Version is the reported ORCH version.
	Version string `json:"version"`

	// WorkspaceInitialized reports whether this project has an ORCH workspace.
	// ORCH refuses most subcommands without one, including their help text.
	WorkspaceInitialized bool `json:"workspace_initialized"`

	// Commands lists the top-level subcommands ORCH advertises.
	Commands []string `json:"commands"`

	// Adapters lists the provider adapters "orch agent add" advertises. ORCH
	// does not validate the value it is given, so this list is what Foundry
	// checks against rather than what ORCH will accept.
	Adapters []string `json:"adapters"`

	// Teams and Agents report whether the entity commands Foundry needs exist.
	Teams  bool `json:"teams"`
	Agents bool `json:"agents"`

	// Goals and Tasks exist in ORCH but are deliberately unused by Foundry in
	// this release; they are reported so status can say so.
	Goals bool `json:"goals"`
	Tasks bool `json:"tasks"`
}

// Supports reports whether a top-level command is available.
func (c Capabilities) Supports(command string) bool {
	for _, candidate := range c.Commands {
		if candidate == command {
			return true
		}
	}
	return false
}

// SupportsAdapter reports whether ORCH advertises a provider adapter.
func (c Capabilities) SupportsAdapter(adapter string) bool {
	for _, candidate := range c.Adapters {
		if candidate == adapter {
			return true
		}
	}
	return false
}

// Ready reports whether ORCH can be synchronised against right now.
func (c Capabilities) Ready() bool {
	return c.Available && c.WorkspaceInitialized && c.Teams && c.Agents
}

// RemoteTeam is a team as ORCH reports it.
type RemoteTeam struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Status      string   `json:"status"`
	LeadAgentID string   `json:"lead_agent_id"`
	MemberIDs   []string `json:"member_ids"`
}

// RemoteAgent is an agent as ORCH reports it.
type RemoteAgent struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Adapter string `json:"adapter"`
	Role    string `json:"role"`
	Status  string `json:"status"`
}

// AgentSpec is the agent Foundry wants ORCH to hold.
//
// It carries no credentials and no model selection: Foundry decides who exists
// and what they are for; how a provider authenticates is the provider's own
// business.
type AgentSpec struct {
	Name    string
	Adapter string
	Role    string

	// ApprovalPolicy is deliberately conservative. Foundry does not execute
	// work in this release, and an agent that could act without approval would
	// be a surprise waiting to happen.
	ApprovalPolicy string
}

// TeamSpec is the team Foundry wants ORCH to hold.
type TeamSpec struct {
	Name        string
	Description string

	// LeadAgentID is required by ORCH: a team cannot exist without a lead, so
	// agents are always created before the teams that contain them.
	LeadAgentID string

	MemberAgentIDs []string
}

// InitSpec describes workspace initialization.
type InitSpec struct {
	// Skip requests that the ORCH workspace be left alone entirely.
	Skip bool
}

// InitResult reports what initialization did.
type InitResult struct {
	Initialized bool   `json:"initialized"`
	Skipped     bool   `json:"skipped"`
	Detail      string `json:"detail,omitempty"`
}

// Adapter is Foundry's view of an orchestrator.
//
// It is deliberately small and entirely non-destructive except where a caller
// explicitly creates or updates: there is no delete, no prune, and no task or
// goal surface, because Foundry does not own those decisions yet.
type Adapter interface {
	// Inspect discovers what this orchestrator can do in a project.
	Inspect(ctx context.Context, root string) (Capabilities, error)

	// Initialize prepares the orchestrator's own workspace.
	Initialize(ctx context.Context, root string, spec InitSpec) (InitResult, error)

	// ListTeams and ListAgents read the orchestrator's current state.
	ListTeams(ctx context.Context, root string) ([]RemoteTeam, error)
	ListAgents(ctx context.Context, root string) ([]RemoteAgent, error)

	// CreateAgent and CreateTeam add entities. Agents come first: a team
	// cannot be created without a lead agent.
	CreateAgent(ctx context.Context, root string, spec AgentSpec) (RemoteAgent, error)
	CreateTeam(ctx context.Context, root string, spec TeamSpec) (RemoteTeam, error)

	// JoinTeam places an existing agent in an existing team.
	JoinTeam(ctx context.Context, root, teamID, agentID string) error

	// DisableAgent stands an agent down without removing it, which is how a
	// Foundry agent that is no longer active is reflected.
	DisableAgent(ctx context.Context, root, agentID string) error
}
