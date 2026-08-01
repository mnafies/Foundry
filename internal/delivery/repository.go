package delivery

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mnafies/foundry/internal/schema"
	"github.com/mnafies/foundry/internal/storage"
)

// IndexEntry is one delivery's entry in the derived delivery index.
type IndexEntry struct {
	ID     string `yaml:"id" json:"id"`
	RunID  string `yaml:"run_id" json:"run_id"`
	TaskID string `yaml:"task_id" json:"task_id"`
	Status Status `yaml:"status" json:"status"`
	File   string `yaml:"file" json:"file"`
}

// Index is .foundry/deliveries/index.yaml — a derived accelerator, always
// rebuilt from the delivery directories themselves.
type Index struct {
	Version    int          `yaml:"version" json:"version"`
	Deliveries []IndexEntry `yaml:"deliveries" json:"deliveries"`
}

// Repository reads and writes delivery files, their derived index, and the
// delivery-store configuration. It is the only place delivery data touches
// the filesystem.
type Repository struct {
	layout Layout
}

// NewRepository returns a repository for a project root.
func NewRepository(root string) *Repository {
	return &Repository{layout: NewLayout(root)}
}

// Layout exposes the resolved paths.
func (r *Repository) Layout() Layout { return r.layout }

// Initialized reports whether the project has a delivery store.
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

// EnsureDirs creates every directory the delivery store needs.
func (r *Repository) EnsureDirs() error {
	for _, dir := range []string{r.layout.Dir, r.layout.LocksPath(), r.layout.DeliveriesPath()} {
		if err := storage.EnsureDir(dir); err != nil {
			return err
		}
	}
	return nil
}

// Ensure initializes the delivery store if it is not already, idempotently.
// It never changes a human-edited config.yaml once one exists.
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
		filepath.Join(r.layout.DeliveriesPath(), ".gitkeep"),
	} {
		if err := storage.WriteText(gitkeep, ""); err != nil {
			return Config{}, err
		}
	}
	if err := storage.WriteText(r.layout.GitignorePath(), DefaultGitignore); err != nil {
		return Config{}, err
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

// Load reads one delivery by ID.
func (r *Repository) Load(id string) (Delivery, error) {
	dir, err := r.layout.DeliveryDir(id)
	if err != nil {
		return Delivery{}, err
	}
	path := filepath.Join(dir, DeliveryFile)
	exists, err := storage.Exists(path)
	if err != nil {
		return Delivery{}, err
	}
	if !exists {
		return Delivery{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	var d Delivery
	if err := storage.ReadYAML(path, &d); err != nil {
		return Delivery{}, err
	}
	return d, nil
}

// LoadAll reads every delivery, in stable (directory name) order.
func (r *Repository) LoadAll() ([]Delivery, error) {
	dir := r.layout.DeliveriesPath()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", r.layout.Rel(dir), err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "dlv_") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	deliveries := make([]Delivery, 0, len(names))
	for _, name := range names {
		deliveryDir, err := storage.SafeJoin(dir, name)
		if err != nil {
			continue
		}
		path := filepath.Join(deliveryDir, DeliveryFile)
		if exists, _ := storage.Exists(path); !exists {
			continue
		}
		var d Delivery
		if err := storage.ReadYAML(path, &d); err != nil {
			return nil, err
		}
		deliveries = append(deliveries, d)
	}
	return deliveries, nil
}

// ByRun returns every delivery for a given run — normally at most one, but
// never assumed to be, so a corrupt duplicate is detectable rather than
// silently picked from.
func (r *Repository) ByRun(runID string) ([]Delivery, error) {
	all, err := r.LoadAll()
	if err != nil {
		return nil, err
	}
	var matches []Delivery
	for _, d := range all {
		if d.RunID == runID {
			matches = append(matches, d)
		}
	}
	return matches, nil
}

// ByTask returns every delivery for a task, newest first.
func (r *Repository) ByTask(taskID string) ([]Delivery, error) {
	all, err := r.LoadAll()
	if err != nil {
		return nil, err
	}
	var matches []Delivery
	for _, d := range all {
		if d.TaskID == taskID {
			matches = append(matches, d)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].CreatedAt.After(matches[j].CreatedAt) })
	return matches, nil
}

// Find resolves a delivery by ID, or the literal "latest".
func (r *Repository) Find(reference string) (Delivery, error) {
	if reference == "latest" || reference == "" {
		return r.Latest()
	}
	return r.Load(reference)
}

// Latest returns the most recently created delivery.
func (r *Repository) Latest() (Delivery, error) {
	all, err := r.LoadAll()
	if err != nil {
		return Delivery{}, err
	}
	if len(all) == 0 {
		return Delivery{}, fmt.Errorf("%w: no deliveries recorded yet", ErrNotFound)
	}
	latest := all[0]
	for _, d := range all[1:] {
		if d.CreatedAt.After(latest.CreatedAt) {
			latest = d
		}
	}
	return latest, nil
}

// Save writes one delivery's directory contents atomically and rebuilds
// the index. The delivery directory is created if it does not exist yet.
func (r *Repository) Save(d Delivery) error {
	dir, err := r.layout.DeliveryDir(d.ID)
	if err != nil {
		return err
	}
	if err := storage.EnsureDir(dir); err != nil {
		return err
	}
	if err := storage.WriteYAML(filepath.Join(dir, DeliveryFile), d); err != nil {
		return err
	}
	return r.RebuildIndex()
}

// DeliveryDir exposes a delivery's directory, for callers that need to
// write events or read logs directly.
func (r *Repository) DeliveryDir(id string) (string, error) { return r.layout.DeliveryDir(id) }

// RebuildIndex regenerates index.yaml from the delivery directories
// themselves.
func (r *Repository) RebuildIndex() error {
	all, err := r.LoadAll()
	if err != nil {
		return err
	}
	idx := Index{Version: schema.Version, Deliveries: make([]IndexEntry, 0, len(all))}
	for _, d := range all {
		dir, err := r.layout.DeliveryDir(d.ID)
		if err != nil {
			return err
		}
		idx.Deliveries = append(idx.Deliveries, IndexEntry{
			ID: d.ID, RunID: d.RunID, TaskID: d.TaskID, Status: d.Status,
			File: r.layout.Rel(filepath.Join(dir, DeliveryFile)),
		})
	}
	return storage.WriteYAML(r.layout.IndexPath(), idx)
}

// LoadIndex reads the derived delivery index.
func (r *Repository) LoadIndex() (Index, error) {
	var idx Index
	if err := storage.ReadYAML(r.layout.IndexPath(), &idx); err != nil {
		return Index{}, err
	}
	return idx, nil
}
