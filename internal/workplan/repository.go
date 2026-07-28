package workplan

import (
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"

	"github.com/mnafies/foundry/internal/schema"
	"github.com/mnafies/foundry/internal/storage"
	"github.com/mnafies/foundry/internal/work"
)

// Repository reads and writes plan files and their derived index.
type Repository struct {
	work *work.Repository
}

// NewRepository returns a repository for a project root.
func NewRepository(root string) *Repository {
	return &Repository{work: work.NewRepository(root)}
}

// Ensure lazily initializes work management.
func (r *Repository) Ensure() (work.Config, error) { return r.work.Ensure() }

// Load reads one plan by ID.
func (r *Repository) Load(id string) (Plan, error) {
	path, err := work.RecordPath(r.work.Layout().PlansPath(), id)
	if err != nil {
		return Plan{}, err
	}
	exists, err := storage.Exists(path)
	if err != nil {
		return Plan{}, err
	}
	if !exists {
		return Plan{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	var p Plan
	if err := storage.ReadYAML(path, &p); err != nil {
		return Plan{}, err
	}
	return p, nil
}

// LoadAll reads every plan file, in stable (file name) order — which, since
// plan IDs are time-ordered by generation, is also creation order.
func (r *Repository) LoadAll() ([]Plan, error) {
	dir := r.work.Layout().PlansPath()

	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", r.work.Layout().Rel(dir), err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), work.FileSuffix) {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	plans := make([]Plan, 0, len(names))
	for _, name := range names {
		path, err := storage.SafeJoin(dir, name)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", work.ErrUnsafePath, name)
		}
		if info, statErr := os.Lstat(path); statErr == nil && info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: %s is a symlink", work.ErrUnsafePath, name)
		}
		var p Plan
		if err := storage.ReadYAML(path, &p); err != nil {
			return nil, err
		}
		plans = append(plans, p)
	}
	return plans, nil
}

// Latest returns the most recently created plan, optionally scoped to a goal.
func (r *Repository) Latest(goalID string) (Plan, error) {
	plans, err := r.LoadAll()
	if err != nil {
		return Plan{}, err
	}
	var latest Plan
	found := false
	for _, p := range plans {
		if goalID != "" && p.GoalID != goalID {
			continue
		}
		if !found || p.CreatedAt.After(latest.CreatedAt) {
			latest = p
			found = true
		}
	}
	if !found {
		return Plan{}, fmt.Errorf("%w: no plans recorded yet", ErrNotFound)
	}
	return latest, nil
}

// Find resolves a plan by ID, or the literal "latest".
func (r *Repository) Find(reference string) (Plan, error) {
	if reference == "latest" || reference == "" {
		return r.Latest("")
	}
	return r.Load(reference)
}

// Save writes one plan file atomically and rebuilds the index.
func (r *Repository) Save(p Plan) error {
	path, err := work.RecordPath(r.work.Layout().PlansPath(), p.ID)
	if err != nil {
		return err
	}
	if err := storage.WriteYAML(path, p); err != nil {
		return err
	}
	return r.RebuildIndex()
}

// RebuildIndex regenerates plans.yaml from the plan files themselves.
func (r *Repository) RebuildIndex() error {
	plans, err := r.LoadAll()
	if err != nil {
		return err
	}
	idx := Index{Version: schema.Version, Plans: make([]IndexEntry, 0, len(plans))}
	for _, p := range plans {
		path, err := work.RecordPath(r.work.Layout().PlansPath(), p.ID)
		if err != nil {
			return err
		}
		idx.Plans = append(idx.Plans, IndexEntry{
			ID: p.ID, Name: p.Name, GoalID: p.GoalID, Status: p.Status, File: r.work.Layout().Rel(path),
		})
	}
	return storage.WriteYAML(r.work.Layout().PlansIndexPath(), idx)
}

// LoadIndex reads the derived plans index.
func (r *Repository) LoadIndex() (Index, error) {
	var idx Index
	if err := storage.ReadYAML(r.work.Layout().PlansIndexPath(), &idx); err != nil {
		return Index{}, err
	}
	return idx, nil
}

// File returns a plan's path, for reporting.
func (r *Repository) File(p Plan) string {
	path, err := work.RecordPath(r.work.Layout().PlansPath(), p.ID)
	if err != nil {
		return ""
	}
	return r.work.Layout().Rel(path)
}
