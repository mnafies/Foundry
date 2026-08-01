package delivery

import (
	"path/filepath"
	"strings"

	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

// Directory and file names inside .foundry/deliveries.
const (
	DirName       = "deliveries"
	ConfigFile    = "config.yaml"
	IndexFile     = "index.yaml"
	GitignoreFile = ".gitignore"

	LocksDir      = "locks"
	DeliveriesDir = "deliveries"

	DeliveryFile     = "delivery.yaml"
	ReviewFile       = "review.yaml"
	IntegrationFile  = "integration.yaml"
	VerificationFile = "verification.yaml"
	CompletionFile   = "completion.yaml"
	EventsFile       = "events.jsonl"
	SnapshotsDir     = "snapshots"
)

// Layout resolves the paths of one project's delivery store.
type Layout struct {
	Root string
	Dir  string
}

// NewLayout builds the delivery-store layout for a repository root.
func NewLayout(root string) Layout {
	return Layout{Root: root, Dir: filepath.Join(runtime.NewLayout(root).Dir, DirName)}
}

func (l Layout) ConfigPath() string     { return filepath.Join(l.Dir, ConfigFile) }
func (l Layout) IndexPath() string      { return filepath.Join(l.Dir, IndexFile) }
func (l Layout) LocksPath() string      { return filepath.Join(l.Dir, LocksDir) }
func (l Layout) DeliveriesPath() string { return filepath.Join(l.Dir, DeliveriesDir) }
func (l Layout) GitignorePath() string  { return filepath.Join(l.Dir, GitignoreFile) }

// DefaultGitignore ignores only the delivery store's own ephemeral lock
// files. Delivery records, review, integration and completion state are
// intentionally version-controlled, same as the rest of .foundry.
const DefaultGitignore = "locks/*\n!locks/.gitkeep\n"

// DeliveryDir resolves one delivery's directory, refusing an ID that would
// escape the deliveries directory.
func (l Layout) DeliveryDir(id string) (string, error) {
	name := sanitizeComponent(id)
	if name == "" {
		return "", ErrInvalidDelivery
	}
	return storage.SafeJoin(l.DeliveriesPath(), name)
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
