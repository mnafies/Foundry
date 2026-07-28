package work

import (
	"github.com/mnafies/foundry/internal/storage"
)

// Repository reads and writes the work management configuration and
// directory structure. It is the only place work infrastructure touches the
// filesystem; goal, task and plan repositories each own their own records but
// share this layout.
type Repository struct {
	layout Layout
}

// NewRepository returns a repository for a project root.
func NewRepository(root string) *Repository {
	return &Repository{layout: NewLayout(root)}
}

// Layout exposes the resolved paths.
func (r *Repository) Layout() Layout { return r.layout }

// Initialized reports whether the project has work management set up.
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

// EnsureDirs creates every directory work management needs.
func (r *Repository) EnsureDirs() error {
	for _, dir := range []string{
		r.layout.Dir,
		r.layout.GoalsPath(),
		r.layout.TasksPath(),
		r.layout.PlansPath(),
		r.layout.Dir + "/" + IndexesDir,
	} {
		if err := storage.EnsureDir(dir); err != nil {
			return err
		}
	}
	return nil
}

// Ensure initializes work management if it is not already, idempotently. It
// is called lazily by the first goal/task/plan command that needs it, rather
// than requiring a dedicated init command.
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
		r.layout.GoalsPath() + "/.gitkeep",
		r.layout.TasksPath() + "/.gitkeep",
		r.layout.PlansPath() + "/.gitkeep",
	} {
		if err := storage.WriteText(gitkeep, ""); err != nil {
			return Config{}, err
		}
	}

	cfg := DefaultConfig()
	if err := r.SaveConfig(cfg); err != nil {
		return Config{}, err
	}
	if err := storage.WriteYAML(r.layout.GoalsIndexPath(), emptyIndex()); err != nil {
		return Config{}, err
	}
	if err := storage.WriteYAML(r.layout.TasksIndexPath(), emptyIndex()); err != nil {
		return Config{}, err
	}
	if err := storage.WriteYAML(r.layout.PlansIndexPath(), emptyIndex()); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Index is the generic shape of every derived index file: a schema version
// and a list of entries whose concrete type each owning package defines. Goal,
// task and plan packages marshal their own entry types through this file
// directly (see their own index.go), so this type exists only for the empty
// bootstrap document Ensure writes.
type Index struct {
	Version int `yaml:"version" json:"version"`
}

func emptyIndex() Index { return Index{Version: 1} }
