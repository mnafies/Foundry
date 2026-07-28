package goal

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

// Repository reads and writes goal files and their derived index. It is the
// only place goal data touches the filesystem.
type Repository struct {
	work *work.Repository
}

// NewRepository returns a repository for a project root.
func NewRepository(root string) *Repository {
	return &Repository{work: work.NewRepository(root)}
}

// Ensure lazily initializes work management, so the first "foundry goal
// create" in a project needs no separate init step.
func (r *Repository) Ensure() (work.Config, error) { return r.work.Ensure() }

// Initialized reports whether work management exists at all.
func (r *Repository) Initialized() (bool, error) { return r.work.Initialized() }

// Load reads one goal by ID.
func (r *Repository) Load(id string) (Goal, error) {
	path, err := work.RecordPath(r.work.Layout().GoalsPath(), id)
	if err != nil {
		return Goal{}, err
	}
	exists, err := storage.Exists(path)
	if err != nil {
		return Goal{}, err
	}
	if !exists {
		return Goal{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}

	var g Goal
	if err := storage.ReadYAML(path, &g); err != nil {
		return Goal{}, err
	}
	return g, nil
}

// LoadAll reads every goal file, in stable (file name) order.
func (r *Repository) LoadAll() ([]Goal, error) {
	dir := r.work.Layout().GoalsPath()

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

	goals := make([]Goal, 0, len(names))
	for _, name := range names {
		path, err := storage.SafeJoin(dir, name)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", work.ErrUnsafePath, name)
		}
		if info, statErr := os.Lstat(path); statErr == nil && info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: %s is a symlink", work.ErrUnsafePath, name)
		}

		var g Goal
		if err := storage.ReadYAML(path, &g); err != nil {
			return nil, err
		}
		goals = append(goals, g)
	}
	return goals, nil
}

// FindBySlug resolves a goal by its slug among goals that are not archived —
// archived goals release their slug, so a new goal may reuse it.
func (r *Repository) FindBySlug(slug string) (Goal, bool, error) {
	goals, err := r.LoadAll()
	if err != nil {
		return Goal{}, false, err
	}
	for _, g := range goals {
		if g.Slug == slug {
			return g, true, nil
		}
	}
	return Goal{}, false, nil
}

// SlugTaken reports whether a non-archived goal other than exclude already
// uses slug.
func (r *Repository) SlugTaken(slug, excludeID string) (bool, error) {
	goals, err := r.LoadAll()
	if err != nil {
		return false, err
	}
	for _, g := range goals {
		if g.ID == excludeID || g.Status == StatusArchived {
			continue
		}
		if g.Slug == slug {
			return true, nil
		}
	}
	return false, nil
}

// Find resolves a goal by ID or slug.
func (r *Repository) Find(reference string) (Goal, error) {
	reference = strings.TrimSpace(reference)
	if strings.HasPrefix(reference, "gol_") {
		if g, err := r.Load(reference); err == nil {
			return g, nil
		}
	}
	g, ok, err := r.FindBySlug(reference)
	if err != nil {
		return Goal{}, err
	}
	if ok {
		return g, nil
	}
	return Goal{}, fmt.Errorf("%w: %q", ErrNotFound, reference)
}

// Save writes one goal file atomically and rebuilds the index.
func (r *Repository) Save(g Goal) error {
	path, err := work.RecordPath(r.work.Layout().GoalsPath(), g.ID)
	if err != nil {
		return err
	}
	if err := storage.WriteYAML(path, g); err != nil {
		return err
	}
	return r.RebuildIndex()
}

// RebuildIndex regenerates goals.yaml from the goal files themselves. The
// index is a derived accelerator: it is never treated as authoritative, and
// this is the only place that writes it.
func (r *Repository) RebuildIndex() error {
	goals, err := r.LoadAll()
	if err != nil {
		return err
	}

	idx := Index{Version: schema.Version, Goals: make([]IndexEntry, 0, len(goals))}
	for _, g := range goals {
		path, err := work.RecordPath(r.work.Layout().GoalsPath(), g.ID)
		if err != nil {
			return err
		}
		idx.Goals = append(idx.Goals, IndexEntry{
			ID: g.ID, Slug: g.Slug, Status: g.Status, File: r.work.Layout().Rel(path),
		})
	}
	return storage.WriteYAML(r.work.Layout().GoalsIndexPath(), idx)
}

// LoadIndex reads the derived goals index, for validation and inspection.
func (r *Repository) LoadIndex() (Index, error) {
	var idx Index
	if err := storage.ReadYAML(r.work.Layout().GoalsIndexPath(), &idx); err != nil {
		return Index{}, err
	}
	return idx, nil
}

// File returns a goal's path, for reporting.
func (r *Repository) File(g Goal) string {
	path, err := work.RecordPath(r.work.Layout().GoalsPath(), g.ID)
	if err != nil {
		return ""
	}
	return r.work.Layout().Rel(path)
}
