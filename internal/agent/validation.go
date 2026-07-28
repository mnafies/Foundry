package agent

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/mnafies/foundry/internal/schema"
)

// Errors reported by this package.
var (
	ErrInvalidAgent        = errors.New("invalid agent")
	ErrUnsupportedProvider = errors.New("unsupported provider")
	ErrInvalidTransition   = errors.New("invalid lifecycle transition")
	ErrReportingCycle      = errors.New("reporting cycle detected")
)

// Limits bound every free-text field an operator or a YAML file can supply.
// They live here, centrally, so the CLI, the loader and the validator all
// enforce the same ceilings — and so a hand-edited file cannot turn an agent
// record into a log file.
const (
	MaxNameLen           = 120
	MaxSlugLen           = 80
	MaxRoleKeyLen        = 80
	MaxDepartmentSlugLen = 80
	MaxMissionLen        = 4000

	MaxResponsibilities  = 100
	MaxCapabilities      = 100
	MaxResponsibilityLen = 500
	MaxCapabilityLen     = 120

	// MaxActiveAgentsHardCap bounds what any project may configure, however
	// generous its own policy is.
	MaxActiveAgentsHardCap = 200
)

// ParseProvider validates a provider value supplied on the command line or
// read from YAML.
func ParseProvider(value string) (Provider, error) {
	candidate := Provider(strings.ToLower(strings.TrimSpace(value)))
	for _, provider := range Providers() {
		if candidate == provider {
			return provider, nil
		}
	}
	return "", fmt.Errorf("%w: %q (want %s)", ErrUnsupportedProvider, value, joinProviders())
}

// ParseStatus validates a lifecycle status.
func ParseStatus(value string) (Status, error) {
	candidate := Status(strings.ToLower(strings.TrimSpace(value)))
	for _, status := range Statuses() {
		if candidate == status {
			return status, nil
		}
	}
	return "", fmt.Errorf("%w: unknown status %q (want active, inactive, suspended or terminated)",
		ErrInvalidAgent, value)
}

// CanTransition reports whether a lifecycle change is allowed.
//
// Termination is terminal: an agent's history is preserved, and rehiring is a
// new hire rather than a resurrection.
func CanTransition(from, to Status) error {
	if from == to {
		return nil
	}
	if from == StatusTerminated {
		return fmt.Errorf("%w: %s is terminated; hire a new agent instead", ErrInvalidTransition, from)
	}
	switch to {
	case StatusActive, StatusInactive, StatusSuspended, StatusTerminated:
		return nil
	default:
		return fmt.Errorf("%w: %s → %s", ErrInvalidTransition, from, to)
	}
}

// Validate checks an agent record read from disk or assembled in memory.
func Validate(a Agent) error {
	if err := schema.Check("agent", a.Version); err != nil {
		return err
	}

	fields := []struct {
		name  string
		value string
		max   int
	}{
		{"id", a.ID, MaxSlugLen + 16},
		{"slug", a.Slug, MaxSlugLen},
		{"name", a.Name, MaxNameLen},
		{"role", a.Role, MaxRoleKeyLen},
		{"department", a.Department, MaxDepartmentSlugLen},
	}
	for _, field := range fields {
		if err := checkRequired(a, field.name, field.value, field.max); err != nil {
			return err
		}
	}

	if err := checkText(a, "mission", a.Mission, MaxMissionLen, false); err != nil {
		return err
	}
	if !isSlug(a.Slug) {
		return fmt.Errorf("%w: %s: slug %q may contain only lowercase letters, digits and hyphens",
			ErrInvalidAgent, a.ID, a.Slug)
	}
	if !a.Provider.Concrete() {
		return fmt.Errorf("%w: %s: provider %q must be a concrete provider, not %q",
			ErrInvalidAgent, a.ID, a.Provider, ProviderAuto)
	}
	if _, err := ParseStatus(string(a.Status)); err != nil {
		return fmt.Errorf("%s: %w", a.ID, err)
	}
	if a.ReportsTo == a.ID && a.ID != "" {
		return fmt.Errorf("%w: %s reports to itself", ErrInvalidAgent, a.ID)
	}
	if a.CreatedAt.IsZero() {
		return fmt.Errorf("%w: %s: missing created_at", ErrInvalidAgent, a.ID)
	}
	if a.UpdatedAt.IsZero() {
		return fmt.Errorf("%w: %s: missing updated_at", ErrInvalidAgent, a.ID)
	}
	if a.UpdatedAt.Before(a.CreatedAt) {
		return fmt.Errorf("%w: %s: updated_at precedes created_at", ErrInvalidAgent, a.ID)
	}

	if err := checkList(a, "responsibilities", a.Responsibilities, MaxResponsibilities, MaxResponsibilityLen); err != nil {
		return err
	}
	return checkList(a, "capabilities", a.Capabilities, MaxCapabilities, MaxCapabilityLen)
}

func checkRequired(a Agent, name, value string, max int) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%w: %s is required", ErrInvalidAgent, name)
	}
	return checkText(a, name, value, max, true)
}

func checkText(a Agent, name, value string, max int, required bool) error {
	if !required && value == "" {
		return nil
	}
	if len([]rune(value)) > max {
		return fmt.Errorf("%w: %s: %s exceeds %d characters", ErrInvalidAgent, a.ID, name, max)
	}
	for _, r := range value {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return fmt.Errorf("%w: %s: %s contains a control character", ErrInvalidAgent, a.ID, name)
		}
	}
	return nil
}

func checkList(a Agent, name string, values []string, maxCount, maxLen int) error {
	if len(values) > maxCount {
		return fmt.Errorf("%w: %s: more than %d %s", ErrInvalidAgent, a.ID, maxCount, name)
	}
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%w: %s: %s contains an empty entry", ErrInvalidAgent, a.ID, name)
		}
		if err := checkText(a, name, value, maxLen, true); err != nil {
			return err
		}
	}
	return nil
}

// isSlug reports whether a slug is safe to use in a filename and a URL.
// The restriction is deliberate: agent slugs become file names, so anything
// resembling a path, a hidden file or a control character is refused.
func isSlug(slug string) bool {
	if slug == "" || strings.HasPrefix(slug, "-") || strings.HasSuffix(slug, "-") {
		return false
	}
	for _, r := range slug {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
		default:
			return false
		}
	}
	return true
}

// ValidSlug reports whether a candidate slug is acceptable, for callers
// validating user input before building an agent.
func ValidSlug(slug string) bool { return isSlug(slug) && len([]rune(slug)) <= MaxSlugLen }

func joinProviders() string {
	names := make([]string, 0, len(Providers()))
	for _, provider := range Providers() {
		names = append(names, string(provider))
	}
	return strings.Join(names, ", ")
}
