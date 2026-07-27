package runtime

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/schema"
	"github.com/mnafies/foundry/internal/storage"
)

// ErrInvalidConfig reports a config.yaml Foundry will not act on.
var ErrInvalidConfig = errors.New("invalid runtime configuration")

// Provider selection values for config.yaml.
const (
	// ProviderAuto lets Foundry choose among the AI engineers it detects.
	ProviderAuto = "auto"

	// OrchestratorORCH is the default multi-agent orchestrator.
	OrchestratorORCH = "orch"
)

// Config is .foundry/config.yaml: how this project's runtime behaves and where
// its documents live. Every path is relative to the runtime directory, which
// keeps a project portable and makes escape attempts detectable.
type Config struct {
	Version int           `yaml:"version" json:"version"`
	Runtime RuntimeConfig `yaml:"runtime" json:"runtime"`
	Project ProjectConfig `yaml:"project" json:"project"`
	Memory  MemoryConfig  `yaml:"memory" json:"memory"`
}

// RuntimeConfig selects the engines Foundry drives.
type RuntimeConfig struct {
	Provider     string `yaml:"provider" json:"provider"`
	Orchestrator string `yaml:"orchestrator" json:"orchestrator"`
}

// ProjectConfig locates the project documents.
type ProjectConfig struct {
	StateFile        string `yaml:"state_file" json:"state_file"`
	ConstitutionFile string `yaml:"constitution_file" json:"constitution_file"`
	ContextFile      string `yaml:"context_file" json:"context_file"`
}

// MemoryConfig locates the memory files.
type MemoryConfig struct {
	DecisionsFile string `yaml:"decisions_file" json:"decisions_file"`
	FactsFile     string `yaml:"facts_file" json:"facts_file"`
	LessonsFile   string `yaml:"lessons_file" json:"lessons_file"`
}

// Files maps each memory category to its configured path.
func (m MemoryConfig) Files() map[memory.Category]string {
	return map[memory.Category]string{
		memory.Decision: m.DecisionsFile,
		memory.Fact:     m.FactsFile,
		memory.Lesson:   m.LessonsFile,
	}
}

// DefaultConfig is the configuration written for a new project.
func DefaultConfig() Config {
	return Config{
		Version: schema.Version,
		Runtime: RuntimeConfig{
			Provider:     ProviderAuto,
			Orchestrator: OrchestratorORCH,
		},
		Project: ProjectConfig{
			StateFile:        "state.yaml",
			ConstitutionFile: "constitution.md",
			ContextFile:      "context/current.md",
		},
		Memory: MemoryConfig{
			DecisionsFile: "memory/decisions.yaml",
			FactsFile:     "memory/facts.yaml",
			LessonsFile:   "memory/lessons.yaml",
		},
	}
}

// Validate checks a configuration read from disk.
//
// Path checking is the security-sensitive part: config.yaml arrives with a
// cloned repository, so a configured path is untrusted input until proven to
// stay inside .foundry.
func Validate(cfg Config, layout Layout) error {
	if err := schema.Check("runtime configuration", cfg.Version); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.Runtime.Provider) == "" {
		return fmt.Errorf("%w: runtime.provider is empty", ErrInvalidConfig)
	}
	if strings.TrimSpace(cfg.Runtime.Orchestrator) == "" {
		return fmt.Errorf("%w: runtime.orchestrator is empty", ErrInvalidConfig)
	}

	required := map[string]string{
		"project.state_file":        cfg.Project.StateFile,
		"project.constitution_file": cfg.Project.ConstitutionFile,
		"project.context_file":      cfg.Project.ContextFile,
		"memory.decisions_file":     cfg.Memory.DecisionsFile,
		"memory.facts_file":         cfg.Memory.FactsFile,
		"memory.lessons_file":       cfg.Memory.LessonsFile,
	}

	seen := make(map[string]string, len(required))
	for _, field := range sortedKeys(required) {
		value := strings.TrimSpace(required[field])
		if value == "" {
			return fmt.Errorf("%w: %s is empty", ErrInvalidConfig, field)
		}
		if _, err := layout.Path(value); err != nil {
			return fmt.Errorf("%w: %s: %w", ErrInvalidConfig, field, err)
		}
		if other, duplicate := seen[value]; duplicate {
			return fmt.Errorf("%w: %s and %s both point at %q", ErrInvalidConfig, other, field, value)
		}
		seen[value] = field
	}
	return nil
}

// ValidatePaths reports whether the configured paths are safe, without needing
// the rest of the configuration to be complete. Used by the validator so an
// unsafe path is reported as exactly that.
func ValidatePaths(cfg Config, layout Layout) error {
	if _, err := layout.Resolve(cfg); err != nil {
		if errors.Is(err, storage.ErrUnsafePath) {
			return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
		return err
	}
	return nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	// Deterministic error messages matter for tests and for humans comparing
	// two machines' output.
	sort.Strings(keys)
	return keys
}
