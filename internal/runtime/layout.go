// Package runtime owns .foundry: the project-local directory where Foundry
// keeps identity, state, rules, context and memory.
//
// It is the composition point of the runtime domain — it resolves paths,
// scaffolds the directory, loads every document and validates the whole. Other
// packages (status, resume) consume a loaded Runtime; they never read files.
package runtime

import (
	"path/filepath"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/storage"
)

// DirName is the runtime directory Foundry owns inside a repository.
//
// Deliberately .foundry, not .ai: later integrations may generate .ai/ and
// .orchestry/ for other tools, and Foundry must never fight them for a
// namespace.
const DirName = ".foundry"

// Fixed file names inside the runtime directory. Only these four are fixed;
// everything else is resolved through config.yaml so a project can move files
// without Foundry hardcoding their location.
const (
	ConfigFile    = "config.yaml"
	ProjectFile   = "project.yaml"
	GitignoreFile = ".gitignore"
	BackupsDir    = "backups"
	RunsDir       = "runs"
	LocksDir      = "locks"
)

// Layout resolves paths inside one project's runtime directory.
type Layout struct {
	// Root is the absolute repository root.
	Root string

	// Dir is the absolute path of the runtime directory.
	Dir string
}

// NewLayout builds a Layout for a repository root.
func NewLayout(root string) Layout {
	return Layout{Root: root, Dir: filepath.Join(root, DirName)}
}

// Path resolves a runtime-relative path, refusing anything that escapes the
// runtime directory.
func (l Layout) Path(rel string) (string, error) {
	return storage.SafeJoin(l.Dir, rel)
}

// MustPath resolves a path Foundry itself controls, where escape is impossible.
func (l Layout) MustPath(rel string) string {
	return filepath.Join(l.Dir, rel)
}

// ConfigPath is the absolute path of config.yaml.
func (l Layout) ConfigPath() string { return l.MustPath(ConfigFile) }

// ProjectPath is the absolute path of project.yaml.
func (l Layout) ProjectPath() string { return l.MustPath(ProjectFile) }

// Rel renders an absolute path relative to the repository root, for output
// that must not leak developer-machine paths.
func (l Layout) Rel(path string) string {
	rel, err := filepath.Rel(l.Root, path)
	if err != nil {
		return path
	}
	return rel
}

// Resolved holds every configured path, already checked for safety.
type Resolved struct {
	Config       string
	Project      string
	State        string
	Constitution string
	Context      string
	Memory       map[memory.Category]string
}

// Resolve turns a validated Config into absolute paths.
func (l Layout) Resolve(cfg Config) (Resolved, error) {
	resolved := Resolved{
		Config:  l.ConfigPath(),
		Project: l.ProjectPath(),
		Memory:  make(map[memory.Category]string, len(memory.Categories())),
	}

	paths := []struct {
		rel  string
		dest *string
	}{
		{cfg.Project.StateFile, &resolved.State},
		{cfg.Project.ConstitutionFile, &resolved.Constitution},
		{cfg.Project.ContextFile, &resolved.Context},
	}
	for _, p := range paths {
		abs, err := l.Path(p.rel)
		if err != nil {
			return Resolved{}, err
		}
		*p.dest = abs
	}

	for category, rel := range cfg.Memory.Files() {
		abs, err := l.Path(rel)
		if err != nil {
			return Resolved{}, err
		}
		resolved.Memory[category] = abs
	}
	return resolved, nil
}
