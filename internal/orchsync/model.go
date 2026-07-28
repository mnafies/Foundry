// Package orchsync owns Foundry's side of the ORCH integration: its
// configuration, mappings, plans and synchronisation state.
//
// The direction is one way. The Foundry organization is authoritative; ORCH is
// an execution backend Foundry drives. Changes made in ORCH are reported as
// drift and never imported, because two sources of truth is none.
package orchsync

import (
	"errors"
	"time"

	"github.com/mnafies/foundry/internal/orch"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/schema"
)

// Errors reported by the integration. Each names the corrective action.
var (
	ErrNotInitialized     = errors.New("orch integration is not initialized")
	ErrInvalidIntegration = errors.New("invalid orch integration")
	ErrPlanRequired       = errors.New("a synchronization plan is required")
	ErrPlanStale          = errors.New("synchronization plan is stale")
	ErrPlanConflict       = errors.New("synchronization plan contains unresolved conflicts")
	ErrApprovalRequired   = errors.New("synchronization requires --approve")
	ErrLocked             = errors.New("synchronization is locked")
	ErrDirtyWorkingTree   = errors.New("git working tree is not clean")
	ErrAdapterUnsupported = errors.New("provider adapter is not supported by orch")
	ErrPartialSync        = errors.New("synchronization was partial")
	ErrUnsafePath         = errors.New("unsafe integration path")
)

// Direction is the supported synchronisation direction.
const Direction = "foundry-to-orch"

// Config is .foundry/integrations/orch/config.yaml.
type Config struct {
	Version int  `yaml:"version" json:"version"`
	Enabled bool `yaml:"enabled" json:"enabled"`

	Binary          BinaryConfig    `yaml:"binary" json:"binary"`
	Workspace       WorkspaceConfig `yaml:"workspace" json:"workspace"`
	Synchronization SyncConfig      `yaml:"synchronization" json:"synchronization"`
	Mapping         MappingConfig   `yaml:"mapping" json:"mapping"`
	Execution       ExecutionConfig `yaml:"execution" json:"execution"`
}

// BinaryConfig names the orchestrator binary and the version floor.
type BinaryConfig struct {
	Name           string `yaml:"name" json:"name"`
	MinimumVersion string `yaml:"minimum_version" json:"minimum_version"`
}

// WorkspaceConfig locates ORCH's own directory.
type WorkspaceConfig struct {
	Mode          string `yaml:"mode" json:"mode"`
	OrchDirectory string `yaml:"orch_directory" json:"orch_directory"`
}

// SyncConfig holds the safety rules synchronisation runs under.
type SyncConfig struct {
	Direction                string `yaml:"direction" json:"direction"`
	Prune                    bool   `yaml:"prune" json:"prune"`
	RequireCleanGit          bool   `yaml:"require_clean_git" json:"require_clean_git"`
	RequireValidOrganization bool   `yaml:"require_valid_organization" json:"require_valid_organization"`
	RequirePlanBeforeApply   bool   `yaml:"require_plan_before_apply" json:"require_plan_before_apply"`
}

// MappingConfig decides how the organization is projected onto ORCH.
type MappingConfig struct {
	DepartmentsToTeams  bool   `yaml:"departments_to_teams" json:"departments_to_teams"`
	AgentsToAgents      bool   `yaml:"agents_to_agents" json:"agents_to_agents"`
	ReportingToMetadata bool   `yaml:"reporting_to_metadata" json:"reporting_to_metadata"`
	TerminatedAgents    string `yaml:"terminated_agents" json:"terminated_agents"`
	InactiveAgents      string `yaml:"inactive_agents" json:"inactive_agents"`
}

// ExecutionConfig is the standing refusal to act. Both stay false in this
// release: Foundry models the organization, it does not run it.
type ExecutionConfig struct {
	AllowProviderInvocation bool `yaml:"allow_provider_invocation" json:"allow_provider_invocation"`
	AllowTaskExecution      bool `yaml:"allow_task_execution" json:"allow_task_execution"`
}

// Treatments for agents that are not active.
const (
	TreatmentPreserve = "preserve"
	TreatmentSkip     = "skip"
	TreatmentDisable  = "disable"
)

// DefaultConfig is the integration a project starts with.
func DefaultConfig() Config {
	return Config{
		Version: schema.Version,
		Enabled: true,
		Binary:  BinaryConfig{Name: "orch", MinimumVersion: "1.0.0"},
		Workspace: WorkspaceConfig{
			Mode:          "project",
			OrchDirectory: ".orchestry",
		},
		Synchronization: SyncConfig{
			Direction:                Direction,
			Prune:                    false,
			RequireCleanGit:          true,
			RequireValidOrganization: true,
			RequirePlanBeforeApply:   true,
		},
		Mapping: MappingConfig{
			DepartmentsToTeams:  true,
			AgentsToAgents:      true,
			ReportingToMetadata: true,
			TerminatedAgents:    TreatmentPreserve,
			InactiveAgents:      TreatmentSkip,
		},
		Execution: ExecutionConfig{},
	}
}

// Integration lifecycle statuses.
const (
	StatusNotInitialized = "not_initialized"
	StatusInitialized    = "initialized"
	StatusDegraded       = "degraded"
	StatusReady          = "ready"
	StatusSynchronized   = "synchronized"
	StatusOutOfSync      = "out_of_sync"
	StatusConflict       = "conflict"
	StatusInvalid        = "invalid"
	StatusUnavailable    = "unavailable"
)

// State is .foundry/integrations/orch/state.yaml.
type State struct {
	Version int    `yaml:"version" json:"version"`
	Status  string `yaml:"status" json:"status"`

	OrchVersion string `yaml:"orch_version" json:"orch_version"`
	LastPlanID  string `yaml:"last_plan_id" json:"last_plan_id"`
	LastSyncID  string `yaml:"last_sync_id" json:"last_sync_id"`

	LastPlanAt *time.Time `yaml:"last_plan_at" json:"last_plan_at"`
	LastSyncAt *time.Time `yaml:"last_sync_at" json:"last_sync_at"`

	Synchronized Synchronized `yaml:"synchronized" json:"synchronized"`
	Drift        DriftState   `yaml:"drift" json:"drift"`

	UpdatedAt time.Time `yaml:"updated_at" json:"updated_at"`
}

// Synchronized records what was last pushed to ORCH.
type Synchronized struct {
	OrganizationID        string     `yaml:"organization_id" json:"organization_id"`
	OrganizationUpdatedAt *time.Time `yaml:"organization_updated_at" json:"organization_updated_at"`
	AgentCount            int        `yaml:"agent_count" json:"agent_count"`
	TeamCount             int        `yaml:"team_count" json:"team_count"`

	// Fingerprint is the desired-state hash at the moment of the last sync.
	Fingerprint string `yaml:"fingerprint" json:"fingerprint"`
}

// DriftState summarises the last drift assessment.
type DriftState struct {
	Status         string `yaml:"status" json:"status"`
	FoundryChanges int    `yaml:"foundry_changes" json:"foundry_changes"`
	OrchChanges    int    `yaml:"orch_changes" json:"orch_changes"`
}

// Drift classifications.
const (
	DriftUnknown       = "unknown"
	DriftInSync        = "in_sync"
	DriftFoundry       = "foundry_changed"
	DriftOrch          = "orch_changed"
	DriftBoth          = "both_changed"
	DriftMissingInOrch = "missing_in_orch"
	DriftExtraInOrch   = "extra_in_orch"
	DriftConflict      = "conflict"
)

// NewState is the state written at initialization.
func NewState(now time.Time) State {
	return State{
		Version:   schema.Version,
		Status:    StatusInitialized,
		Drift:     DriftState{Status: DriftUnknown},
		UpdatedAt: now.UTC(),
	}
}

// Mappings is .foundry/integrations/orch/mappings.yaml: the durable link
// between Foundry identities and ORCH identities.
//
// Identity is always carried by stable IDs. Display names are for humans and
// change; a mapping keyed on a name would duplicate an agent the day someone
// renames it.
type Mappings struct {
	Version        int            `yaml:"version" json:"version"`
	OrganizationID string         `yaml:"organization_id" json:"organization_id"`
	Teams          []TeamMapping  `yaml:"teams" json:"teams"`
	Agents         []AgentMapping `yaml:"agents" json:"agents"`
}

// Sync statuses for a single mapping.
const (
	MappingPending    = "pending"
	MappingSynced     = "synced"
	MappingSkipped    = "skipped"
	MappingTerminated = "terminated"
	MappingConflict   = "conflict"
	MappingFailed     = "failed"
)

// TeamMapping links a Foundry department to an ORCH team.
type TeamMapping struct {
	FoundryDepartmentID   string     `yaml:"foundry_department_id" json:"foundry_department_id"`
	FoundryDepartmentSlug string     `yaml:"foundry_department_slug" json:"foundry_department_slug"`
	OrchTeamID            string     `yaml:"orch_team_id" json:"orch_team_id"`
	OrchTeamName          string     `yaml:"orch_team_name" json:"orch_team_name"`
	SyncStatus            string     `yaml:"sync_status" json:"sync_status"`
	Fingerprint           string     `yaml:"fingerprint" json:"fingerprint"`
	LastSyncedAt          *time.Time `yaml:"last_synced_at" json:"last_synced_at"`
}

// AgentMapping links a Foundry agent to an ORCH agent.
type AgentMapping struct {
	FoundryAgentID   string     `yaml:"foundry_agent_id" json:"foundry_agent_id"`
	FoundryAgentSlug string     `yaml:"foundry_agent_slug" json:"foundry_agent_slug"`
	OrchAgentID      string     `yaml:"orch_agent_id" json:"orch_agent_id"`
	OrchAgentName    string     `yaml:"orch_agent_name" json:"orch_agent_name"`
	Provider         string     `yaml:"provider" json:"provider"`
	Adapter          string     `yaml:"adapter" json:"adapter"`
	Role             string     `yaml:"role" json:"role"`
	Team             string     `yaml:"team" json:"team"`
	SyncStatus       string     `yaml:"sync_status" json:"sync_status"`
	Fingerprint      string     `yaml:"fingerprint" json:"fingerprint"`
	LastSyncedAt     *time.Time `yaml:"last_synced_at" json:"last_synced_at"`
}

// NewMappings is the empty mapping file written at initialization.
func NewMappings(organizationID string) Mappings {
	return Mappings{
		Version:        schema.Version,
		OrganizationID: organizationID,
		Teams:          []TeamMapping{},
		Agents:         []AgentMapping{},
	}
}

// TeamFor finds a department's mapping.
func (m Mappings) TeamFor(departmentSlug string) (TeamMapping, bool) {
	for _, team := range m.Teams {
		if team.FoundryDepartmentSlug == departmentSlug {
			return team, true
		}
	}
	return TeamMapping{}, false
}

// AgentFor finds an agent's mapping by Foundry ID.
func (m Mappings) AgentFor(foundryAgentID string) (AgentMapping, bool) {
	for _, agent := range m.Agents {
		if agent.FoundryAgentID == foundryAgentID {
			return agent, true
		}
	}
	return AgentMapping{}, false
}

// Code returns the stable machine-readable code for an error, for JSON output.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNotInitialized):
		return "orch_integration_not_initialized"
	case errors.Is(err, ErrPlanRequired):
		return "plan_required"
	case errors.Is(err, ErrPlanStale):
		return "plan_stale"
	case errors.Is(err, ErrPlanConflict):
		return "plan_conflict"
	case errors.Is(err, ErrApprovalRequired):
		return "approval_required"
	case errors.Is(err, ErrLocked):
		return "synchronization_locked"
	case errors.Is(err, ErrDirtyWorkingTree):
		return "dirty_working_tree"
	case errors.Is(err, ErrAdapterUnsupported):
		return "provider_adapter_unsupported"
	case errors.Is(err, ErrPartialSync):
		return "partial_synchronization"
	case errors.Is(err, ErrUnsafePath):
		return "unsafe_orch_path"
	case errors.Is(err, orch.ErrBinaryNotFound):
		return "orch_unavailable"
	case errors.Is(err, orch.ErrUnsupportedVersion):
		return "unsupported_orch_version"
	case errors.Is(err, orch.ErrCapabilityMissing):
		return "orch_capability_missing"
	case errors.Is(err, orch.ErrWorkspaceMissing):
		return "orch_workspace_invalid"
	case errors.Is(err, orch.ErrMalformedOutput):
		return "orch_output_malformed"
	case errors.Is(err, orch.ErrCommandFailed):
		return "orch_command_failed"
	case errors.Is(err, organization.ErrNotInitialized), errors.Is(err, organization.ErrValidationFailed):
		return "organization_invalid"
	case errors.Is(err, runtime.ErrNotInitialized):
		return "runtime_not_initialized"
	case errors.Is(err, ErrInvalidIntegration):
		return "invalid_orch_integration"
	default:
		return "orch_error"
	}
}
