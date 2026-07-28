package work

import (
	"path/filepath"
	"strings"

	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

// Directory and file names inside .foundry/work.
const (
	DirName    = "work"
	ConfigFile = "config.yaml"

	GoalsDir   = "goals"
	TasksDir   = "tasks"
	PlansDir   = "plans"
	IndexesDir = "indexes"

	GoalsIndexFile = "goals.yaml"
	TasksIndexFile = "tasks.yaml"
	PlansIndexFile = "plans.yaml"

	FileSuffix = ".yaml"
)

// Layout resolves the paths of one project's work management files.
type Layout struct {
	// Root is the repository root.
	Root string
	// Dir is .foundry/work.
	Dir string
}

// NewLayout builds the work layout for a repository root.
func NewLayout(root string) Layout {
	return Layout{Root: root, Dir: filepath.Join(runtime.NewLayout(root).Dir, DirName)}
}

// ConfigPath is .foundry/work/config.yaml.
func (l Layout) ConfigPath() string { return filepath.Join(l.Dir, ConfigFile) }

// GoalsPath, TasksPath and PlansPath are the per-record directories.
func (l Layout) GoalsPath() string { return filepath.Join(l.Dir, GoalsDir) }
func (l Layout) TasksPath() string { return filepath.Join(l.Dir, TasksDir) }
func (l Layout) PlansPath() string { return filepath.Join(l.Dir, PlansDir) }

// GoalsIndexPath, TasksIndexPath and PlansIndexPath are the derived indexes.
func (l Layout) GoalsIndexPath() string {
	return filepath.Join(l.Dir, IndexesDir, GoalsIndexFile)
}
func (l Layout) TasksIndexPath() string {
	return filepath.Join(l.Dir, IndexesDir, TasksIndexFile)
}
func (l Layout) PlansIndexPath() string {
	return filepath.Join(l.Dir, IndexesDir, PlansIndexFile)
}

// RecordPath resolves the file backing one record, refusing anything that
// would escape its directory. The ID is the whole file name: stable, already
// prefixed (gol_/tsk_/pln_) and never renamed once assigned.
func RecordPath(dir, id string) (string, error) {
	name := sanitizeFileComponent(id)
	if name == "" {
		return "", ErrUnsafePath
	}
	return storage.SafeJoin(dir, name+FileSuffix)
}

// Rel renders a path relative to the repository root, for output that must
// not leak developer-machine paths.
func (l Layout) Rel(path string) string {
	rel, err := filepath.Rel(l.Root, path)
	if err != nil {
		return path
	}
	return rel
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
