// Package agent models an AI engineer employed by a Foundry project.
//
// An agent is a durable record, not a running process: it says who exists,
// what they are responsible for, which provider drives them and who they
// report to. Nothing here executes a provider.
package agent

import (
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// Provider names the engine that drives an agent.
type Provider string

// Supported providers.
const (
	// ProviderAuto is a selection instruction, never a stored value: it is
	// resolved to a concrete provider before an agent is written.
	ProviderAuto Provider = "auto"

	ProviderClaude Provider = "claude"
	ProviderCodex  Provider = "codex"
	ProviderGemini Provider = "gemini"

	// ProviderShell is the local adapter: a human or script does the work.
	ProviderShell Provider = "shell"
)

// Providers lists every accepted provider value, including auto.
func Providers() []Provider {
	return []Provider{ProviderAuto, ProviderClaude, ProviderCodex, ProviderGemini, ProviderShell}
}

// Concrete reports whether p can be stored on an agent. "auto" cannot: an
// agent file must record the provider actually chosen, so a project behaves
// the same on every machine.
func (p Provider) Concrete() bool {
	switch p {
	case ProviderClaude, ProviderCodex, ProviderGemini, ProviderShell:
		return true
	default:
		return false
	}
}

// AI reports whether the provider is an AI engineer rather than the local
// shell adapter. Only AI providers are detected on the host.
func (p Provider) AI() bool {
	switch p {
	case ProviderClaude, ProviderCodex, ProviderGemini:
		return true
	default:
		return false
	}
}

// Binary is the executable that backs an AI provider, matching the names the
// doctor engine detects. The shell adapter has no binary of its own.
func (p Provider) Binary() string {
	switch p {
	case ProviderClaude:
		return "claude"
	case ProviderCodex:
		return "codex"
	case ProviderGemini:
		return "gemini"
	default:
		return ""
	}
}

// Display is the human-readable provider name.
func (p Provider) Display() string {
	switch p {
	case ProviderClaude:
		return "Claude Code"
	case ProviderCodex:
		return "Codex"
	case ProviderGemini:
		return "Gemini"
	case ProviderShell:
		return "Shell"
	case ProviderAuto:
		return "Auto"
	default:
		return string(p)
	}
}

// Status is an agent's position in its employment lifecycle.
type Status string

// The agent lifecycle.
const (
	// StatusActive: available for work and counted against capacity.
	StatusActive Status = "active"

	// StatusInactive: on the roster but not working — for example an agent
	// hired against a provider that is not installed here.
	StatusInactive Status = "inactive"

	// StatusSuspended: temporarily stood down.
	StatusSuspended Status = "suspended"

	// StatusTerminated: employment ended. Terminal, and preserved for history.
	StatusTerminated Status = "terminated"
)

// Statuses lists every lifecycle status.
func Statuses() []Status {
	return []Status{StatusActive, StatusInactive, StatusSuspended, StatusTerminated}
}

// Adapter names how Foundry will eventually drive an agent. It is recorded
// now, unused until the orchestration prompt, so agent files written today
// carry what a future ORCH adapter needs.
type Adapter string

// Known adapters.
const (
	AdapterClaude Adapter = "claude"
	AdapterCodex  Adapter = "codex"
	AdapterGemini Adapter = "gemini"
	AdapterShell  Adapter = "shell"
)

// AdapterFor maps a concrete provider to its adapter.
func AdapterFor(p Provider) Adapter {
	switch p {
	case ProviderClaude:
		return AdapterClaude
	case ProviderCodex:
		return AdapterCodex
	case ProviderGemini:
		return AdapterGemini
	default:
		return AdapterShell
	}
}

// WorkingRules are the constraints an agent works under. They are recorded per
// agent rather than only in the constitution, because different roles work
// under different rules.
type WorkingRules struct {
	RequireTests           bool `yaml:"require_tests" json:"require_tests"`
	RequireReview          bool `yaml:"require_review" json:"require_review"`
	AllowDirectMainChanges bool `yaml:"allow_direct_main_changes" json:"allow_direct_main_changes"`
}

// Agent is one AI engineer's durable record — the contents of a single file
// under .foundry/organization/agents/.
type Agent struct {
	Version int `yaml:"version" json:"version"`

	ID         string `yaml:"id" json:"id"`
	Slug       string `yaml:"slug" json:"slug"`
	Name       string `yaml:"name" json:"name"`
	Role       string `yaml:"role" json:"role"`
	Department string `yaml:"department" json:"department"`

	Provider Provider `yaml:"provider" json:"provider"`
	Adapter  Adapter  `yaml:"adapter" json:"adapter"`
	Status   Status   `yaml:"status" json:"status"`

	// ReportsTo is the manager's agent ID, empty when the agent reports to the
	// founder directly.
	ReportsTo   string `yaml:"reports_to" json:"reports_to"`
	ManagerRole string `yaml:"manager_role" json:"manager_role"`

	Mission          string   `yaml:"mission" json:"mission"`
	Responsibilities []string `yaml:"responsibilities" json:"responsibilities"`
	Capabilities     []string `yaml:"capabilities" json:"capabilities"`

	WorkingRules WorkingRules `yaml:"working_rules" json:"working_rules"`

	CreatedAt time.Time `yaml:"created_at" json:"created_at"`
	UpdatedAt time.Time `yaml:"updated_at" json:"updated_at"`
}

// Employed reports whether the agent still holds a position: anything but
// terminated. Terminated agents are kept for history and never counted again.
func (a Agent) Employed() bool { return a.Status != StatusTerminated }

// Counts reports whether the agent consumes active capacity.
func (a Agent) Counts() bool { return a.Status == StatusActive }

// New builds an agent record at the current schema version.
func New(id, slug, name, role, department string, provider Provider, now time.Time) Agent {
	return Agent{
		Version:      schema.Version,
		ID:           id,
		Slug:         slug,
		Name:         name,
		Role:         role,
		Department:   department,
		Provider:     provider,
		Adapter:      AdapterFor(provider),
		Status:       StatusActive,
		CreatedAt:    now.UTC(),
		UpdatedAt:    now.UTC(),
		WorkingRules: WorkingRules{RequireTests: true, RequireReview: true},
	}
}

// Slugify turns a display name into a slug: lowercase, alphanumeric runs
// joined by hyphens.
func Slugify(name string) string {
	var out strings.Builder
	pending := false

	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			if pending && out.Len() > 0 {
				out.WriteByte('-')
			}
			pending = false
			out.WriteRune(r)
		default:
			pending = true
		}
	}
	return out.String()
}

// Merge combines two string lists, preserving order and dropping duplicates
// and blanks. Role defaults come first, explicit additions after.
func Merge(base, extra []string) []string {
	seen := make(map[string]bool, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))

	for _, list := range [][]string{base, extra} {
		for _, value := range list {
			value = strings.TrimSpace(value)
			key := strings.ToLower(value)
			if value == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, value)
		}
	}
	return out
}

// Remove drops values from a list, comparing case-insensitively.
func Remove(list, drop []string) []string {
	unwanted := make(map[string]bool, len(drop))
	for _, value := range drop {
		unwanted[strings.ToLower(strings.TrimSpace(value))] = true
	}

	out := make([]string, 0, len(list))
	for _, value := range list {
		if !unwanted[strings.ToLower(value)] {
			out = append(out, value)
		}
	}
	return out
}
