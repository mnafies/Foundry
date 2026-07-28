package organization

import (
	"context"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/runtime"
)

// UpdateOptions carries only the fields an operator actually supplied. A nil
// pointer means "leave this alone", which is what lets one flag change one
// thing without disturbing the rest of an agent's record.
type UpdateOptions struct {
	Name       *string
	Slug       *string
	Provider   *string
	Department *string
	ReportsTo  *string
	Mission    *string
	Status     *string

	AddCapabilities        []string
	RemoveCapabilities     []string
	AddResponsibilities    []string
	RemoveResponsibilities []string

	ClearManager     bool
	AllowUnavailable bool
}

// UpdateResult reports a completed update.
type UpdateResult struct {
	Agent    agent.Agent `json:"agent"`
	Before   agent.Agent `json:"-"`
	Changes  []string    `json:"changes"`
	Warnings []string    `json:"warnings"`
}

// Update changes an agent's record.
//
// Everything is assembled and validated in memory first; the file is written
// only once the whole organization would still be valid, so a rejected update
// leaves no partial state.
func (s *Service) Update(ctx context.Context, reference string, opts UpdateOptions) (UpdateResult, error) {
	snapshot, err := s.Load()
	if err != nil {
		return UpdateResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return UpdateResult{}, err
	}

	roster := snapshot.Roster()
	current, ok := roster.Find(reference)
	if !ok {
		return UpdateResult{}, notFound(reference, roster)
	}

	result := UpdateResult{Before: current, Warnings: []string{}}
	updated := current

	if opts.Name != nil && *opts.Name != current.Name {
		updated.Name = strings.TrimSpace(*opts.Name)
		result.Changes = append(result.Changes, "name")
	}
	if opts.Slug != nil && *opts.Slug != current.Slug {
		slug := strings.TrimSpace(*opts.Slug)
		if !agent.ValidSlug(slug) {
			return UpdateResult{}, fmt.Errorf("%w: slug %q may contain only lowercase letters, digits and hyphens",
				agent.ErrInvalidAgent, slug)
		}
		if roster.SlugTaken(slug, current.ID) {
			return UpdateResult{}, fmt.Errorf("%w: %q is already used by an employed agent", ErrDuplicateSlug, slug)
		}
		updated.Slug = slug
		result.Changes = append(result.Changes, "slug")
	}
	if opts.Mission != nil && *opts.Mission != current.Mission {
		updated.Mission = strings.TrimSpace(*opts.Mission)
		result.Changes = append(result.Changes, "mission")
	}

	if opts.Department != nil && *opts.Department != current.Department {
		slug := strings.TrimSpace(*opts.Department)
		if _, ok := snapshot.Departments.BySlug(slug); !ok {
			return UpdateResult{}, fmt.Errorf("%w: %q (available: %s)",
				department.ErrNotFound, slug, strings.Join(snapshot.Departments.Slugs(), ", "))
		}
		updated.Department = slug
		result.Changes = append(result.Changes, "department")
	}

	if opts.Provider != nil {
		requested, err := agent.ParseProvider(*opts.Provider)
		if err != nil {
			return UpdateResult{}, err
		}
		position, _ := snapshot.Roles.Find(current.Role)
		selection, err := SelectProvider(requested, position.RecommendedProvider,
			snapshot.Organization.Policies.DefaultProvider, s.Available(ctx), opts.AllowUnavailable)
		if err != nil {
			return UpdateResult{}, err
		}
		if selection.Warning != "" {
			result.Warnings = append(result.Warnings, selection.Warning)
		}
		if selection.Provider != current.Provider {
			updated.Provider = selection.Provider
			updated.Adapter = agent.AdapterFor(selection.Provider)
			result.Changes = append(result.Changes, "provider")
		}
	}

	switch {
	case opts.ClearManager && current.ReportsTo != "":
		updated.ReportsTo = ""
		updated.ManagerRole = ""
		result.Changes = append(result.Changes, "manager")

	case opts.ReportsTo != nil && strings.TrimSpace(*opts.ReportsTo) != "":
		position, err := snapshot.Roles.Get(current.Role)
		if err != nil {
			return UpdateResult{}, err
		}
		manager, err := s.resolveManager(snapshot, position, current.ID, *opts.ReportsTo)
		if err != nil {
			return UpdateResult{}, err
		}
		if manager.ID != current.ReportsTo {
			updated.ReportsTo = manager.ID
			updated.ManagerRole = manager.Role
			result.Changes = append(result.Changes, "manager")
		}
	}

	if opts.Status != nil {
		status, err := agent.ParseStatus(*opts.Status)
		if err != nil {
			return UpdateResult{}, err
		}
		if err := agent.CanTransition(current.Status, status); err != nil {
			return UpdateResult{}, err
		}
		if status != current.Status {
			// Reactivating an agent must respect capacity, exactly as hiring does.
			if status == agent.StatusActive && !current.Counts() {
				if roster.ActiveCount() >= snapshot.Organization.Policies.MaxActiveAgents {
					return UpdateResult{}, fmt.Errorf("%w: %d of %d active agents",
						ErrCapacityReached, roster.ActiveCount(), snapshot.Organization.Policies.MaxActiveAgents)
				}
			}
			updated.Status = status
			result.Changes = append(result.Changes, "status")
		}
	}

	if len(opts.AddCapabilities) > 0 || len(opts.RemoveCapabilities) > 0 {
		next := agent.Remove(agent.Merge(current.Capabilities, opts.AddCapabilities), opts.RemoveCapabilities)
		if strings.Join(next, "\x00") != strings.Join(current.Capabilities, "\x00") {
			updated.Capabilities = next
			result.Changes = append(result.Changes, "capabilities")
		}
	}
	if len(opts.AddResponsibilities) > 0 || len(opts.RemoveResponsibilities) > 0 {
		next := agent.Remove(agent.Merge(current.Responsibilities, opts.AddResponsibilities), opts.RemoveResponsibilities)
		if strings.Join(next, "\x00") != strings.Join(current.Responsibilities, "\x00") {
			updated.Responsibilities = next
			result.Changes = append(result.Changes, "responsibilities")
		}
	}

	if len(result.Changes) == 0 {
		result.Agent = current
		return result, nil
	}

	// The identity and the founding date are never editable.
	updated.ID = current.ID
	updated.CreatedAt = current.CreatedAt
	updated.UpdatedAt = s.clock.Now().UTC()

	if err := agent.Validate(updated); err != nil {
		return UpdateResult{}, err
	}
	if err := s.validateProspective(snapshot, updated); err != nil {
		return UpdateResult{}, err
	}

	// The agent keeps the file it was hired into, so a rename rewrites one
	// file rather than leaving a second copy behind.
	if err := s.repo.SaveAgent(updated); err != nil {
		return UpdateResult{}, err
	}
	if err := s.touch(snapshot.Organization); err != nil {
		return UpdateResult{}, err
	}

	result.Agent = updated
	s.recordUpdate(rt, &result, snapshot)
	return result, nil
}

// recordUpdate writes memory entries for changes worth remembering. Renames
// and wording changes are not; who drives an agent and who it answers to are.
func (s *Service) recordUpdate(rt *runtime.Runtime, result *UpdateResult, snapshot Snapshot) {
	for _, change := range result.Changes {
		switch change {
		case "provider":
			s.remember(rt, &result.Warnings, memory.Decision, memory.Input{
				Title:   fmt.Sprintf("%s reassigned to %s", result.Agent.Name, result.Agent.Provider.Display()),
				Content: fmt.Sprintf("%s now runs on %s, previously %s.", result.Agent.Name, result.Agent.Provider.Display(), result.Before.Provider.Display()),
				Tags:    []string{"organization", "provider"},
				Source:  memory.SourceAgent,
			})
		case "manager":
			content := fmt.Sprintf("%s now reports to the founder directly.", result.Agent.Name)
			if result.Agent.ReportsTo != "" {
				if manager, ok := snapshot.Roster().ByID(result.Agent.ReportsTo); ok {
					content = fmt.Sprintf("%s now reports to %s (%s).", result.Agent.Name, manager.Name, manager.Role)
				}
			}
			s.remember(rt, &result.Warnings, memory.Decision, memory.Input{
				Title:   fmt.Sprintf("%s reporting line changed", result.Agent.Name),
				Content: content,
				Tags:    []string{"organization", "hierarchy"},
				Source:  memory.SourceAgent,
			})
		case "status":
			s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
				Title:   fmt.Sprintf("%s is now %s", result.Agent.Name, result.Agent.Status),
				Content: fmt.Sprintf("%s moved from %s to %s.", result.Agent.Name, result.Before.Status, result.Agent.Status),
				Tags:    []string{"organization", "lifecycle"},
				Source:  memory.SourceAgent,
			})
		}
	}
}

// TerminateOptions describes an agent's departure.
type TerminateOptions struct {
	Reason     string
	ReassignTo string

	// Force terminates a manager's active reports along with it, rather than
	// requiring them to be reassigned.
	Force bool
}

// TerminateResult reports a completed termination.
type TerminateResult struct {
	Agent      agent.Agent   `json:"agent"`
	Reassigned []agent.Agent `json:"reassigned,omitempty"`
	Terminated []agent.Agent `json:"terminated_reports,omitempty"`
	Warnings   []string      `json:"warnings"`
}

// Terminate ends an agent's employment.
//
// The agent file is preserved: an organization's history is part of its value,
// and a terminated agent is evidence of what was tried. Nothing is deleted.
func (s *Service) Terminate(ctx context.Context, reference string, opts TerminateOptions) (TerminateResult, error) {
	snapshot, err := s.Load()
	if err != nil {
		return TerminateResult{}, err
	}
	rt, err := s.runtime()
	if err != nil {
		return TerminateResult{}, err
	}

	roster := snapshot.Roster()
	current, ok := roster.Find(reference)
	if !ok {
		return TerminateResult{}, notFound(reference, roster)
	}
	if current.Status == agent.StatusTerminated {
		return TerminateResult{}, fmt.Errorf("%w: %s is already terminated", agent.ErrInvalidTransition, current.Name)
	}

	result := TerminateResult{Warnings: []string{}}
	reports := roster.ActiveReports(current.ID)

	var replacement *agent.Agent
	if strings.TrimSpace(opts.ReassignTo) != "" {
		candidate, ok := roster.Find(opts.ReassignTo)
		if !ok {
			return TerminateResult{}, fmt.Errorf("%w: no agent %q to reassign to", ErrAgentNotFound, opts.ReassignTo)
		}
		if candidate.ID == current.ID {
			return TerminateResult{}, fmt.Errorf("%w: cannot reassign reports to the agent being terminated", ErrManagerNotAllowed)
		}
		if candidate.Status != agent.StatusActive {
			return TerminateResult{}, fmt.Errorf("%w: %s is %s and cannot take on reports",
				ErrManagerNotAllowed, candidate.Name, candidate.Status)
		}
		replacement = &candidate
	}

	if len(reports) > 0 && replacement == nil && !opts.Force {
		names := make([]string, 0, len(reports))
		for _, r := range reports {
			names = append(names, r.Name)
		}
		return TerminateResult{}, fmt.Errorf(
			"%w: cannot terminate %s while %d active agent(s) report to it (%s); use --reassign-to <agent>",
			ErrActiveReports, current.Name, len(reports), strings.Join(names, ", "))
	}

	now := s.clock.Now().UTC()

	// Reports are moved before their manager leaves, so the hierarchy is never
	// briefly pointing at a terminated agent.
	for _, report := range reports {
		moved := report
		if replacement != nil {
			position, err := snapshot.Roles.Get(report.Role)
			if err != nil {
				return TerminateResult{}, err
			}
			if _, err := s.resolveManager(snapshot, position, report.ID, replacement.ID); err != nil {
				return TerminateResult{}, fmt.Errorf("reassigning %s: %w", report.Name, err)
			}
			moved.ReportsTo = replacement.ID
			moved.ManagerRole = replacement.Role
		} else {
			moved.ReportsTo = ""
			moved.ManagerRole = ""
		}
		moved.UpdatedAt = now

		if err := s.repo.SaveAgent(moved); err != nil {
			return TerminateResult{}, err
		}
		result.Reassigned = append(result.Reassigned, moved)
	}

	terminated := current
	terminated.Status = agent.StatusTerminated
	terminated.UpdatedAt = now
	if err := s.repo.SaveAgent(terminated); err != nil {
		return TerminateResult{}, err
	}
	result.Agent = terminated

	// Leadership must never point at someone who has left.
	organization := snapshot.Organization
	if organization.Leadership.CTOAgentID == current.ID {
		organization.Leadership.CTOAgentID = ""
		if replacement != nil && replacement.Role == "cto" {
			organization.Leadership.CTOAgentID = replacement.ID
		}
		result.Warnings = append(result.Warnings, "organization leadership reference cleared")
	}
	organization.Organization.UpdatedAt = now
	if err := s.repo.SaveOrganization(organization); err != nil {
		return TerminateResult{}, err
	}

	reason := strings.TrimSpace(opts.Reason)
	if reason == "" {
		reason = "no reason recorded"
	}
	s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
		Title:   fmt.Sprintf("%s terminated", current.Name),
		Content: fmt.Sprintf("%s (%s, %s) was terminated: %s. The agent file is preserved for history.", current.Name, current.Role, current.Provider.Display(), reason),
		Tags:    []string{"organization", "termination"},
		Source:  memory.SourceAgent,
	})
	s.updateContext(rt, &result.Warnings)

	return result, nil
}

// Show returns one agent with its manager and direct reports.
type Detail struct {
	Agent          agent.Agent   `json:"agent"`
	Manager        *agent.Agent  `json:"manager,omitempty"`
	DirectReports  []agent.Agent `json:"direct_reports"`
	DepartmentName string        `json:"department_name"`
	RoleName       string        `json:"role_name"`
	File           string        `json:"file"`
}

// Show resolves an agent by ID or slug.
func (s *Service) Show(reference string) (Detail, error) {
	snapshot, err := s.Load()
	if err != nil {
		return Detail{}, err
	}

	roster := snapshot.Roster()
	found, ok := roster.Find(reference)
	if !ok {
		return Detail{}, notFound(reference, roster)
	}

	detail := Detail{
		Agent:          found,
		DirectReports:  roster.DirectReports(found.ID),
		DepartmentName: snapshot.Departments.Name(found.Department),
		RoleName:       found.Role,
		File:           s.repo.AgentFile(found),
	}
	if position, ok := snapshot.Roles.Find(found.Role); ok {
		detail.RoleName = position.Name
	}
	if found.ReportsTo != "" {
		if manager, ok := roster.ByID(found.ReportsTo); ok {
			detail.Manager = &manager
		}
	}
	return detail, nil
}

// Filter narrows a listing.
type Filter struct {
	Role       string
	Department string
	Provider   string
	Status     string
}

// List returns the agents matching a filter, in deterministic order.
func (s *Service) List(filter Filter) ([]agent.Agent, error) {
	snapshot, err := s.Load()
	if err != nil {
		return nil, err
	}

	if filter.Provider != "" {
		if _, err := agent.ParseProvider(filter.Provider); err != nil {
			return nil, err
		}
	}
	if filter.Status != "" {
		if _, err := agent.ParseStatus(filter.Status); err != nil {
			return nil, err
		}
	}

	matches := make([]agent.Agent, 0, len(snapshot.Agents))
	for _, a := range snapshot.Agents {
		switch {
		case filter.Role != "" && a.Role != filter.Role:
		case filter.Department != "" && a.Department != filter.Department:
		case filter.Provider != "" && string(a.Provider) != filter.Provider:
		case filter.Status != "" && string(a.Status) != filter.Status:
		default:
			matches = append(matches, a)
		}
	}

	agent.Sort(matches)
	return matches, nil
}

// notFound builds an actionable "no such agent" error.
func notFound(reference string, roster *agent.Roster) error {
	if roster.Len() == 0 {
		return fmt.Errorf("%w: %q — no agents have been hired yet; run \"foundry org hire <role>\"",
			ErrAgentNotFound, reference)
	}
	return fmt.Errorf("%w: %q — run \"foundry org list\" to see the roster", ErrAgentNotFound, reference)
}
