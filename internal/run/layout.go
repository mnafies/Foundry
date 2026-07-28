package run

import (
	"path/filepath"
	"strings"

	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

// Directory and file names inside .foundry/runs.
const (
	DirName    = "runs"
	ConfigFile = "config.yaml"
	IndexFile  = "index.yaml"

	LocksDir     = "locks"
	RunsDir      = "runs"
	WorktreesDir = "worktrees"

	RunFile      = "run.yaml"
	PromptFile   = "prompt.md"
	ContextFile  = "context.md"
	StdoutFile   = "stdout.log"
	StderrFile   = "stderr.log"
	EventsFile   = "events.jsonl"
	EvidenceFile = "evidence.yaml"
	ResultFile   = "result.yaml"
	SnapshotsDir = "snapshots"
)

// Layout resolves the paths of one project's run store.
type Layout struct {
	Root string
	Dir  string
}

// NewLayout builds the run-store layout for a repository root.
func NewLayout(root string) Layout {
	return Layout{Root: root, Dir: filepath.Join(runtime.NewLayout(root).Dir, DirName)}
}

func (l Layout) ConfigPath() string    { return filepath.Join(l.Dir, ConfigFile) }
func (l Layout) IndexPath() string     { return filepath.Join(l.Dir, IndexFile) }
func (l Layout) LocksPath() string     { return filepath.Join(l.Dir, LocksDir) }
func (l Layout) RunsPath() string      { return filepath.Join(l.Dir, RunsDir) }
func (l Layout) WorktreesPath() string { return filepath.Join(l.Dir, WorktreesDir) }

// RunDir resolves one run's directory, refusing an ID that would escape the
// runs directory.
func (l Layout) RunDir(id string) (string, error) {
	name := sanitizeComponent(id)
	if name == "" {
		return "", ErrUnsafeWorktreePath
	}
	return storage.SafeJoin(l.RunsPath(), name)
}

// WorktreeDir resolves one run's worktree path.
func (l Layout) WorktreeDir(id string) (string, error) {
	name := sanitizeComponent(id)
	if name == "" {
		return "", ErrUnsafeWorktreePath
	}
	return storage.SafeJoin(l.WorktreesPath(), name)
}

// Rel renders a path relative to the repository root.
func (l Layout) Rel(path string) string {
	rel, err := filepath.Rel(l.Root, path)
	if err != nil {
		return path
	}
	return rel
}

func sanitizeComponent(value string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			out.WriteRune(r)
		}
	}
	return strings.Trim(out.String(), "-_")
}
