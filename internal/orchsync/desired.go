package orchsync

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/role"
)

// Provider-to-adapter mapping, verified against ORCH 1.0.31, whose
// "orch agent add --help" advertises: claude, opencode, codex, cursor, pi,
// grok, antigravity, shell.
//
// Gemini has no ORCH adapter. ORCH will accept the string without complaint —
// it does not validate the value — which is exactly why Foundry checks against
// the advertised list instead. A silently accepted adapter that cannot run is
// worse than a refusal.
var providerAdapters = map[agent.Provider]string{
	agent.ProviderClaude: "claude",
	agent.ProviderCodex:  "codex",
	agent.ProviderShell:  "shell",
	agent.ProviderGemini: "gemini",
}

// AdapterFor returns the ORCH adapter for a Foundry provider.
func AdapterFor(provider agent.Provider) (string, bool) {
	adapter, ok := providerAdapters[provider]
	return adapter, ok
}

// ApprovalPolicy is the approval mode Foundry gives every synchronised agent.
//
// "manual" is deliberate: this release synchronises an organization, it does
// not authorise work. An agent that could act unattended the moment it existed
// would be a surprise nobody asked for.
const ApprovalPolicy = "manual"

// DesiredTeam is a team the organization implies.
type DesiredTeam struct {
	DepartmentID   string
	DepartmentSlug string
	Name           string
	Description    string

	// LeadFoundryAgentID is the agent ORCH will be given as team lead. ORCH
	// requires one, so a team without a candidate cannot be created.
	LeadFoundryAgentID string

	MemberFoundryAgentIDs []string
}

// DesiredAgent is an agent the organization implies.
type DesiredAgent struct {
	FoundryID  string
	Slug       string
	Name       string
	Role       string
	Department string
	Provider   agent.Provider
	Adapter    string
	RoleText   string
	ReportsTo  string
	Terminated bool
	Active     bool
}

// Desired is the whole projection of a Foundry organization onto ORCH.
type Desired struct {
	OrganizationID string
	Teams          []DesiredTeam
	Agents         []DesiredAgent

	// Inactive and Terminated agents are carried so a plan can say what it is
	// deliberately not doing, rather than silently omitting them.
	Inactive   []DesiredAgent
	Terminated []DesiredAgent
}

// BuildDesired projects an organization onto ORCH's model.
//
// The rules, all deliberate:
//
//   - Only active agents become ORCH agents.
//   - Only departments that actually hold an active agent become teams; an
//     empty team is org-chart decoration, not execution structure.
//   - A team's lead is the department's own manager when it has one, and
//     otherwise the first agent in deterministic order — ORCH refuses to
//     create a team without a lead.
//   - Terminated and inactive agents are reported, never created.
func BuildDesired(snapshot organization.Snapshot, config Config) Desired {
	desired := Desired{OrganizationID: snapshot.Organization.Organization.ID}

	all := append([]agent.Agent(nil), snapshot.Agents...)
	agent.Sort(all)

	byDepartment := make(map[string][]DesiredAgent)
	for _, a := range all {
		projected := projectAgent(a, snapshot)

		switch {
		case a.Status == agent.StatusTerminated:
			desired.Terminated = append(desired.Terminated, projected)
			continue
		case a.Status != agent.StatusActive:
			desired.Inactive = append(desired.Inactive, projected)
			continue
		}

		desired.Agents = append(desired.Agents, projected)
		byDepartment[a.Department] = append(byDepartment[a.Department], projected)
	}

	if !config.Mapping.DepartmentsToTeams {
		return desired
	}

	// Departments are walked in their declared order so the plan is stable.
	for _, department := range snapshot.Departments.Departments {
		members := byDepartment[department.Slug]
		if len(members) == 0 {
			continue
		}

		team := DesiredTeam{
			DepartmentID:   department.ID,
			DepartmentSlug: department.Slug,
			Name:           department.Name,
			Description:    department.Mission,
		}
		for _, member := range members {
			team.MemberFoundryAgentIDs = append(team.MemberFoundryAgentIDs, member.FoundryID)
		}
		team.LeadFoundryAgentID = chooseLead(members, snapshot)
		desired.Teams = append(desired.Teams, team)
	}
	return desired
}

// chooseLead picks a team lead: a manager if the department has one, otherwise
// the first member in deterministic order.
func chooseLead(members []DesiredAgent, snapshot organization.Snapshot) string {
	for _, member := range members {
		if position, ok := snapshot.Roles.Find(member.Role); ok && position.ManagesAgents {
			return member.FoundryID
		}
	}
	if len(members) > 0 {
		return members[0].FoundryID
	}
	return ""
}

// projectAgent turns a Foundry agent into its ORCH-facing shape.
func projectAgent(a agent.Agent, snapshot organization.Snapshot) DesiredAgent {
	adapter, _ := AdapterFor(a.Provider)

	return DesiredAgent{
		FoundryID:  a.ID,
		Slug:       a.Slug,
		Name:       a.Name,
		Role:       a.Role,
		Department: a.Department,
		Provider:   a.Provider,
		Adapter:    adapter,
		RoleText:   roleText(a, snapshot),
		ReportsTo:  a.ReportsTo,
		Terminated: a.Status == agent.StatusTerminated,
		Active:     a.Status == agent.StatusActive,
	}
}

// roleText is the role description ORCH stores for an agent.
//
// It carries mission, responsibilities, capabilities, working rules and the
// reporting line — everything an execution backend needs to brief the agent,
// and nothing that could identify a credential.
func roleText(a agent.Agent, snapshot organization.Snapshot) string {
	var out strings.Builder

	if a.Mission != "" {
		out.WriteString(a.Mission + "\n\n")
	}

	position, _ := snapshot.Roles.Find(a.Role)
	fmt.Fprintf(&out, "Role: %s (%s)\n", displayRole(position, a.Role), a.Role)
	fmt.Fprintf(&out, "Department: %s\n", snapshot.Departments.Name(a.Department))

	if a.ReportsTo != "" {
		if manager, ok := snapshot.Roster().ByID(a.ReportsTo); ok {
			fmt.Fprintf(&out, "Reports to: %s (%s)\n", manager.Name, manager.Role)
		}
	} else {
		out.WriteString("Reports to: the founder\n")
	}

	if len(a.Responsibilities) > 0 {
		out.WriteString("\nResponsibilities:\n")
		for _, responsibility := range a.Responsibilities {
			fmt.Fprintf(&out, "- %s\n", responsibility)
		}
	}
	if len(a.Capabilities) > 0 {
		fmt.Fprintf(&out, "\nCapabilities: %s\n", strings.Join(a.Capabilities, ", "))
	}

	out.WriteString("\nWorking rules:\n")
	fmt.Fprintf(&out, "- Tests required: %s\n", yesNo(a.WorkingRules.RequireTests))
	fmt.Fprintf(&out, "- Review required: %s\n", yesNo(a.WorkingRules.RequireReview))
	fmt.Fprintf(&out, "- Direct changes to main: %s\n", yesNo(a.WorkingRules.AllowDirectMainChanges))

	return strings.TrimSpace(out.String())
}

func displayRole(position role.Role, fallback string) string {
	if position.Name != "" {
		return position.Name
	}
	return fallback
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

// Fingerprint is the canonical hash of the desired state.
//
// It covers only what a synchronisation would actually write — identities,
// names, adapters, roles, team membership — and deliberately excludes
// timestamps, which change without changing anything material. That is what
// makes a stored plan detectably stale rather than merely old.
func (d Desired) Fingerprint() string {
	var canonical strings.Builder

	canonical.WriteString("organization:" + d.OrganizationID + "\n")

	agents := append([]DesiredAgent(nil), d.Agents...)
	sort.Slice(agents, func(i, j int) bool { return agents[i].FoundryID < agents[j].FoundryID })
	for _, a := range agents {
		fmt.Fprintf(&canonical, "agent:%s|%s|%s|%s|%s|%s\n",
			a.FoundryID, a.Slug, a.Name, a.Adapter, a.Department, a.RoleText)
	}

	teams := append([]DesiredTeam(nil), d.Teams...)
	sort.Slice(teams, func(i, j int) bool { return teams[i].DepartmentSlug < teams[j].DepartmentSlug })
	for _, team := range teams {
		members := append([]string(nil), team.MemberFoundryAgentIDs...)
		sort.Strings(members)
		fmt.Fprintf(&canonical, "team:%s|%s|%s|%s\n",
			team.DepartmentSlug, team.Name, team.LeadFoundryAgentID, strings.Join(members, ","))
	}

	sum := sha256.Sum256([]byte(canonical.String()))
	return hex.EncodeToString(sum[:])
}

// fingerprintAgent hashes one agent's synchronised shape, for per-mapping
// drift detection.
func fingerprintAgent(a DesiredAgent) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		a.FoundryID, a.Slug, a.Name, a.Adapter, a.Department, a.RoleText,
	}, "|")))
	return hex.EncodeToString(sum[:])[:16]
}

// fingerprintTeam hashes one team's synchronised shape.
func fingerprintTeam(t DesiredTeam) string {
	members := append([]string(nil), t.MemberFoundryAgentIDs...)
	sort.Strings(members)

	sum := sha256.Sum256([]byte(strings.Join([]string{
		t.DepartmentSlug, t.Name, t.Description, t.LeadFoundryAgentID, strings.Join(members, ","),
	}, "|")))
	return hex.EncodeToString(sum[:])[:16]
}
