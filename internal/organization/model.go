// Package organization manages a project's persistent AI organization: who it
// employs, how they are structured, and the policies they work under.
//
// The organization lives beside the rest of the runtime, in
// .foundry/organization/, and is an optional extension of schema version 1: a
// project without one remains valid.
package organization

import (
	"errors"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/schema"
)

// The organization aggregates the role and department models; these aliases
// keep its own signatures readable without hiding where the types come from.
type (
	RoleCatalog    = role.Catalog
	DepartmentFile = department.File
)

// Limits on organization fields.
const (
	MaxNameLen    = 120
	MaxMissionLen = 4000

	// DefaultMaxAgents is the capacity a new organization starts with.
	DefaultMaxAgents = 20
)

// Status is the organization's lifecycle state.
type Status string

// Organization statuses.
const (
	StatusActive   Status = "active"
	StatusPaused   Status = "paused"
	StatusArchived Status = "archived"
)

// Founder identity types. Foundry manages AI engineers; the founder is the
// human the organization answers to.
const (
	FounderHuman = "human"
)

// File is the contents of organization.yaml.
type File struct {
	Version      int        `yaml:"version" json:"version"`
	Organization Meta       `yaml:"organization" json:"organization"`
	Leadership   Leadership `yaml:"leadership" json:"leadership"`
	Policies     Policies   `yaml:"policies" json:"policies"`
}

// Meta identifies the organization and ties it to its project.
type Meta struct {
	ID        string    `yaml:"id" json:"id"`
	Name      string    `yaml:"name" json:"name"`
	ProjectID string    `yaml:"project_id" json:"project_id"`
	Mission   string    `yaml:"mission" json:"mission"`
	Status    Status    `yaml:"status" json:"status"`
	CreatedAt time.Time `yaml:"created_at" json:"created_at"`
	UpdatedAt time.Time `yaml:"updated_at" json:"updated_at"`
}

// Leadership records who the organization answers to.
type Leadership struct {
	Founder    string `yaml:"founder" json:"founder"`
	CTOAgentID string `yaml:"cto_agent_id" json:"cto_agent_id"`
}

// Policies are the organization-wide rules every agent inherits.
type Policies struct {
	// DefaultProvider may be "auto": unlike an agent's provider, the
	// organization default is a standing instruction rather than a record of a
	// choice already made.
	DefaultProvider agent.Provider `yaml:"default_provider" json:"default_provider"`

	RequireReview   bool `yaml:"require_review" json:"require_review"`
	RequireTests    bool `yaml:"require_tests" json:"require_tests"`
	MaxActiveAgents int  `yaml:"max_active_agents" json:"max_active_agents"`
}

// New builds organization metadata for a freshly initialized project.
func New(id, name, projectID, mission string, policies Policies, now time.Time) File {
	return File{
		Version: schema.Version,
		Organization: Meta{
			ID:        id,
			Name:      strings.TrimSpace(name),
			ProjectID: projectID,
			Mission:   strings.TrimSpace(mission),
			Status:    StatusActive,
			CreatedAt: now.UTC(),
			UpdatedAt: now.UTC(),
		},
		Leadership: Leadership{Founder: FounderHuman},
		Policies:   policies,
	}
}

// DefaultPolicies are the rules a new organization starts with: review and
// tests required, capacity bounded, provider chosen per hire.
func DefaultPolicies() Policies {
	return Policies{
		DefaultProvider: agent.ProviderAuto,
		RequireReview:   true,
		RequireTests:    true,
		MaxActiveAgents: DefaultMaxAgents,
	}
}

// DefaultName is the organization name derived from a project name.
func DefaultName(projectName string) string {
	projectName = strings.TrimSpace(projectName)
	if projectName == "" {
		return "AI Engineering"
	}
	return projectName + " AI Engineering"
}

// DefaultMission is the mission derived from a project name.
func DefaultMission(projectName string) string {
	projectName = strings.TrimSpace(projectName)
	if projectName == "" {
		return "Build and maintain this project."
	}
	return "Build and maintain " + projectName + "."
}

// Snapshot is the whole organization, loaded once.
//
// Every command works from a snapshot rather than re-reading files: it is what
// makes validation, chart rendering and hiring see one consistent state.
type Snapshot struct {
	Organization File
	Roles        RoleCatalog
	Departments  DepartmentFile
	Agents       []agent.Agent
}

// Roster indexes the snapshot's agents for hierarchy questions.
func (s Snapshot) Roster() *agent.Roster { return agent.NewRoster(s.Agents) }

// ActiveAgents returns the agents currently consuming capacity.
func (s Snapshot) ActiveAgents() []agent.Agent {
	var active []agent.Agent
	for _, a := range s.Agents {
		if a.Counts() {
			active = append(active, a)
		}
	}
	agent.Sort(active)
	return active
}

// ErrNotInitialized reports a project with no organization yet.
var ErrNotInitialized = errors.New("organization is not initialized")
