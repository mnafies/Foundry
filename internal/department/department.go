// Package department models the organizational units a Foundry project's AI
// engineers belong to.
//
// Departments give an organization shape: they are how a project of twenty
// agents stays comprehensible, and how work is routed to the right part of the
// company rather than to whoever is idle.
package department

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// Errors reported by this package.
var (
	ErrInvalidDepartment = errors.New("invalid department")
	ErrNotFound          = errors.New("department not found")
	ErrCycle             = errors.New("department hierarchy contains a cycle")
)

// Limits on department fields.
const (
	MaxNameLen    = 120
	MaxSlugLen    = 80
	MaxMissionLen = 4000
)

// Status is a department's lifecycle state.
type Status string

// Department statuses.
const (
	StatusActive   Status = "active"
	StatusArchived Status = "archived"
)

// Department is one organizational unit.
type Department struct {
	ID        string    `yaml:"id" json:"id"`
	Name      string    `yaml:"name" json:"name"`
	Slug      string    `yaml:"slug" json:"slug"`
	Mission   string    `yaml:"mission" json:"mission"`
	ParentID  string    `yaml:"parent_id" json:"parent_id"`
	Status    Status    `yaml:"status" json:"status"`
	CreatedAt time.Time `yaml:"created_at" json:"created_at"`
	UpdatedAt time.Time `yaml:"updated_at" json:"updated_at"`
}

// File is the contents of departments.yaml.
type File struct {
	Version     int          `yaml:"version" json:"version"`
	Departments []Department `yaml:"departments" json:"departments"`
}

// The built-in department slugs. They are constants because roles reference
// them, and a typo in a role's department must not compile.
const (
	SlugExecutive     = "executive"
	SlugArchitecture  = "architecture"
	SlugEngineering   = "engineering"
	SlugSecurity      = "security"
	SlugQA            = "quality-assurance"
	SlugDevOps        = "devops"
	SlugProduct       = "product"
	SlugDocumentation = "documentation"
)

// Defaults returns the department structure every Foundry organization starts
// with.
//
// The shape is a deliberate opinion about how a small software company works:
// Executive sets direction; Product, Architecture and Documentation report to
// it directly; and the disciplines that ship and protect the code — Security,
// Quality Assurance and DevOps — sit under Engineering, because they are part
// of building the product rather than parallel to it.
//
//	Executive
//	├── Product
//	├── Architecture
//	├── Engineering
//	│   ├── Security
//	│   ├── Quality Assurance
//	│   └── DevOps
//	└── Documentation
func Defaults(now time.Time) File {
	now = now.UTC()

	definitions := []struct {
		slug    string
		name    string
		mission string
		parent  string
	}{
		{SlugExecutive, "Executive", "Set direction, make decisions and hold the project to its constitution.", ""},
		{SlugProduct, "Product", "Decide what to build and why, and keep the product definition honest.", SlugExecutive},
		{SlugArchitecture, "Architecture", "Own the shape of the system and the decisions that are expensive to reverse.", SlugExecutive},
		{SlugEngineering, "Engineering", "Design and implement product capabilities.", SlugExecutive},
		{SlugSecurity, "Security", "Find and prevent vulnerabilities before they ship.", SlugEngineering},
		{SlugQA, "Quality Assurance", "Prove the product works, and keep the quality gates meaningful.", SlugEngineering},
		{SlugDevOps, "DevOps", "Run the build, release and operational surface of the product.", SlugEngineering},
		{SlugDocumentation, "Documentation", "Keep the project understandable to the people who did not build it.", SlugExecutive},
	}

	departments := make([]Department, 0, len(definitions))
	for _, d := range definitions {
		parent := ""
		if d.parent != "" {
			parent = ID(d.parent)
		}
		departments = append(departments, Department{
			ID:        ID(d.slug),
			Name:      d.name,
			Slug:      d.slug,
			Mission:   d.mission,
			ParentID:  parent,
			Status:    StatusActive,
			CreatedAt: now,
			UpdatedAt: now,
		})
	}
	return File{Version: schema.Version, Departments: departments}
}

// ID is the stable identifier for a department slug.
func ID(slug string) string { return "dep_" + strings.ReplaceAll(slug, "-", "_") }

// BySlug finds a department.
func (f File) BySlug(slug string) (Department, bool) {
	for _, d := range f.Departments {
		if d.Slug == slug {
			return d, true
		}
	}
	return Department{}, false
}

// ByID finds a department by identifier.
func (f File) ByID(id string) (Department, bool) {
	for _, d := range f.Departments {
		if d.ID == id {
			return d, true
		}
	}
	return Department{}, false
}

// Name returns a department's display name, falling back to the slug so a
// report never shows an empty column.
func (f File) Name(slug string) string {
	if d, ok := f.BySlug(slug); ok {
		return d.Name
	}
	return slug
}

// Slugs lists every department slug, sorted.
func (f File) Slugs() []string {
	slugs := make([]string, 0, len(f.Departments))
	for _, d := range f.Departments {
		slugs = append(slugs, d.Slug)
	}
	sort.Strings(slugs)
	return slugs
}

// Validate checks a departments file read from disk.
func Validate(f File) error {
	if err := schema.Check("departments", f.Version); err != nil {
		return err
	}
	if len(f.Departments) == 0 {
		return fmt.Errorf("%w: no departments defined", ErrInvalidDepartment)
	}

	ids := make(map[string]bool, len(f.Departments))
	slugs := make(map[string]bool, len(f.Departments))

	for _, d := range f.Departments {
		switch {
		case strings.TrimSpace(d.ID) == "":
			return fmt.Errorf("%w: a department has no id", ErrInvalidDepartment)
		case strings.TrimSpace(d.Name) == "" || len([]rune(d.Name)) > MaxNameLen:
			return fmt.Errorf("%w: %s: name is empty or exceeds %d characters", ErrInvalidDepartment, d.ID, MaxNameLen)
		case strings.TrimSpace(d.Slug) == "" || len([]rune(d.Slug)) > MaxSlugLen:
			return fmt.Errorf("%w: %s: slug is empty or exceeds %d characters", ErrInvalidDepartment, d.ID, MaxSlugLen)
		case len([]rune(d.Mission)) > MaxMissionLen:
			return fmt.Errorf("%w: %s: mission exceeds %d characters", ErrInvalidDepartment, d.ID, MaxMissionLen)
		case ids[d.ID]:
			return fmt.Errorf("%w: duplicate department id %q", ErrInvalidDepartment, d.ID)
		case slugs[d.Slug]:
			return fmt.Errorf("%w: duplicate department slug %q", ErrInvalidDepartment, d.Slug)
		case d.CreatedAt.IsZero() || d.UpdatedAt.IsZero():
			return fmt.Errorf("%w: %s: missing timestamps", ErrInvalidDepartment, d.ID)
		}
		ids[d.ID] = true
		slugs[d.Slug] = true
	}

	for _, d := range f.Departments {
		if d.ParentID == "" {
			continue
		}
		if d.ParentID == d.ID {
			return fmt.Errorf("%w: %s is its own parent", ErrCycle, d.ID)
		}
		if !ids[d.ParentID] {
			return fmt.Errorf("%w: %s references unknown parent %q", ErrInvalidDepartment, d.ID, d.ParentID)
		}
	}
	return checkAcyclic(f)
}

// checkAcyclic walks each department to its root, bounded by the number of
// departments so a corrupt file cannot spin.
func checkAcyclic(f File) error {
	parents := make(map[string]string, len(f.Departments))
	for _, d := range f.Departments {
		parents[d.ID] = d.ParentID
	}

	for _, d := range f.Departments {
		seen := map[string]bool{d.ID: true}
		current := d.ParentID

		for steps := 0; current != "" && steps <= len(f.Departments)+1; steps++ {
			if seen[current] {
				return fmt.Errorf("%w: %s → %s", ErrCycle, d.ID, current)
			}
			seen[current] = true
			current = parents[current]
		}
		if current != "" {
			return fmt.Errorf("%w: starting at %s", ErrCycle, d.ID)
		}
	}
	return nil
}
