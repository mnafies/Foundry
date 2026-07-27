package runtime

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/constitution"
	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/state"
	"github.com/mnafies/foundry/internal/storage"
)

// Action records what initialization did to one resource.
type Action string

// The three outcomes of touching a resource.
const (
	// ActionCreated: the resource did not exist and was generated.
	ActionCreated Action = "created"

	// ActionPreserved: the resource already existed and was left untouched.
	ActionPreserved Action = "preserved"

	// ActionReplaced: --force regenerated the resource; any previous
	// non-empty content was backed up first.
	ActionReplaced Action = "replaced"
)

// ResourceResult is what happened to a single runtime file.
type ResourceResult struct {
	// Path is relative to the repository root, so output is portable.
	Path   string `json:"path"`
	Action Action `json:"action"`
	Backup string `json:"backup,omitempty"`
}

// InitResult reports a complete initialization.
type InitResult struct {
	Root      string           `json:"root"`
	Dir       string           `json:"dir"`
	ProjectID string           `json:"project_id"`
	Forced    bool             `json:"forced"`
	BackupDir string           `json:"backup_dir,omitempty"`
	Resources []ResourceResult `json:"resources"`
}

// Count returns how many resources ended in the given action.
func (r InitResult) Count(action Action) int {
	var n int
	for _, resource := range r.Resources {
		if resource.Action == action {
			n++
		}
	}
	return n
}

// Options injects everything initialization depends on, so it can be driven
// deterministically in tests.
type Options struct {
	// Clock stamps generated files. Defaults to the system clock.
	Clock clock.Clock

	// IDs generates the project identifier. Defaults to crypto/rand.
	IDs id.Generator

	// Exec runs Git for repository details. Defaults to the real host.
	Exec exec.Executor

	// Force regenerates Foundry-managed defaults, backing up non-empty files.
	Force bool
}

func (o Options) resolved() Options {
	o.Clock = clock.Or(o.Clock)
	o.IDs = id.Or(o.IDs)
	if o.Exec == nil {
		o.Exec = exec.System()
	}
	return o
}

// Init creates or repairs the runtime directory inside an existing repository.
//
// It is idempotent: running it twice leaves everything Preserved. It never
// overwrites user-modified files unless Force is set, and even then it takes a
// timestamped backup of anything non-empty first.
func Init(ctx context.Context, root string, opts Options) (InitResult, error) {
	opts = opts.resolved()

	// A Foundry runtime is anchored to a repository; refuse to scatter
	// .foundry directories across a machine.
	discovered, err := project.Discover(root)
	if err != nil {
		return InitResult{}, err
	}

	layout := NewLayout(discovered)
	now := opts.Clock.Now().UTC()

	initializer := &initializer{
		layout:    layout,
		opts:      opts,
		now:       now,
		backupDir: filepath.Join(BackupsDir, backupStamp(now)),
	}
	return initializer.run(ctx)
}

type initializer struct {
	layout    Layout
	opts      Options
	now       time.Time
	backupDir string
	result    InitResult
}

func (i *initializer) run(ctx context.Context) (InitResult, error) {
	i.result = InitResult{
		Root:   i.layout.Root,
		Dir:    i.layout.Dir,
		Forced: i.opts.Force,
	}

	for _, dir := range []string{"", "memory", "context", RunsDir, LocksDir} {
		if err := storage.EnsureDir(filepath.Join(i.layout.Dir, dir)); err != nil {
			return InitResult{}, err
		}
	}

	cfg := DefaultConfig()
	metadata, err := i.projectMetadata(ctx)
	if err != nil {
		return InitResult{}, err
	}
	i.result.ProjectID = metadata.ID

	emptyMemory := memory.NewFile()
	documents := []struct {
		rel   string
		write func(path string) error
	}{
		{ConfigFile, yamlWriter(cfg)},
		{ProjectFile, yamlWriter(metadata)},
		{cfg.Project.StateFile, yamlWriter(state.Default(i.now))},
		{cfg.Project.ConstitutionFile, textWriter(constitution.Default(project.NameFromRoot(i.layout.Root)))},
		{cfg.Project.ContextFile, textWriter(DefaultContext)},
		{cfg.Memory.DecisionsFile, yamlWriter(emptyMemory)},
		{cfg.Memory.FactsFile, yamlWriter(emptyMemory)},
		{cfg.Memory.LessonsFile, yamlWriter(emptyMemory)},
		{GitignoreFile, textWriter(DefaultGitignore)},
		{filepath.Join(RunsDir, ".gitkeep"), textWriter(gitkeep)},
		{filepath.Join(LocksDir, ".gitkeep"), textWriter(gitkeep)},
	}

	for _, doc := range documents {
		if err := i.ensure(doc.rel, doc.write); err != nil {
			return InitResult{}, err
		}
	}
	return i.result, nil
}

// ensure applies the create / preserve / replace policy to one resource.
func (i *initializer) ensure(rel string, write func(path string) error) error {
	path := i.layout.MustPath(rel)
	exists, err := storage.Exists(path)
	if err != nil {
		return err
	}

	switch {
	case !exists:
		if err := write(path); err != nil {
			return err
		}
		i.record(rel, ActionCreated, "")
		return nil

	case !i.opts.Force:
		i.record(rel, ActionPreserved, "")
		return nil

	default:
		backup, err := i.backup(rel, path)
		if err != nil {
			return err
		}
		if err := write(path); err != nil {
			return err
		}
		i.record(rel, ActionReplaced, backup)
		return nil
	}
}

// backup copies a file into .foundry/backups/<timestamp>/ before it is
// replaced. Empty files carry nothing worth keeping and are skipped.
func (i *initializer) backup(rel, path string) (string, error) {
	empty, err := storage.IsEmpty(path)
	if err != nil || empty {
		return "", err
	}

	dest := i.layout.MustPath(filepath.Join(i.backupDir, rel))
	if err := storage.Copy(path, dest); err != nil {
		return "", fmt.Errorf("back up %s: %w", rel, err)
	}
	i.result.BackupDir = i.layout.Rel(i.layout.MustPath(i.backupDir))
	return i.layout.Rel(dest), nil
}

func (i *initializer) record(rel string, action Action, backup string) {
	i.result.Resources = append(i.result.Resources, ResourceResult{
		Path:   i.layout.Rel(i.layout.MustPath(rel)),
		Action: action,
		Backup: backup,
	})
}

// projectMetadata builds the metadata to write, preserving the identity of an
// existing project. The project ID and creation time survive re-initialization
// — including a forced one — because they are the project's identity, not a
// generated default.
func (i *initializer) projectMetadata(ctx context.Context) (project.Metadata, error) {
	observed := project.NewMetadata(
		i.opts.IDs.NewID(id.PrefixProject),
		project.NameFromRoot(i.layout.Root),
		i.repository(ctx),
		i.now,
	)

	var existing project.Metadata
	err := storage.ReadYAML(i.layout.ProjectPath(), &existing)
	switch {
	case err == nil && existing.ID != "":
		return project.Merge(existing, observed, i.now), nil
	default:
		// Missing or unreadable metadata: generate fresh. An unreadable file
		// is preserved on disk (and reported by runtime validate) unless
		// --force replaces it, so nothing is silently discarded here.
		return observed, nil
	}
}

func (i *initializer) repository(ctx context.Context) project.Repository {
	repo := project.Repository{Root: ".", DefaultBranch: "main"}

	inspector := git.NewInspector(i.opts.Exec, i.layout.Root)
	info := inspector.Inspect(ctx, 1)
	if !info.Available {
		return repo
	}
	if info.Remote != "" {
		repo.Remote = info.Remote
	}
	if info.Branch != "" && info.Branch != "HEAD" {
		repo.DefaultBranch = info.Branch
	}
	return repo
}

func yamlWriter(v any) func(string) error {
	return func(path string) error { return storage.WriteYAML(path, v) }
}

func textWriter(content string) func(string) error {
	return func(path string) error { return storage.WriteText(path, content) }
}

// backupStamp formats a timestamp usable as a directory name on every
// filesystem Foundry supports.
func backupStamp(t time.Time) string {
	return t.UTC().Format("20060102T150405Z")
}
