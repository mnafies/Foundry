package orchsync

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

// Paths inside the integration directory.
const (
	IntegrationsDir = "integrations"
	DirName         = "orch"

	ConfigFile   = "config.yaml"
	StateFile    = "state.yaml"
	MappingsFile = "mappings.yaml"
	LastPlanFile = "last-plan.yaml"
	LastSyncFile = "last-sync.yaml"

	SnapshotsDir = "snapshots"
	LocksDir     = "locks"
	BackupsDir   = "backups"
)

// Layout resolves the integration's paths inside a project.
type Layout struct {
	Root string
	Dir  string
}

// NewLayout builds the layout for a repository root.
func NewLayout(root string) Layout {
	return Layout{
		Root: root,
		Dir:  filepath.Join(runtime.NewLayout(root).Dir, IntegrationsDir, DirName),
	}
}

// Paths inside the integration directory.
func (l Layout) ConfigPath() string    { return filepath.Join(l.Dir, ConfigFile) }
func (l Layout) StatePath() string     { return filepath.Join(l.Dir, StateFile) }
func (l Layout) MappingsPath() string  { return filepath.Join(l.Dir, MappingsFile) }
func (l Layout) LastPlanPath() string  { return filepath.Join(l.Dir, LastPlanFile) }
func (l Layout) LastSyncPath() string  { return filepath.Join(l.Dir, LastSyncFile) }
func (l Layout) SnapshotsPath() string { return filepath.Join(l.Dir, SnapshotsDir) }
func (l Layout) LocksPath() string     { return filepath.Join(l.Dir, LocksDir) }

// Path resolves an integration-relative path, refusing anything that escapes.
func (l Layout) Path(rel string) (string, error) {
	joined, err := storage.SafeJoin(l.Dir, rel)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnsafePath, err)
	}
	return joined, nil
}

// Rel renders a path relative to the repository root.
func (l Layout) Rel(path string) string {
	rel, err := filepath.Rel(l.Root, path)
	if err != nil {
		return path
	}
	return rel
}

// WorkspacePath resolves the configured ORCH directory, refusing a path that
// would leave the project. The directory belongs to ORCH; Foundry only needs
// to know where it is.
func (l Layout) WorkspacePath(config Config) (string, error) {
	directory := config.Workspace.OrchDirectory
	if directory == "" {
		directory = ".orchestry"
	}
	joined, err := storage.SafeJoin(l.Root, directory)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnsafePath, err)
	}
	return joined, nil
}

// Repository reads and writes the integration's files.
type Repository struct {
	layout Layout
}

// NewRepository returns a repository for a project root.
func NewRepository(root string) *Repository { return &Repository{layout: NewLayout(root)} }

// Layout exposes the resolved paths.
func (r *Repository) Layout() Layout { return r.layout }

// Initialized reports whether the project has an ORCH integration.
func (r *Repository) Initialized() (bool, error) {
	return storage.Exists(r.layout.ConfigPath())
}

// LoadConfig, LoadState, LoadMappings and LoadPlan read the integration.
func (r *Repository) LoadConfig() (Config, error) {
	var config Config
	err := r.read(r.layout.ConfigPath(), &config)
	return config, err
}

func (r *Repository) LoadState() (State, error) {
	var state State
	err := r.read(r.layout.StatePath(), &state)
	return state, err
}

func (r *Repository) LoadMappings() (Mappings, error) {
	var mappings Mappings
	err := r.read(r.layout.MappingsPath(), &mappings)
	return mappings, err
}

func (r *Repository) LoadPlan() (Plan, error) {
	var plan Plan
	err := r.read(r.layout.LastPlanPath(), &plan)
	return plan, err
}

func (r *Repository) read(path string, target any) error {
	initialized, err := r.Initialized()
	if err != nil {
		return err
	}
	if !initialized {
		return fmt.Errorf("%w: run \"foundry orch init\"", ErrNotInitialized)
	}
	return storage.ReadYAML(path, target)
}

// SaveConfig, SaveState, SaveMappings, SavePlan and SaveSync write atomically.
func (r *Repository) SaveConfig(config Config) error {
	return storage.WriteYAML(r.layout.ConfigPath(), config)
}

func (r *Repository) SaveState(state State) error {
	return storage.WriteYAML(r.layout.StatePath(), state)
}

func (r *Repository) SaveMappings(mappings Mappings) error {
	return storage.WriteYAML(r.layout.MappingsPath(), mappings)
}

func (r *Repository) SavePlan(plan Plan) error {
	return storage.WriteYAML(r.layout.LastPlanPath(), plan)
}

func (r *Repository) SaveSync(result SyncResult) error {
	return storage.WriteYAML(r.layout.LastSyncPath(), result)
}

// EnsureDirs creates the integration's directories.
func (r *Repository) EnsureDirs() error {
	for _, dir := range []string{r.layout.Dir, r.layout.SnapshotsPath(), r.layout.LocksPath()} {
		if err := storage.EnsureDir(dir); err != nil {
			return err
		}
	}
	return nil
}

// Snapshot records the integration's state before a synchronisation.
//
// It exists so a failed or surprising sync can be understood afterwards: what
// Foundry believed, and what ORCH held, at the moment it acted. It is
// diagnostic material, not an automatic rollback — restoring is a decision a
// human makes.
func (r *Repository) Snapshot(now time.Time, syncID string, mappings Mappings, state State, remote RemoteState) (string, error) {
	name := fmt.Sprintf("%s-%s", now.UTC().Format("20060102T150405Z"), syncID)
	dir := filepath.Join(r.layout.SnapshotsPath(), name)

	if err := storage.EnsureDir(dir); err != nil {
		return "", err
	}
	if err := storage.WriteYAML(filepath.Join(dir, MappingsFile), mappings); err != nil {
		return "", err
	}
	if err := storage.WriteYAML(filepath.Join(dir, StateFile), state); err != nil {
		return "", err
	}
	// ORCH's observed state is recorded as data, exactly as it was read.
	if err := storage.WriteYAML(filepath.Join(dir, "orch-observed.yaml"), struct {
		Teams  []orchTeamRecord  `yaml:"teams"`
		Agents []orchAgentRecord `yaml:"agents"`
	}{
		Teams:  teamRecords(remote),
		Agents: agentRecords(remote),
	}); err != nil {
		return "", err
	}
	return r.layout.Rel(dir), nil
}

// orchTeamRecord and orchAgentRecord are the snapshot's own shapes, kept
// separate from the adapter types so a snapshot on disk does not change
// whenever the adapter does.
type orchTeamRecord struct {
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	LeadAgentID string `yaml:"lead_agent_id"`
}

type orchAgentRecord struct {
	ID      string `yaml:"id"`
	Name    string `yaml:"name"`
	Adapter string `yaml:"adapter"`
	Status  string `yaml:"status"`
}

func teamRecords(remote RemoteState) []orchTeamRecord {
	records := make([]orchTeamRecord, 0, len(remote.Teams))
	for _, team := range remote.Teams {
		records = append(records, orchTeamRecord{ID: team.ID, Name: team.Name, LeadAgentID: team.LeadAgentID})
	}
	return records
}

func agentRecords(remote RemoteState) []orchAgentRecord {
	records := make([]orchAgentRecord, 0, len(remote.Agents))
	for _, a := range remote.Agents {
		records = append(records, orchAgentRecord{ID: a.ID, Name: a.Name, Adapter: a.Adapter, Status: a.Status})
	}
	return records
}
