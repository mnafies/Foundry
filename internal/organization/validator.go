package organization

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/schema"
	"github.com/mnafies/foundry/internal/storage"
)

// Check is the verdict on one aspect of the organization.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// ValidationReport is the outcome of inspecting a whole organization.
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

// Failures returns the checks that did not pass.
func (r ValidationReport) Failures() []Check {
	var failures []Check
	for _, check := range r.Checks {
		if !check.OK {
			failures = append(failures, check)
		}
	}
	return failures
}

// FirstFailure summarises the first problem, for an error message.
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
	checkMetadata  = "Organization metadata"
	checkRoles     = "Role catalog"
	checkDeps      = "Departments"
	checkAgents    = "Agent registry"
	checkProviders = "Provider assignments"
	checkHierarchy = "Reporting hierarchy"
	checkCapacity  = "Capacity policy"
	checkLeaders   = "Leadership"
)

// Validate inspects the whole organization and reports per-aspect results.
//
// Like the runtime validator it never stops at the first problem, and it never
// panics on a hand-edited file: malformed YAML is a finding.
func (s *Service) Validate(ctx context.Context) ValidationReport {
	var report ValidationReport

	snapshot, err := s.Load()
	if err != nil {
		report.fail(checkMetadata, describe(err))
		return report
	}

	if !s.validateMetadata(&report, snapshot) {
		return report
	}
	s.validateCatalogs(&report, snapshot)
	s.validateAgents(&report, snapshot)
	return report
}

func (s *Service) validateMetadata(report *ValidationReport, snapshot Snapshot) bool {
	meta := snapshot.Organization

	if err := schemaCheck(meta.Version); err != nil {
		report.fail(checkMetadata, describe(err))
		return false
	}
	switch {
	case strings.TrimSpace(meta.Organization.ID) == "":
		report.fail(checkMetadata, "missing organization id")
		return false
	case strings.TrimSpace(meta.Organization.Name) == "":
		report.fail(checkMetadata, "missing organization name")
		return false
	case len([]rune(meta.Organization.Name)) > MaxNameLen:
		report.fail(checkMetadata, fmt.Sprintf("name exceeds %d characters", MaxNameLen))
		return false
	case len([]rune(meta.Organization.Mission)) > MaxMissionLen:
		report.fail(checkMetadata, fmt.Sprintf("mission exceeds %d characters", MaxMissionLen))
		return false
	case meta.Organization.CreatedAt.IsZero() || meta.Organization.UpdatedAt.IsZero():
		report.fail(checkMetadata, "missing timestamps")
		return false
	}

	// The organization belongs to one project; a mismatch means a copied
	// directory, which would silently attribute work to the wrong project.
	rt, err := s.runtime()
	if err != nil {
		report.fail(checkMetadata, describe(err))
		return false
	}
	if meta.Organization.ProjectID != rt.Project.ID {
		report.fail(checkMetadata, fmt.Sprintf("project id %q does not match the project's %q",
			meta.Organization.ProjectID, rt.Project.ID))
		return false
	}

	report.pass(checkMetadata, meta.Organization.ID)
	return true
}

func (s *Service) validateCatalogs(report *ValidationReport, snapshot Snapshot) {
	if err := department.Validate(snapshot.Departments); err != nil {
		report.fail(checkDeps, describe(err))
	} else {
		report.pass(checkDeps, fmt.Sprintf("%d departments", len(snapshot.Departments.Departments)))
	}

	if err := role.Validate(snapshot.Roles, snapshot.Departments); err != nil {
		report.fail(checkRoles, describe(err))
	} else {
		report.pass(checkRoles, fmt.Sprintf("%d roles", len(snapshot.Roles.Roles)))
	}
}

func (s *Service) validateAgents(report *ValidationReport, snapshot Snapshot) {
	roster := snapshot.Roster()

	// Provider assignments are checked in their own pass: an unsupported
	// provider also makes the agent record invalid, and reporting it only as a
	// malformed record would hide which of the two problems it is.
	providersOK := true
	for _, a := range snapshot.Agents {
		if _, err := agent.ParseProvider(string(a.Provider)); err != nil || !a.Provider.Concrete() {
			report.fail(checkProviders, fmt.Sprintf("%s has unsupported provider %q", a.Name, a.Provider))
			providersOK = false
			break
		}
	}
	if providersOK {
		report.pass(checkProviders, fmt.Sprintf("%d assignments", len(snapshot.Agents)))
	}

	ids := make(map[string]bool, len(snapshot.Agents))
	slugs := make(map[string]bool, len(snapshot.Agents))
	agentsOK := true

	for _, a := range snapshot.Agents {
		if err := agent.Validate(a); err != nil {
			report.fail(checkAgents, describe(err))
			agentsOK = false
			break
		}
		if ids[a.ID] {
			report.fail(checkAgents, "duplicate agent id "+a.ID)
			agentsOK = false
			break
		}
		ids[a.ID] = true

		if a.Employed() {
			if slugs[a.Slug] {
				report.fail(checkAgents, "duplicate active agent slug "+a.Slug)
				agentsOK = false
				break
			}
			slugs[a.Slug] = true
		}

		if _, ok := snapshot.Roles.Find(a.Role); !ok {
			report.fail(checkAgents, fmt.Sprintf("%s holds unknown role %q", a.Name, a.Role))
			agentsOK = false
			break
		}
		if _, ok := snapshot.Departments.BySlug(a.Department); !ok {
			report.fail(checkAgents, fmt.Sprintf("%s belongs to unknown department %q", a.Name, a.Department))
			agentsOK = false
			break
		}
	}

	if agentsOK {
		report.pass(checkAgents, fmt.Sprintf("%d agents", len(snapshot.Agents)))
	}

	s.validateHierarchy(report, snapshot, roster)
	s.validateCapacity(report, snapshot, roster)
	s.validateLeadership(report, snapshot, roster)
}

func (s *Service) validateHierarchy(report *ValidationReport, snapshot Snapshot, roster *agent.Roster) {
	for _, a := range snapshot.Agents {
		if a.ReportsTo == "" {
			continue
		}
		if a.ReportsTo == a.ID {
			report.fail(checkHierarchy, a.Name+" reports to itself")
			return
		}

		manager, ok := roster.ByID(a.ReportsTo)
		if !ok {
			report.fail(checkHierarchy, fmt.Sprintf("%s reports to unknown agent %q", a.Name, a.ReportsTo))
			return
		}
		// A terminated or suspended manager leaves reports without a chain of
		// command, which is a real organizational fault, not a cosmetic one.
		if manager.Status != agent.StatusActive && a.Employed() {
			report.fail(checkHierarchy, fmt.Sprintf("%s reports to %s, which is %s", a.Name, manager.Name, manager.Status))
			return
		}
		if position, ok := snapshot.Roles.Find(a.Role); ok && !position.AllowsManager(manager.Role) {
			report.fail(checkHierarchy, fmt.Sprintf("a %s may not report to a %s", a.Role, manager.Role))
			return
		}
	}

	if cycle := roster.DetectCycle(); cycle != "" {
		report.fail(checkHierarchy, "cycle detected: "+cycle)
		return
	}
	report.pass(checkHierarchy, "no cycles")
}

func (s *Service) validateCapacity(report *ValidationReport, snapshot Snapshot, roster *agent.Roster) {
	limit := snapshot.Organization.Policies.MaxActiveAgents
	switch {
	case limit < 1:
		report.fail(checkCapacity, fmt.Sprintf("max_active_agents is %d", limit))
	case limit > agent.MaxActiveAgentsHardCap:
		report.fail(checkCapacity, fmt.Sprintf("max_active_agents %d exceeds the hard cap of %d",
			limit, agent.MaxActiveAgentsHardCap))
	case roster.ActiveCount() > limit:
		report.fail(checkCapacity, fmt.Sprintf("%d active agents exceed the limit of %d", roster.ActiveCount(), limit))
	default:
		report.pass(checkCapacity, fmt.Sprintf("%d of %d active", roster.ActiveCount(), limit))
	}
}

func (s *Service) validateLeadership(report *ValidationReport, snapshot Snapshot, roster *agent.Roster) {
	leadership := snapshot.Organization.Leadership

	if leadership.Founder == "" {
		report.fail(checkLeaders, "no founder recorded")
		return
	}
	if leadership.CTOAgentID != "" {
		cto, ok := roster.ByID(leadership.CTOAgentID)
		if !ok {
			report.fail(checkLeaders, "cto_agent_id references unknown agent "+leadership.CTOAgentID)
			return
		}
		if cto.Status != agent.StatusActive {
			report.fail(checkLeaders, fmt.Sprintf("the recorded CTO %s is %s", cto.Name, cto.Status))
			return
		}
	}
	report.pass(checkLeaders, leadership.Founder)
}

// validateProspective checks the organization as it would be after a change,
// before any of it is written. It is what makes hiring and updating atomic in
// the sense that matters: an invalid outcome is never persisted.
func (s *Service) validateProspective(snapshot Snapshot, changed agent.Agent) error {
	next := make([]agent.Agent, 0, len(snapshot.Agents)+1)
	replaced := false

	for _, a := range snapshot.Agents {
		if a.ID == changed.ID {
			next = append(next, changed)
			replaced = true
			continue
		}
		next = append(next, a)
	}
	if !replaced {
		next = append(next, changed)
	}

	roster := agent.NewRoster(next)
	if cycle := roster.DetectCycle(); cycle != "" {
		return fmt.Errorf("%w: %s", agent.ErrReportingCycle, cycle)
	}
	if roster.ActiveCount() > snapshot.Organization.Policies.MaxActiveAgents {
		return fmt.Errorf("%w: %d active agents would exceed the limit of %d",
			ErrCapacityReached, roster.ActiveCount(), snapshot.Organization.Policies.MaxActiveAgents)
	}
	return nil
}

func (r *ValidationReport) pass(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: true, Detail: detail})
}

func (r *ValidationReport) fail(name, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, OK: false, Detail: detail})
}

// schemaCheck validates the organization file's schema version against the
// same central registry the rest of the runtime uses.
func schemaCheck(version int) error {
	return schema.Check("organization", version)
}

// describe turns an internal error into something an operator can act on.
func describe(err error) string {
	switch {
	case errors.Is(err, storage.ErrNotFound):
		return "file not found"
	case errors.Is(err, storage.ErrMalformed):
		return "malformed YAML"
	case errors.Is(err, storage.ErrUnsafePath), errors.Is(err, ErrUnsafePath):
		return "unsafe path in the organization directory"
	case errors.Is(err, ErrNotInitialized):
		return "not initialized — run \"foundry org init\""
	default:
		return err.Error()
	}
}
