package organization

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

// Layout resolves the paths of one project's organization files.
type Layout struct {
	// Root is the repository root.
	Root string

	// Dir is .foundry/organization.
	Dir string
}

// File and directory names inside the organization directory.
const (
	DirName          = "organization"
	OrganizationFile = "organization.yaml"
	RolesFile        = "roles.yaml"
	DepartmentsFile  = "departments.yaml"
	AgentsDir        = "agents"
	BackupsDir       = "backups"

	// AgentFileSuffix is appended to an agent's slug to form its file name.
	AgentFileSuffix = ".yaml"
)

// NewLayout builds the organization layout for a repository root.
func NewLayout(root string) Layout {
	return Layout{Root: root, Dir: filepath.Join(runtime.NewLayout(root).Dir, DirName)}
}

// Paths inside the organization directory.
func (l Layout) OrganizationPath() string { return filepath.Join(l.Dir, OrganizationFile) }
func (l Layout) RolesPath() string        { return filepath.Join(l.Dir, RolesFile) }
func (l Layout) DepartmentsPath() string  { return filepath.Join(l.Dir, DepartmentsFile) }
func (l Layout) AgentsPath() string       { return filepath.Join(l.Dir, AgentsDir) }

// AgentPath resolves an agent's file, refusing any name that would escape the
// agents directory.
//
// The file name comes from an agent's ID and slug, both of which originate in
// user input, so this is a security boundary rather than a formatting helper.
func (l Layout) AgentPath(id, slug string) (string, error) {
	name := AgentFileName(id, slug)
	if name == "" {
		return "", fmt.Errorf("%w: agent %q has no safe file name", ErrUnsafePath, id)
	}
	return storage.SafeJoin(l.AgentsPath(), name)
}

// Rel renders a path relative to the repository root, for output that must not
// leak developer-machine paths.
func (l Layout) Rel(path string) string {
	rel, err := filepath.Rel(l.Root, path)
	if err != nil {
		return path
	}
	return rel
}

// AgentFileName derives a stable, safe file name for an agent.
//
// The ID prefix keeps files unique even when two agents share a slug across
// their lifetimes; the slug keeps the directory readable.
func AgentFileName(id, slug string) string {
	id = sanitizeFileComponent(id)
	slug = sanitizeFileComponent(slug)

	switch {
	case id == "" && slug == "":
		return ""
	case slug == "":
		return id + AgentFileSuffix
	case id == "":
		return slug + AgentFileSuffix
	default:
		return id + "_" + slug + AgentFileSuffix
	}
}

// sanitizeFileComponent keeps only characters that are safe in a file name.
func sanitizeFileComponent(value string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			out.WriteRune(r)
		}
	}
	return strings.Trim(out.String(), "-_")
}

// Repository reads and writes the organization's files. It is the only place
// organization data touches the filesystem.
type Repository struct {
	layout Layout
}

// NewRepository returns a repository for a project root.
func NewRepository(root string) *Repository {
	return &Repository{layout: NewLayout(root)}
}

// Layout exposes the resolved paths.
func (r *Repository) Layout() Layout { return r.layout }

// Initialized reports whether the project has an organization.
func (r *Repository) Initialized() (bool, error) {
	return storage.Exists(r.layout.OrganizationPath())
}

// Load reads the whole organization, validating each document's own shape.
// Cross-file consistency is the validator's job.
func (r *Repository) Load() (Snapshot, error) {
	initialized, err := r.Initialized()
	if err != nil {
		return Snapshot{}, err
	}
	if !initialized {
		return Snapshot{}, fmt.Errorf("%w: run \"foundry org init\"", ErrNotInitialized)
	}

	var snapshot Snapshot
	if err := storage.ReadYAML(r.layout.OrganizationPath(), &snapshot.Organization); err != nil {
		return Snapshot{}, err
	}
	if err := storage.ReadYAML(r.layout.RolesPath(), &snapshot.Roles); err != nil {
		return Snapshot{}, err
	}
	if err := storage.ReadYAML(r.layout.DepartmentsPath(), &snapshot.Departments); err != nil {
		return Snapshot{}, err
	}

	agents, err := r.LoadAgents()
	if err != nil {
		return Snapshot{}, err
	}
	snapshot.Agents = agents
	return snapshot, nil
}

// LoadAgents reads every agent file, in stable order.
func (r *Repository) LoadAgents() ([]agent.Agent, error) {
	dir := r.layout.AgentsPath()

	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", r.layout.Rel(dir), err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), AgentFileSuffix) {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	agents := make([]agent.Agent, 0, len(names))
	for _, name := range names {
		path, err := storage.SafeJoin(dir, name)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrUnsafePath, name)
		}
		// A symlinked agent file could point anywhere; refuse rather than
		// follow it.
		if info, statErr := os.Lstat(path); statErr == nil && info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: %s is a symlink", ErrUnsafePath, name)
		}

		var a agent.Agent
		if err := storage.ReadYAML(path, &a); err != nil {
			return nil, err
		}
		agents = append(agents, a)
	}

	agent.Sort(agents)
	return agents, nil
}

// SaveOrganization writes organization.yaml atomically.
func (r *Repository) SaveOrganization(file File) error {
	return storage.WriteYAML(r.layout.OrganizationPath(), file)
}

// SaveRoles writes roles.yaml atomically.
func (r *Repository) SaveRoles(catalog role.Catalog) error {
	return storage.WriteYAML(r.layout.RolesPath(), catalog)
}

// SaveDepartments writes departments.yaml atomically.
func (r *Repository) SaveDepartments(file department.File) error {
	return storage.WriteYAML(r.layout.DepartmentsPath(), file)
}

// SaveAgent writes one agent file atomically.
func (r *Repository) SaveAgent(a agent.Agent) error {
	path, err := r.pathFor(a)
	if err != nil {
		return err
	}
	return storage.WriteYAML(path, a)
}

// AgentFile returns an agent's path, for reporting.
func (r *Repository) AgentFile(a agent.Agent) string {
	path, err := r.pathFor(a)
	if err != nil {
		return ""
	}
	return r.layout.Rel(path)
}

// pathFor resolves the file backing an agent.
//
// An agent's file name is fixed when it is hired. Renaming an agent therefore
// rewrites the same file rather than creating a second one — which is what
// keeps the directory free of duplicates without ever deleting history.
func (r *Repository) pathFor(a agent.Agent) (string, error) {
	if existing, found := r.existingAgentPath(a.ID); found {
		return existing, nil
	}
	return r.layout.AgentPath(a.ID, a.Slug)
}

// existingAgentPath finds the file already holding an agent, by ID prefix.
func (r *Repository) existingAgentPath(id string) (string, bool) {
	prefix := sanitizeFileComponent(id)
	if prefix == "" {
		return "", false
	}

	entries, err := os.ReadDir(r.layout.AgentsPath())
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, AgentFileSuffix) {
			continue
		}
		base := strings.TrimSuffix(name, AgentFileSuffix)
		if base == prefix || strings.HasPrefix(base, prefix+"_") {
			path, err := storage.SafeJoin(r.layout.AgentsPath(), name)
			if err != nil {
				return "", false
			}
			return path, true
		}
	}
	return "", false
}

// EnsureDirs creates the organization directories.
func (r *Repository) EnsureDirs() error {
	for _, dir := range []string{r.layout.Dir, r.layout.AgentsPath()} {
		if err := storage.EnsureDir(dir); err != nil {
			return err
		}
	}
	return nil
}
