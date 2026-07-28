package orchsync

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/orch"
	"github.com/mnafies/foundry/internal/schema"
)

// Operation types a plan can contain.
const (
	OpCreateTeam    = "create_team"
	OpUpdateTeam    = "update_team"
	OpPreserveTeam  = "preserve_team"
	OpCreateAgent   = "create_agent"
	OpUpdateAgent   = "update_agent"
	OpDisableAgent  = "disable_agent"
	OpPreserveAgent = "preserve_agent"
	OpSkipAgent     = "skip_agent"
	OpConflict      = "conflict"
)

// Operation is one step of a synchronisation.
type Operation struct {
	Sequence int    `yaml:"sequence" json:"sequence"`
	Type     string `yaml:"type" json:"type"`

	FoundryID   string `yaml:"foundry_id" json:"foundry_id"`
	FoundrySlug string `yaml:"foundry_slug" json:"foundry_slug"`
	TargetName  string `yaml:"target_name" json:"target_name"`
	OrchID      string `yaml:"orch_id,omitempty" json:"orch_id,omitempty"`

	Adapter string `yaml:"adapter,omitempty" json:"adapter,omitempty"`
	Team    string `yaml:"team,omitempty" json:"team,omitempty"`

	Reason      string `yaml:"reason" json:"reason"`
	Guidance    string `yaml:"guidance,omitempty" json:"guidance,omitempty"`
	Destructive bool   `yaml:"destructive" json:"destructive"`
}

// Applies reports whether an operation mutates ORCH.
func (o Operation) Applies() bool {
	switch o.Type {
	case OpCreateTeam, OpUpdateTeam, OpCreateAgent, OpUpdateAgent, OpDisableAgent:
		return true
	default:
		return false
	}
}

// Summary counts a plan's operations.
type Summary struct {
	Create   int `yaml:"create" json:"create"`
	Update   int `yaml:"update" json:"update"`
	Preserve int `yaml:"preserve" json:"preserve"`
	Skip     int `yaml:"skip" json:"skip"`
	Conflict int `yaml:"conflict" json:"conflict"`
}

// Plan is a complete, reviewable synchronisation proposal.
//
// It is written to disk so that applying is a separate, deliberate act on
// something a human has read — and so a plan can be proven stale before it is
// allowed to touch anything.
type Plan struct {
	Version        int       `yaml:"version" json:"version"`
	ID             string    `yaml:"id" json:"id"`
	CreatedAt      time.Time `yaml:"created_at" json:"created_at"`
	OrganizationID string    `yaml:"organization_id" json:"organization_id"`
	OrchVersion    string    `yaml:"orch_version" json:"orch_version"`

	// Fingerprint is the desired state this plan was built from. Applying
	// checks it again: if the organization has moved on, the plan is refused.
	Fingerprint string `yaml:"fingerprint" json:"fingerprint"`

	Summary    Summary     `yaml:"summary" json:"summary"`
	Operations []Operation `yaml:"operations" json:"operations"`
}

// HasConflicts reports whether the plan cannot be applied as it stands.
func (p Plan) HasConflicts() bool { return p.Summary.Conflict > 0 }

// Applicable returns the operations that would mutate ORCH.
func (p Plan) Applicable() []Operation {
	var applicable []Operation
	for _, operation := range p.Operations {
		if operation.Applies() {
			applicable = append(applicable, operation)
		}
	}
	return applicable
}

// BuildPlan compares the desired organization with ORCH's actual state and the
// stored mappings, and produces a deterministic set of operations.
//
// Nothing here mutates anything: planning is a pure function of three inputs,
// which is what makes it safe to run at any time and reproducible in review.
func BuildPlan(id string, now time.Time, desired Desired, mappings Mappings,
	remote RemoteState, capabilities orch.Capabilities) Plan {

	plan := Plan{
		Version:        schema.Version,
		ID:             id,
		CreatedAt:      now.UTC(),
		OrganizationID: desired.OrganizationID,
		OrchVersion:    capabilities.Version,
		Fingerprint:    desired.Fingerprint(),
	}

	sequence := 0
	next := func() int { sequence++; return sequence }

	// Agents come first: ORCH cannot create a team without a lead agent, so
	// the order here is a hard requirement of the backend, not a preference.
	for _, a := range desired.Agents {
		operation := planAgent(a, mappings, remote, capabilities)
		operation.Sequence = next()
		plan.Operations = append(plan.Operations, operation)
	}

	// Inactive agents are reported, never created.
	for _, a := range desired.Inactive {
		plan.Operations = append(plan.Operations, Operation{
			Sequence:    next(),
			Type:        OpSkipAgent,
			FoundryID:   a.FoundryID,
			FoundrySlug: a.Slug,
			TargetName:  a.Name,
			Adapter:     a.Adapter,
			Reason:      "the Foundry agent is not active",
		})
	}

	// Terminated agents keep their mapping and are never recreated.
	for _, a := range desired.Terminated {
		operation := Operation{
			Sequence:    next(),
			Type:        OpSkipAgent,
			FoundryID:   a.FoundryID,
			FoundrySlug: a.Slug,
			TargetName:  a.Name,
			Adapter:     a.Adapter,
			Reason:      "the Foundry agent is terminated; its mapping is preserved",
		}
		// An agent that was synchronised and has since been terminated is
		// stood down in ORCH rather than deleted.
		if mapping, ok := mappings.AgentFor(a.FoundryID); ok && mapping.OrchAgentID != "" && remote.HasAgent(mapping.OrchAgentID) {
			operation.Type = OpDisableAgent
			operation.OrchID = mapping.OrchAgentID
			operation.Reason = "the Foundry agent is terminated; standing the ORCH agent down"
		}
		plan.Operations = append(plan.Operations, operation)
	}

	for _, team := range desired.Teams {
		operation := planTeam(team, mappings, remote)
		operation.Sequence = next()
		plan.Operations = append(plan.Operations, operation)
	}

	plan.Summary = summarize(plan.Operations)
	return plan
}

// planAgent decides what to do about one active agent.
func planAgent(a DesiredAgent, mappings Mappings, remote RemoteState, capabilities orch.Capabilities) Operation {
	operation := Operation{
		FoundryID:   a.FoundryID,
		FoundrySlug: a.Slug,
		TargetName:  a.Name,
		Adapter:     a.Adapter,
		Team:        a.Department,
	}

	// A provider ORCH cannot drive is a conflict, never a silent substitution.
	if a.Adapter == "" || (len(capabilities.Adapters) > 0 && !capabilities.SupportsAdapter(a.Adapter)) {
		operation.Type = OpConflict
		operation.Reason = fmt.Sprintf("ORCH has no %q adapter for provider %q", a.Adapter, a.Provider)
		operation.Guidance = fmt.Sprintf(
			"reassign the agent to a provider ORCH supports (%s) with \"foundry org update %s --provider <provider>\", then re-plan",
			strings.Join(capabilities.Adapters, ", "), a.Slug)
		return operation
	}

	mapping, mapped := mappings.AgentFor(a.FoundryID)
	switch {
	case !mapped || mapping.OrchAgentID == "":
		operation.Type = OpCreateAgent
		operation.Reason = "no ORCH agent mapping exists"

	case !remote.HasAgent(mapping.OrchAgentID):
		operation.Type = OpCreateAgent
		operation.Reason = "the mapped ORCH agent no longer exists"

	case mapping.Fingerprint != fingerprintAgent(a):
		operation.Type = OpUpdateAgent
		operation.OrchID = mapping.OrchAgentID
		operation.Reason = "the Foundry agent changed since the last synchronization"

	default:
		operation.Type = OpPreserveAgent
		operation.OrchID = mapping.OrchAgentID
		operation.Reason = "already synchronized"
	}
	return operation
}

// planTeam decides what to do about one department.
func planTeam(team DesiredTeam, mappings Mappings, remote RemoteState) Operation {
	operation := Operation{
		Type:        OpCreateTeam,
		FoundryID:   team.DepartmentID,
		FoundrySlug: team.DepartmentSlug,
		TargetName:  team.Name,
	}

	mapping, mapped := mappings.TeamFor(team.DepartmentSlug)
	switch {
	case !mapped || mapping.OrchTeamID == "":
		operation.Reason = "no ORCH team mapping exists"
	case !remote.HasTeam(mapping.OrchTeamID):
		operation.Reason = "the mapped ORCH team no longer exists"
	case mapping.Fingerprint != fingerprintTeam(team):
		operation.Type = OpUpdateTeam
		operation.OrchID = mapping.OrchTeamID
		operation.Reason = "the department changed since the last synchronization"
	default:
		operation.Type = OpPreserveTeam
		operation.OrchID = mapping.OrchTeamID
		operation.Reason = "already synchronized"
	}
	return operation
}

func summarize(operations []Operation) Summary {
	var summary Summary
	for _, operation := range operations {
		switch operation.Type {
		case OpCreateTeam, OpCreateAgent:
			summary.Create++
		case OpUpdateTeam, OpUpdateAgent, OpDisableAgent:
			summary.Update++
		case OpPreserveTeam, OpPreserveAgent:
			summary.Preserve++
		case OpSkipAgent:
			summary.Skip++
		case OpConflict:
			summary.Conflict++
		}
	}
	return summary
}

// RemoteState is ORCH's observed state, indexed for planning.
type RemoteState struct {
	Teams  []orch.RemoteTeam  `json:"teams"`
	Agents []orch.RemoteAgent `json:"agents"`

	teamIDs  map[string]bool
	agentIDs map[string]bool
}

// NewRemoteState indexes what ORCH reported.
func NewRemoteState(teams []orch.RemoteTeam, agents []orch.RemoteAgent) RemoteState {
	state := RemoteState{
		Teams:    teams,
		Agents:   agents,
		teamIDs:  make(map[string]bool, len(teams)),
		agentIDs: make(map[string]bool, len(agents)),
	}
	for _, team := range teams {
		state.teamIDs[team.ID] = true
	}
	for _, a := range agents {
		state.agentIDs[a.ID] = true
	}
	return state
}

// HasTeam and HasAgent report whether ORCH still holds an entity.
func (r RemoteState) HasTeam(id string) bool  { return r.teamIDs[id] }
func (r RemoteState) HasAgent(id string) bool { return r.agentIDs[id] }

// AgentNames lists ORCH agent names, sorted, for drift reporting.
func (r RemoteState) AgentNames() []string {
	names := make([]string, 0, len(r.Agents))
	for _, a := range r.Agents {
		names = append(names, a.Name)
	}
	sort.Strings(names)
	return names
}
