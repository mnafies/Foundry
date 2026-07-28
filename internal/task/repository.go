package task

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

// Repository reads and writes task files and their derived index.
type Repository struct {
	work *work.Repository
}

// NewRepository returns a repository for a project root.
func NewRepository(root string) *Repository {
	return &Repository{work: work.NewRepository(root)}
}

// Ensure lazily initializes work management.
func (r *Repository) Ensure() (work.Config, error) { return r.work.Ensure() }

// Initialized reports whether work management exists at all.
func (r *Repository) Initialized() (bool, error) { return r.work.Initialized() }

// Load reads one task by ID.
func (r *Repository) Load(id string) (Task, error) {
	path, err := work.RecordPath(r.work.Layout().TasksPath(), id)
	if err != nil {
		return Task{}, err
	}
	exists, err := storage.Exists(path)
	if err != nil {
		return Task{}, err
	}
	if !exists {
		return Task{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}

	var t Task
	if err := storage.ReadYAML(path, &t); err != nil {
		return Task{}, err
	}
	return t, nil
}

// LoadAll reads every task file, in stable (file name) order.
func (r *Repository) LoadAll() ([]Task, error) {
	dir := r.work.Layout().TasksPath()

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

	tasks := make([]Task, 0, len(names))
	for _, name := range names {
		path, err := storage.SafeJoin(dir, name)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", work.ErrUnsafePath, name)
		}
		if info, statErr := os.Lstat(path); statErr == nil && info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("%w: %s is a symlink", work.ErrUnsafePath, name)
		}

		var t Task
		if err := storage.ReadYAML(path, &t); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}

	populateBlocks(tasks)
	return tasks, nil
}

// populateBlocks derives each task's reverse "blocks" relationship from every
// other task's Requires, rather than trusting stored data — this is the graph
// edge the model deliberately never persists.
func populateBlocks(tasks []Task) {
	blocks := make(map[string][]string, len(tasks))
	for _, t := range tasks {
		for _, dep := range t.Dependencies.Requires {
			blocks[dep] = append(blocks[dep], t.ID)
		}
	}
	for i := range tasks {
		tasks[i].Dependencies.Blocks = blocks[tasks[i].ID]
	}
}

// FindBySlug resolves a task by slug among tasks that are not archived.
func (r *Repository) FindBySlug(slug string) (Task, bool, error) {
	tasks, err := r.LoadAll()
	if err != nil {
		return Task{}, false, err
	}
	for _, t := range tasks {
		if t.Slug == slug {
			return t, true, nil
		}
	}
	return Task{}, false, nil
}

// SlugTaken reports whether a non-archived task other than exclude already
// uses slug.
func (r *Repository) SlugTaken(slug, excludeID string) (bool, error) {
	tasks, err := r.LoadAll()
	if err != nil {
		return false, err
	}
	for _, t := range tasks {
		if t.ID == excludeID || t.Status == StatusArchived {
			continue
		}
		if t.Slug == slug {
			return true, nil
		}
	}
	return false, nil
}

// Find resolves a task by ID or slug.
func (r *Repository) Find(reference string) (Task, error) {
	reference = strings.TrimSpace(reference)
	if strings.HasPrefix(reference, "tsk_") {
		if t, err := r.Load(reference); err == nil {
			return t, nil
		}
	}
	t, ok, err := r.FindBySlug(reference)
	if err != nil {
		return Task{}, err
	}
	if ok {
		return t, nil
	}
	return Task{}, fmt.Errorf("%w: %q", ErrNotFound, reference)
}

// Save writes one task file atomically and rebuilds the index.
func (r *Repository) Save(t Task) error {
	path, err := work.RecordPath(r.work.Layout().TasksPath(), t.ID)
	if err != nil {
		return err
	}
	if err := storage.WriteYAML(path, t); err != nil {
		return err
	}
	return r.RebuildIndex()
}

// RebuildIndex regenerates tasks.yaml from the task files themselves.
func (r *Repository) RebuildIndex() error {
	tasks, err := r.LoadAll()
	if err != nil {
		return err
	}

	idx := Index{Version: schema.Version, Tasks: make([]IndexEntry, 0, len(tasks))}
	for _, t := range tasks {
		path, err := work.RecordPath(r.work.Layout().TasksPath(), t.ID)
		if err != nil {
			return err
		}
		idx.Tasks = append(idx.Tasks, IndexEntry{
			ID: t.ID, Slug: t.Slug, Status: t.Status, GoalID: t.GoalID, File: r.work.Layout().Rel(path),
		})
	}
	return storage.WriteYAML(r.work.Layout().TasksIndexPath(), idx)
}

// LoadIndex reads the derived tasks index.
func (r *Repository) LoadIndex() (Index, error) {
	var idx Index
	if err := storage.ReadYAML(r.work.Layout().TasksIndexPath(), &idx); err != nil {
		return Index{}, err
	}
	return idx, nil
}

// File returns a task's path, for reporting.
func (r *Repository) File(t Task) string {
	path, err := work.RecordPath(r.work.Layout().TasksPath(), t.ID)
	if err != nil {
		return ""
	}
	return r.work.Layout().Rel(path)
}

// ByGoal returns every task belonging to a goal.
func (r *Repository) ByGoal(goalID string) ([]Task, error) {
	tasks, err := r.LoadAll()
	if err != nil {
		return nil, err
	}
	var matches []Task
	for _, t := range tasks {
		if t.GoalID == goalID {
			matches = append(matches, t)
		}
	}
	return matches, nil
}
