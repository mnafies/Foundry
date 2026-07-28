package run

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mnafies/foundry/internal/schema"
	"github.com/mnafies/foundry/internal/storage"
)

// IndexEntry is one run's entry in the derived run index.
type IndexEntry struct {
	ID       string `yaml:"id" json:"id"`
	TaskID   string `yaml:"task_id" json:"task_id"`
	Status   Status `yaml:"status" json:"status"`
	Provider string `yaml:"provider" json:"provider"`
	File     string `yaml:"file" json:"file"`
}

// Index is .foundry/runs/index.yaml — a derived accelerator, always rebuilt
// from the run directories themselves.
type Index struct {
	Version int          `yaml:"version" json:"version"`
	Runs    []IndexEntry `yaml:"runs" json:"runs"`
}

// Repository reads and writes run files, their derived index, and the
// run-store configuration. It is the only place run data touches the
// filesystem.
type Repository struct {
	layout Layout
}

// NewRepository returns a repository for a project root.
func NewRepository(root string) *Repository {
	return &Repository{layout: NewLayout(root)}
}

// Layout exposes the resolved paths.
func (r *Repository) Layout() Layout { return r.layout }

// Initialized reports whether the project has a run store.
func (r *Repository) Initialized() (bool, error) {
	return storage.Exists(r.layout.ConfigPath())
}

// LoadConfig reads config.yaml.
func (r *Repository) LoadConfig() (Config, error) {
	initialized, err := r.Initialized()
	if err != nil {
		return Config{}, err
	}
	if !initialized {
		return Config{}, ErrNotInitialized
	}
	var cfg Config
	if err := storage.ReadYAML(r.layout.ConfigPath(), &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// SaveConfig writes config.yaml atomically.
func (r *Repository) SaveConfig(cfg Config) error {
	return storage.WriteYAML(r.layout.ConfigPath(), cfg)
}

// EnsureDirs creates every directory the run store needs.
func (r *Repository) EnsureDirs() error {
	for _, dir := range []string{
		r.layout.Dir, r.layout.LocksPath(), r.layout.RunsPath(), r.layout.WorktreesPath(),
	} {
		if err := storage.EnsureDir(dir); err != nil {
			return err
		}
	}
	return nil
}

// Ensure initializes the run store if it is not already, idempotently.
func (r *Repository) Ensure() (Config, error) {
	initialized, err := r.Initialized()
	if err != nil {
		return Config{}, err
	}
	if initialized {
		return r.LoadConfig()
	}

	if err := r.EnsureDirs(); err != nil {
		return Config{}, err
	}
	for _, gitkeep := range []string{
		filepath.Join(r.layout.LocksPath(), ".gitkeep"),
		filepath.Join(r.layout.RunsPath(), ".gitkeep"),
		filepath.Join(r.layout.WorktreesPath(), ".gitkeep"),
	} {
		if err := storage.WriteText(gitkeep, ""); err != nil {
			return Config{}, err
		}
	}

	cfg := DefaultConfig()
	if err := r.SaveConfig(cfg); err != nil {
		return Config{}, err
	}
	if err := storage.WriteYAML(r.layout.IndexPath(), Index{Version: schema.Version}); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Load reads one run by ID.
func (r *Repository) Load(id string) (Run, error) {
	dir, err := r.layout.RunDir(id)
	if err != nil {
		return Run{}, err
	}
	path := filepath.Join(dir, RunFile)
	exists, err := storage.Exists(path)
	if err != nil {
		return Run{}, err
	}
	if !exists {
		return Run{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	var run Run
	if err := storage.ReadYAML(path, &run); err != nil {
		return Run{}, err
	}
	return run, nil
}

// LoadAll reads every run, in stable (directory name) order.
func (r *Repository) LoadAll() ([]Run, error) {
	dir := r.layout.RunsPath()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", r.layout.Rel(dir), err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "run_") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	runs := make([]Run, 0, len(names))
	for _, name := range names {
		runDir, err := storage.SafeJoin(dir, name)
		if err != nil {
			continue
		}
		path := filepath.Join(runDir, RunFile)
		if exists, _ := storage.Exists(path); !exists {
			continue
		}
		var run Run
		if err := storage.ReadYAML(path, &run); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, nil
}

// ByTask returns every run belonging to a task, newest first.
func (r *Repository) ByTask(taskID string) ([]Run, error) {
	runs, err := r.LoadAll()
	if err != nil {
		return nil, err
	}
	var matches []Run
	for _, rn := range runs {
		if rn.TaskID == taskID {
			matches = append(matches, rn)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].CreatedAt.After(matches[j].CreatedAt) })
	return matches, nil
}

// ActiveForTask returns the task's active run, if any.
func (r *Repository) ActiveForTask(taskID string) (Run, bool, error) {
	runs, err := r.ByTask(taskID)
	if err != nil {
		return Run{}, false, err
	}
	for _, rn := range runs {
		if rn.Status.Active() {
			return rn, true, nil
		}
	}
	return Run{}, false, nil
}

// ActiveCount returns how many runs currently hold a concurrency slot.
func (r *Repository) ActiveCount() (int, error) {
	runs, err := r.LoadAll()
	if err != nil {
		return 0, err
	}
	var n int
	for _, rn := range runs {
		if rn.Status.Active() {
			n++
		}
	}
	return n, nil
}

// Find resolves a run by ID, or the literal "latest".
func (r *Repository) Find(reference string) (Run, error) {
	if reference == "latest" || reference == "" {
		return r.Latest()
	}
	return r.Load(reference)
}

// Latest returns the most recently created run.
func (r *Repository) Latest() (Run, error) {
	runs, err := r.LoadAll()
	if err != nil {
		return Run{}, err
	}
	if len(runs) == 0 {
		return Run{}, fmt.Errorf("%w: no runs recorded yet", ErrNotFound)
	}
	latest := runs[0]
	for _, rn := range runs[1:] {
		if rn.CreatedAt.After(latest.CreatedAt) {
			latest = rn
		}
	}
	return latest, nil
}

// Save writes one run's directory contents atomically and rebuilds the
// index. The run directory is created if it does not exist yet.
func (r *Repository) Save(run Run) error {
	dir, err := r.layout.RunDir(run.ID)
	if err != nil {
		return err
	}
	if err := storage.EnsureDir(dir); err != nil {
		return err
	}
	if err := storage.WriteYAML(filepath.Join(dir, RunFile), run); err != nil {
		return err
	}
	return r.RebuildIndex()
}

// RunDir exposes a run's directory, for callers that need to write
// prompt.md, context.md, or read logs directly.
func (r *Repository) RunDir(id string) (string, error) { return r.layout.RunDir(id) }

// RebuildIndex regenerates index.yaml from the run directories themselves.
func (r *Repository) RebuildIndex() error {
	runs, err := r.LoadAll()
	if err != nil {
		return err
	}
	idx := Index{Version: schema.Version, Runs: make([]IndexEntry, 0, len(runs))}
	for _, rn := range runs {
		dir, err := r.layout.RunDir(rn.ID)
		if err != nil {
			return err
		}
		idx.Runs = append(idx.Runs, IndexEntry{
			ID: rn.ID, TaskID: rn.TaskID, Status: rn.Status, Provider: rn.Agent.Provider,
			File: r.layout.Rel(filepath.Join(dir, RunFile)),
		})
	}
	return storage.WriteYAML(r.layout.IndexPath(), idx)
}

// LoadIndex reads the derived run index.
func (r *Repository) LoadIndex() (Index, error) {
	var idx Index
	if err := storage.ReadYAML(r.layout.IndexPath(), &idx); err != nil {
		return Index{}, err
	}
	return idx, nil
}
