package organization

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/role"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

// Action records what initialization did to one organization file.
type Action string

// The three outcomes, matching the runtime initializer's vocabulary.
const (
	ActionCreated   Action = "created"
	ActionPreserved Action = "preserved"
	ActionReplaced  Action = "replaced"
)

// ResourceResult is what happened to a single file.
type ResourceResult struct {
	Path   string `json:"path"`
	Action Action `json:"action"`
	Backup string `json:"backup,omitempty"`
}

// InitResult reports a complete initialization.
type InitResult struct {
	Organization File             `json:"organization"`
	Resources    []ResourceResult `json:"resources"`
	CTO          *agent.Agent     `json:"cto,omitempty"`
	BackupDir    string           `json:"backup_dir,omitempty"`
	Warnings     []string         `json:"warnings"`
}

// Count reports how many resources ended in the given action.
func (r InitResult) Count(action Action) int {
	var n int
	for _, resource := range r.Resources {
		if resource.Action == action {
			n++
		}
	}
	return n
}

// InitOptions are the choices an operator makes when founding an organization.
type InitOptions struct {
	Name            string
	Mission         string
	DefaultProvider string
	MaxAgents       int

	// WithCTO hires a Chief Technology Officer as part of initialization.
	// Without it, initialization founds an empty organization: hiring is a
	// separate, deliberate act.
	WithCTO     bool
	CTOProvider string

	// Force regenerates Foundry-managed defaults, backing up what it replaces.
	Force bool
}

// Init creates the organization inside an initialized Foundry project.
//
// It is idempotent: running it twice leaves every file preserved and the
// organization's identity and creation time unchanged.
func (s *Service) Init(ctx context.Context, opts InitOptions) (InitResult, error) {
	rt, err := s.runtime()
	if err != nil {
		return InitResult{}, err
	}

	now := s.clock.Now().UTC()
	result := InitResult{Warnings: []string{}}

	if err := s.repo.EnsureDirs(); err != nil {
		return InitResult{}, err
	}

	file, err := s.organizationFile(rt, opts, now)
	if err != nil {
		return InitResult{}, err
	}

	writer := &initWriter{
		repo:      s.repo,
		force:     opts.Force,
		backupDir: filepath.Join(BackupsDir, now.Format("20060102T150405Z")),
		result:    &result,
	}

	if err := writer.ensure(OrganizationFile, func(path string) error {
		return storage.WriteYAML(path, file)
	}); err != nil {
		return InitResult{}, err
	}
	if err := writer.ensure(RolesFile, func(path string) error {
		return storage.WriteYAML(path, role.BuiltIn())
	}); err != nil {
		return InitResult{}, err
	}
	if err := writer.ensure(DepartmentsFile, func(path string) error {
		return storage.WriteYAML(path, department.Defaults(now))
	}); err != nil {
		return InitResult{}, err
	}
	if err := writer.ensure(filepath.Join(AgentsDir, ".gitkeep"), func(path string) error {
		return storage.WriteText(path, "")
	}); err != nil {
		return InitResult{}, err
	}

	// The organization must be valid before it is announced anywhere.
	report := s.Validate(ctx)
	if !report.Valid() {
		return InitResult{}, fmt.Errorf("%w: %s", ErrValidationFailed, report.FirstFailure())
	}

	result.Organization = file

	if opts.WithCTO {
		hired, err := s.Hire(ctx, HireOptions{
			Role:     role.KeyCTO,
			Provider: opts.CTOProvider,
		})
		if err != nil {
			return InitResult{}, fmt.Errorf("hiring the CTO: %w", err)
		}
		result.CTO = &hired.Agent
		result.Warnings = append(result.Warnings, hired.Warnings...)
	}

	s.recordInitialization(rt, file, &result)
	return result, nil
}

// organizationFile builds the metadata to write, preserving the identity of an
// organization that already exists.
func (s *Service) organizationFile(rt *runtime.Runtime, opts InitOptions, now time.Time) (File, error) {
	policies, err := s.policies(opts)
	if err != nil {
		return File{}, err
	}

	name := opts.Name
	if name == "" {
		name = DefaultName(rt.Project.Name)
	}
	mission := opts.Mission
	if mission == "" {
		mission = DefaultMission(rt.Project.Name)
	}

	fresh := New(s.ids.NewID(id.PrefixOrg), name, rt.Project.ID, mission, policies, now)

	// An existing organization keeps its ID and founding date: those are its
	// identity, not regenerable defaults.
	var existing File
	if err := storage.ReadYAML(s.repo.Layout().OrganizationPath(), &existing); err == nil && existing.Organization.ID != "" {
		merged := existing
		merged.Version = fresh.Version
		merged.Organization.ProjectID = rt.Project.ID
		if opts.Name != "" {
			merged.Organization.Name = name
		}
		if opts.Mission != "" {
			merged.Organization.Mission = mission
		}
		if opts.DefaultProvider != "" {
			merged.Policies.DefaultProvider = policies.DefaultProvider
		}
		if opts.MaxAgents > 0 {
			merged.Policies.MaxActiveAgents = policies.MaxActiveAgents
		}
		if merged != existing {
			merged.Organization.UpdatedAt = now
		}
		return merged, nil
	}
	return fresh, nil
}

func (s *Service) policies(opts InitOptions) (Policies, error) {
	policies := DefaultPolicies()

	if opts.DefaultProvider != "" {
		provider, err := agent.ParseProvider(opts.DefaultProvider)
		if err != nil {
			return Policies{}, err
		}
		policies.DefaultProvider = provider
	}
	if opts.MaxAgents != 0 {
		if opts.MaxAgents < 1 || opts.MaxAgents > agent.MaxActiveAgentsHardCap {
			return Policies{}, fmt.Errorf("%w: max agents must be between 1 and %d",
				ErrInvalidOrganization, agent.MaxActiveAgentsHardCap)
		}
		policies.MaxActiveAgents = opts.MaxAgents
	}
	return policies, nil
}

// recordInitialization writes the durable record of an organization being
// founded. Memory and context failures are reported, never fatal: the
// organization exists on disk either way.
func (s *Service) recordInitialization(rt *runtime.Runtime, file File, result *InitResult) {
	if result.Count(ActionCreated) == 0 {
		// A re-run of an already-initialized organization is not news.
		return
	}

	s.remember(rt, &result.Warnings, memory.Fact, memory.Input{
		Title:   "AI organization initialized",
		Content: fmt.Sprintf("%s was founded to %s Departments and the role catalog are defined in .foundry/organization/.", file.Organization.Name, lowerFirst(file.Organization.Mission)),
		Tags:    []string{"organization", "foundry"},
		Source:  memory.SourceAgent,
	})
	s.updateContext(rt, &result.Warnings)
}

// initWriter applies the create / preserve / replace policy to one file,
// mirroring the runtime initializer so an operator meets one behaviour.
type initWriter struct {
	repo      *Repository
	force     bool
	backupDir string
	result    *InitResult
}

func (w *initWriter) ensure(rel string, write func(path string) error) error {
	path := filepath.Join(w.repo.Layout().Dir, rel)

	exists, err := storage.Exists(path)
	if err != nil {
		return err
	}

	switch {
	case !exists:
		if err := write(path); err != nil {
			return err
		}
		w.record(rel, path, ActionCreated, "")
		return nil

	case !w.force:
		w.record(rel, path, ActionPreserved, "")
		return nil

	default:
		backup, err := w.backup(rel, path)
		if err != nil {
			return err
		}
		if err := write(path); err != nil {
			return err
		}
		w.record(rel, path, ActionReplaced, backup)
		return nil
	}
}

// backup copies a file into the organization's backup directory before it is
// replaced. Empty files carry nothing worth keeping.
func (w *initWriter) backup(rel, path string) (string, error) {
	empty, err := storage.IsEmpty(path)
	if err != nil || empty {
		return "", err
	}

	dest := filepath.Join(w.repo.Layout().Dir, w.backupDir, rel)
	if err := storage.Copy(path, dest); err != nil {
		return "", fmt.Errorf("backing up %s: %w", rel, err)
	}
	w.result.BackupDir = w.repo.Layout().Rel(filepath.Join(w.repo.Layout().Dir, w.backupDir))
	return w.repo.Layout().Rel(dest), nil
}

func (w *initWriter) record(rel, path string, action Action, backup string) {
	w.result.Resources = append(w.result.Resources, ResourceResult{
		Path:   w.repo.Layout().Rel(path),
		Action: action,
		Backup: backup,
	})
}

func lowerFirst(text string) string {
	if text == "" {
		return text
	}
	runes := []rune(text)
	if runes[0] >= 'A' && runes[0] <= 'Z' {
		runes[0] = runes[0] + ('a' - 'A')
	}
	return string(runes)
}
