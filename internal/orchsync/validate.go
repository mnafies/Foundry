package orchsync

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/schema"
	"github.com/mnafies/foundry/internal/storage"
)

// Check is the verdict on one aspect of the integration.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// ValidationReport is the outcome of inspecting the integration.
type ValidationReport struct {
	Checks []Check `json:"checks"`
}

// Valid reports whether every check passed.
func (r ValidationReport) Valid() bool {
	for _, check := range r.Checks {
		if !check.OK {
			return false
		}
	}
	return len(r.Checks) > 0
}

// FirstFailure summarises the first problem.
func (r ValidationReport) FirstFailure() string {
	for _, check := range r.Checks {
		if !check.OK {
			return check.Name + ": " + check.Detail
		}
	}
	return ""
}

// Check names, in report order.
const (
	checkRuntime      = "Runtime"
	checkOrganization = "Organization"
	checkConfig       = "Integration configuration"
	checkStateFile    = "Synchronization state"
	checkBinary       = "ORCH binary"
	checkWorkspace    = "ORCH workspace"
	checkTeamMaps     = "Team mappings"
	checkAgentMaps    = "Agent mappings"
)

// Validate inspects the whole integration.
//
// A missing ORCH binary is a failure unless the integration has explicitly
// recorded itself as degraded: an integration that claims to be ready while
// its backend is absent would be lying.
func (s *Service) Validate(ctx context.Context) ValidationReport {
	var report ValidationReport

	rt, err := s.runtime()
	if err != nil {
		report.fail(checkRuntime, describe(err))
		return report
	}
	report.pass(checkRuntime, rt.Project.Name)

	snapshot, err := s.organization(ctx, true)
	if err != nil {
		report.fail(checkOrganization, describe(err))
		return report
	}
	report.pass(checkOrganization, snapshot.Organization.Organization.ID)

	initialized, err := s.Initialized()
	switch {
	case err != nil:
		report.fail(checkConfig, describe(err))
		return report
	case !initialized:
		report.fail(checkConfig, "not initialized — run \"foundry orch init\"")
		return report
	}

	config, ok := s.validateConfig(&report)
	if !ok {
		return report
	}
	state, ok := s.validateState(&report, snapshot)
	if !ok {
		return report
	}

	s.validateBackend(ctx, &report, config, state)
	s.validateMappings(&report, snapshot)
	return report
}

func (s *Service) validateConfig(report *ValidationReport) (Config, bool) {
	config, err := s.repo.LoadConfig()
	if err != nil {
		report.fail(checkConfig, describe(err))
		return Config{}, false
	}
	if err := schema.Check("orch integration configuration", config.Version); err != nil {
		report.fail(checkConfig, describe(err))
		return Config{}, false
	}
	if config.Synchronization.Direction != Direction {
		report.fail(checkConfig, fmt.Sprintf("direction %q is not supported; only %q is",
			config.Synchronization.Direction, Direction))
		return Config{}, false
	}
	// The workspace path is attacker-influenced once a project is cloned.
	if _, err := s.repo.Layout().WorkspacePath(config); err != nil {
		report.fail(checkConfig, describe(err))
		return Config{}, false
	}
	if config.Execution.AllowProviderInvocation || config.Execution.AllowTaskExecution {
		report.fail(checkConfig, "execution is enabled, but this release never invokes providers or runs tasks")
		return Config{}, false
	}

	report.pass(checkConfig, fmt.Sprintf("schema v%d, %s", config.Version, config.Synchronization.Direction))
	return config, true
}

func (s *Service) validateState(report *ValidationReport, snapshot organization.Snapshot) (State, bool) {
	state, err := s.repo.LoadState()
	if err != nil {
		report.fail(checkStateFile, describe(err))
		return State{}, false
	}
	if err := schema.Check("orch integration state", state.Version); err != nil {
		report.fail(checkStateFile, describe(err))
		return State{}, false
	}
	if state.UpdatedAt.IsZero() {
		report.fail(checkStateFile, "missing updated_at")
		return State{}, false
	}
	// The integration belongs to one organization; a mismatch means a copied
	// directory, which would attribute work to the wrong company.
	if state.Synchronized.OrganizationID != "" &&
		state.Synchronized.OrganizationID != snapshot.Organization.Organization.ID {
		report.fail(checkStateFile, fmt.Sprintf("organization %q does not match the project's %q",
			state.Synchronized.OrganizationID, snapshot.Organization.Organization.ID))
		return State{}, false
	}

	report.pass(checkStateFile, state.Status)
	return state, true
}

func (s *Service) validateBackend(ctx context.Context, report *ValidationReport, config Config, state State) {
	degraded := state.Status == StatusDegraded || state.Status == StatusUnavailable

	capabilities, err := s.Capabilities(ctx)
	if err != nil {
		if degraded {
			report.pass(checkBinary, "unavailable, and the integration is recorded as degraded")
			report.pass(checkWorkspace, "not checked while degraded")
			return
		}
		report.fail(checkBinary, describe(err))
		return
	}
	if !capabilities.Available {
		report.fail(checkBinary, "ORCH did not answer")
		return
	}
	report.pass(checkBinary, capabilities.Version)

	if !capabilities.Teams || !capabilities.Agents {
		report.fail(checkWorkspace, "ORCH does not expose the team and agent commands Foundry needs")
		return
	}
	if !capabilities.WorkspaceInitialized {
		if degraded {
			report.pass(checkWorkspace, "not initialized, and the integration is recorded as degraded")
			return
		}
		report.fail(checkWorkspace, "no ORCH workspace in this project — run \"foundry orch init\"")
		return
	}
	report.pass(checkWorkspace, config.Workspace.OrchDirectory)
}

func (s *Service) validateMappings(report *ValidationReport, snapshot organization.Snapshot) {
	mappings, err := s.repo.LoadMappings()
	if err != nil {
		report.fail(checkTeamMaps, describe(err))
		return
	}
	if err := schema.Check("orch mappings", mappings.Version); err != nil {
		report.fail(checkTeamMaps, describe(err))
		return
	}
	if mappings.OrganizationID != "" && mappings.OrganizationID != snapshot.Organization.Organization.ID {
		report.fail(checkTeamMaps, "the mappings belong to another organization")
		return
	}

	seen := make(map[string]string)
	for _, mapping := range mappings.Teams {
		if _, ok := snapshot.Departments.BySlug(mapping.FoundryDepartmentSlug); !ok {
			report.fail(checkTeamMaps, "mapping references unknown department "+mapping.FoundryDepartmentSlug)
			return
		}
		if mapping.OrchTeamID == "" {
			continue
		}
		if owner, duplicate := seen[mapping.OrchTeamID]; duplicate {
			report.fail(checkTeamMaps, fmt.Sprintf("ORCH team %s is mapped by both %s and %s",
				mapping.OrchTeamID, owner, mapping.FoundryDepartmentSlug))
			return
		}
		seen[mapping.OrchTeamID] = mapping.FoundryDepartmentSlug
	}
	report.pass(checkTeamMaps, fmt.Sprintf("%d mapped", len(mappings.Teams)))

	roster := snapshot.Roster()
	seenAgents := make(map[string]string)
	for _, mapping := range mappings.Agents {
		if _, ok := roster.ByID(mapping.FoundryAgentID); !ok {
			report.fail(checkAgentMaps, "mapping references unknown agent "+mapping.FoundryAgentID)
			return
		}
		if mapping.Provider != "" {
			if _, ok := AdapterFor(providerOf(mapping.Provider)); !ok {
				report.fail(checkAgentMaps, fmt.Sprintf("%s uses provider %q, which has no ORCH adapter",
					mapping.FoundryAgentSlug, mapping.Provider))
				return
			}
		}
		if mapping.OrchAgentID == "" {
			continue
		}
		if owner, duplicate := seenAgents[mapping.OrchAgentID]; duplicate {
			report.fail(checkAgentMaps, fmt.Sprintf("ORCH agent %s is mapped by both %s and %s",
				mapping.OrchAgentID, owner, mapping.FoundryAgentSlug))
			return
		}
		seenAgents[mapping.OrchAgentID] = mapping.FoundryAgentSlug
	}
	report.pass(checkAgentMaps, fmt.Sprintf("%d mapped", len(mappings.Agents)))
}

func (r *ValidationReport) pass(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: true, Detail: detail})
}

func (r *ValidationReport) fail(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: false, Detail: detail})
}

// describe turns an internal error into something an operator can act on.
func describe(err error) string {
	switch {
	case errors.Is(err, storage.ErrNotFound):
		return "file not found"
	case errors.Is(err, storage.ErrMalformed):
		return "malformed YAML"
	case errors.Is(err, storage.ErrUnsafePath), errors.Is(err, ErrUnsafePath):
		return "unsafe path in the integration configuration"
	case errors.Is(err, ErrNotInitialized):
		return "not initialized — run \"foundry orch init\""
	case errors.Is(err, runtime.ErrNotInitialized):
		return "no Foundry runtime — run \"foundry runtime init\""
	case errors.Is(err, organization.ErrNotInitialized):
		return "no organization — run \"foundry org init\""
	default:
		return trimError(err.Error())
	}
}

// trimError keeps an error message readable in a report column.
func trimError(message string) string {
	const limit = 200
	if len(message) <= limit {
		return message
	}
	return message[:limit-1] + "…"
}

// providerOf converts a stored provider string back to its typed form.
func providerOf(value string) agent.Provider {
	return agent.Provider(strings.ToLower(strings.TrimSpace(value)))
}
