// Package role holds the catalog of jobs a Foundry project can hire for.
//
// A role is a job description: what the position is responsible for, which
// department it belongs to, which provider suits it, and who may manage it.
// Hiring reads the catalog; it never switches on a role key, so adding a role
// is a data change rather than a code change.
package role

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/schema"
)

// Errors reported by this package.
var (
	ErrInvalidCatalog = errors.New("invalid role catalog")
	ErrNotFound       = errors.New("role not found")
)

// Limits on role fields.
const (
	MaxKeyLen         = 80
	MaxNameLen        = 120
	MaxDescriptionLen = 4000
	MaxEntries        = 200
)

// Status is a role's lifecycle state.
type Status string

// Role statuses.
const (
	StatusActive     Status = "active"
	StatusDeprecated Status = "deprecated"
)

// Role is one job description.
type Role struct {
	Key         string `yaml:"key" json:"key"`
	Name        string `yaml:"name" json:"name"`
	Description string `yaml:"description" json:"description"`

	// Department is the slug an agent hired into this role joins by default.
	Department string `yaml:"department" json:"department"`

	// RecommendedProvider is the engine that suits the work. It is a
	// recommendation, not a requirement: an explicit --provider always wins.
	RecommendedProvider agent.Provider `yaml:"recommended_provider" json:"recommended_provider"`

	Responsibilities []string `yaml:"responsibilities" json:"responsibilities"`
	Capabilities     []string `yaml:"capabilities" json:"capabilities"`

	// AllowedManagers lists the role keys that may manage this role. Empty
	// means the role reports to the founder only.
	AllowedManagers []string `yaml:"allowed_managers" json:"allowed_managers"`

	ManagesAgents bool   `yaml:"manages_agents" json:"manages_agents"`
	ReviewRole    bool   `yaml:"review_role" json:"review_role"`
	Status        Status `yaml:"status" json:"status"`
}

// Catalog is the contents of roles.yaml.
type Catalog struct {
	Version int    `yaml:"version" json:"version"`
	Roles   []Role `yaml:"roles" json:"roles"`
}

// Built-in role keys.
const (
	KeyCTO                = "cto"
	KeyArchitect          = "architect"
	KeyEngineeringManager = "engineering-manager"
	KeyBackend            = "backend"
	KeyFrontend           = "frontend"
	KeyConnector          = "connector"
	KeyScanner            = "scanner"
	KeySecurity           = "security"
	KeyQA                 = "qa"
	KeyDevOps             = "devops"
	KeyProduct            = "product"
	KeyReviewer           = "reviewer"
	KeyDocumentation      = "documentation"
)

// leadership lists the roles that may manage engineering work. Naming it once
// keeps the catalog readable and the relationships consistent.
var leadership = []string{KeyCTO, KeyArchitect, KeyEngineeringManager}

// BuiltIn returns the role catalog every organization starts with.
func BuiltIn() Catalog {
	roles := []Role{
		{
			Key:                 KeyCTO,
			Name:                "Chief Technology Officer",
			Description:         "Owns technical direction and the health of the engineering organization.",
			Department:          department.SlugExecutive,
			RecommendedProvider: agent.ProviderClaude,
			Responsibilities: []string{
				"Set and defend technical direction",
				"Approve architectural decisions and their records",
				"Keep the organization within its constitution",
			},
			Capabilities:    []string{"planning", "architecture", "review", "decision-making"},
			AllowedManagers: nil,
			ManagesAgents:   true,
			ReviewRole:      true,
			Status:          StatusActive,
		},
		{
			Key:                 KeyArchitect,
			Name:                "Software Architect",
			Description:         "Owns system structure and the decisions that are expensive to reverse.",
			Department:          department.SlugArchitecture,
			RecommendedProvider: agent.ProviderClaude,
			Responsibilities: []string{
				"Define and document system structure",
				"Record architectural decisions",
				"Review changes that alter boundaries",
			},
			Capabilities:    []string{"architecture", "design", "review", "documentation"},
			AllowedManagers: []string{KeyCTO},
			ManagesAgents:   true,
			ReviewRole:      true,
			Status:          StatusActive,
		},
		{
			Key:                 KeyEngineeringManager,
			Name:                "Engineering Manager",
			Description:         "Coordinates engineering delivery and keeps work unblocked.",
			Department:          department.SlugEngineering,
			RecommendedProvider: agent.ProviderClaude,
			Responsibilities: []string{
				"Sequence and assign engineering work",
				"Keep delivery predictable and unblocked",
				"Ensure quality gates are respected",
			},
			Capabilities:    []string{"planning", "coordination", "review"},
			AllowedManagers: []string{KeyCTO, KeyArchitect},
			ManagesAgents:   true,
			ReviewRole:      true,
			Status:          StatusActive,
		},
		{
			Key:                 KeyBackend,
			Name:                "Backend Engineer",
			Description:         "Implements server-side capabilities and their tests.",
			Department:          department.SlugEngineering,
			RecommendedProvider: agent.ProviderCodex,
			Responsibilities: []string{
				"Implement backend features",
				"Maintain domain and application logic",
				"Add deterministic tests",
			},
			Capabilities:    []string{"coding", "testing", "debugging"},
			AllowedManagers: leadership,
			ManagesAgents:   false,
			ReviewRole:      false,
			Status:          StatusActive,
		},
		{
			Key:                 KeyFrontend,
			Name:                "Frontend Engineer",
			Description:         "Implements the user-facing surface and its tests.",
			Department:          department.SlugEngineering,
			RecommendedProvider: agent.ProviderCodex,
			Responsibilities: []string{
				"Implement user-facing features",
				"Keep the interface accessible and responsive",
				"Add deterministic tests",
			},
			Capabilities:    []string{"coding", "testing", "ui"},
			AllowedManagers: leadership,
			ManagesAgents:   false,
			ReviewRole:      false,
			Status:          StatusActive,
		},
		{
			Key:                 KeyConnector,
			Name:                "Integration Engineer",
			Description:         "Builds and maintains integrations with external systems.",
			Department:          department.SlugEngineering,
			RecommendedProvider: agent.ProviderCodex,
			Responsibilities: []string{
				"Implement integrations with external services",
				"Handle failure, retry and rate limiting deliberately",
				"Keep credentials out of the codebase",
			},
			Capabilities:    []string{"coding", "integration", "testing"},
			AllowedManagers: leadership,
			ManagesAgents:   false,
			ReviewRole:      false,
			Status:          StatusActive,
		},
		{
			Key:                 KeyScanner,
			Name:                "Scanner Engineer",
			Description:         "Builds analysis and scanning capabilities.",
			Department:          department.SlugEngineering,
			RecommendedProvider: agent.ProviderCodex,
			Responsibilities: []string{
				"Implement scanning and analysis capabilities",
				"Keep findings accurate and explainable",
				"Add deterministic tests over fixtures",
			},
			Capabilities:    []string{"coding", "analysis", "testing"},
			AllowedManagers: leadership,
			ManagesAgents:   false,
			ReviewRole:      false,
			Status:          StatusActive,
		},
		{
			Key:                 KeySecurity,
			Name:                "Security Engineer",
			Description:         "Finds and prevents vulnerabilities before they ship.",
			Department:          department.SlugSecurity,
			RecommendedProvider: agent.ProviderClaude,
			Responsibilities: []string{
				"Review changes for security impact",
				"Validate untrusted input handling",
				"Keep secrets out of the repository",
			},
			Capabilities:    []string{"security", "review", "threat-modelling"},
			AllowedManagers: leadership,
			ManagesAgents:   false,
			ReviewRole:      true,
			Status:          StatusActive,
		},
		{
			Key:                 KeyQA,
			Name:                "QA Engineer",
			Description:         "Proves the product works and keeps the quality gates meaningful.",
			Department:          department.SlugQA,
			RecommendedProvider: agent.ProviderGemini,
			Responsibilities: []string{
				"Design and maintain test coverage",
				"Reproduce and characterise defects",
				"Keep quality gates deterministic",
			},
			Capabilities:    []string{"testing", "analysis", "automation"},
			AllowedManagers: leadership,
			ManagesAgents:   false,
			ReviewRole:      true,
			Status:          StatusActive,
		},
		{
			Key:                 KeyDevOps,
			Name:                "DevOps Engineer",
			Description:         "Runs the build, release and operational surface of the product.",
			Department:          department.SlugDevOps,
			RecommendedProvider: agent.ProviderCodex,
			Responsibilities: []string{
				"Maintain build and release pipelines",
				"Keep local and deployed environments equivalent",
				"Own observability and operational readiness",
			},
			Capabilities:    []string{"ci-cd", "containers", "automation"},
			AllowedManagers: leadership,
			ManagesAgents:   false,
			ReviewRole:      false,
			Status:          StatusActive,
		},
		{
			Key:                 KeyProduct,
			Name:                "Product Manager",
			Description:         "Decides what to build and why, and keeps the product definition honest.",
			Department:          department.SlugProduct,
			RecommendedProvider: agent.ProviderClaude,
			Responsibilities: []string{
				"Maintain the product definition and its scope",
				"Sequence work by user value",
				"Keep non-goals explicit",
			},
			Capabilities:    []string{"product", "planning", "writing"},
			AllowedManagers: []string{KeyCTO},
			ManagesAgents:   false,
			ReviewRole:      false,
			Status:          StatusActive,
		},
		{
			Key:                 KeyReviewer,
			Name:                "Code Reviewer",
			Description:         "Reviews changes for correctness, clarity and adherence to project rules.",
			Department:          department.SlugQA,
			RecommendedProvider: agent.ProviderClaude,
			Responsibilities: []string{
				"Review changes before they land",
				"Enforce the project constitution in practice",
				"Report findings with evidence, not opinion",
			},
			Capabilities:    []string{"review", "analysis", "testing"},
			AllowedManagers: leadership,
			ManagesAgents:   false,
			ReviewRole:      true,
			Status:          StatusActive,
		},
		{
			Key:                 KeyDocumentation,
			Name:                "Technical Writer",
			Description:         "Keeps the project understandable to people who did not build it.",
			Department:          department.SlugDocumentation,
			RecommendedProvider: agent.ProviderGemini,
			Responsibilities: []string{
				"Keep README and architecture documents current",
				"Document decisions and their reasoning",
				"Write for the reader who arrives tomorrow",
			},
			Capabilities: []string{"writing", "documentation", "review"},
			// Product decides what to document but does not manage agents;
			// the writer answers to engineering leadership.
			AllowedManagers: []string{KeyCTO, KeyEngineeringManager},
			ManagesAgents:   false,
			ReviewRole:      false,
			Status:          StatusActive,
		},
	}
	return Catalog{Version: schema.Version, Roles: roles}
}

// Find looks a role up by key.
func (c Catalog) Find(key string) (Role, bool) {
	for _, r := range c.Roles {
		if r.Key == key {
			return r, true
		}
	}
	return Role{}, false
}

// Get returns a role or an actionable error listing what is available.
func (c Catalog) Get(key string) (Role, error) {
	if r, ok := c.Find(key); ok {
		return r, nil
	}
	return Role{}, fmt.Errorf("%w: %q (available: %s)", ErrNotFound, key, strings.Join(c.Keys(), ", "))
}

// Keys lists every role key, sorted.
func (c Catalog) Keys() []string {
	keys := make([]string, 0, len(c.Roles))
	for _, r := range c.Roles {
		keys = append(keys, r.Key)
	}
	sort.Strings(keys)
	return keys
}

// AllowsManager reports whether a role may be managed by an agent holding
// managerRole. A role with no allowed managers reports to the founder only.
func (r Role) AllowsManager(managerRole string) bool {
	for _, allowed := range r.AllowedManagers {
		if allowed == managerRole {
			return true
		}
	}
	return false
}

// Validate checks a catalog read from disk against the departments that exist.
func Validate(c Catalog, departments department.File) error {
	if err := schema.Check("role catalog", c.Version); err != nil {
		return err
	}
	if len(c.Roles) == 0 {
		return fmt.Errorf("%w: no roles defined", ErrInvalidCatalog)
	}
	if len(c.Roles) > MaxEntries {
		return fmt.Errorf("%w: more than %d roles", ErrInvalidCatalog, MaxEntries)
	}

	keys := make(map[string]bool, len(c.Roles))
	for _, r := range c.Roles {
		switch {
		case strings.TrimSpace(r.Key) == "" || len([]rune(r.Key)) > MaxKeyLen:
			return fmt.Errorf("%w: role key is empty or exceeds %d characters", ErrInvalidCatalog, MaxKeyLen)
		case keys[r.Key]:
			return fmt.Errorf("%w: duplicate role key %q", ErrInvalidCatalog, r.Key)
		case strings.TrimSpace(r.Name) == "" || len([]rune(r.Name)) > MaxNameLen:
			return fmt.Errorf("%w: %s: name is empty or exceeds %d characters", ErrInvalidCatalog, r.Key, MaxNameLen)
		case len([]rune(r.Description)) > MaxDescriptionLen:
			return fmt.Errorf("%w: %s: description exceeds %d characters", ErrInvalidCatalog, r.Key, MaxDescriptionLen)
		case len(r.Responsibilities) == 0:
			return fmt.Errorf("%w: %s: a role must define its responsibilities", ErrInvalidCatalog, r.Key)
		}
		keys[r.Key] = true

		if _, ok := departments.BySlug(r.Department); !ok {
			return fmt.Errorf("%w: %s references unknown department %q", ErrInvalidCatalog, r.Key, r.Department)
		}
		if r.RecommendedProvider != "" {
			if _, err := agent.ParseProvider(string(r.RecommendedProvider)); err != nil {
				return fmt.Errorf("%w: %s: %w", ErrInvalidCatalog, r.Key, err)
			}
		}
	}

	for _, r := range c.Roles {
		for _, manager := range r.AllowedManagers {
			if !keys[manager] {
				return fmt.Errorf("%w: %s allows unknown manager role %q", ErrInvalidCatalog, r.Key, manager)
			}
		}
	}
	return nil
}
