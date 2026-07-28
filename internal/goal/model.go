// Package goal manages a project's strategic goals: the outcomes tasks exist
// to serve.
//
// A goal lives beside the rest of the runtime, in .foundry/work/goals/, and is
// an optional extension of schema version 1: a project without one remains
// valid.
package goal

import (
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// Limits on goal fields.
const (
	MaxTitleLen        = 200
	MaxDescriptionLen  = 10000
	MaxSuccessCriteria = 100
	MaxLabels          = 50
	MaxLabelLen        = 80
	HardCapGoals       = 1000
)

// Status is a goal's lifecycle state.
type Status string

// Goal statuses.
const (
	StatusDraft     Status = "draft"
	StatusActive    Status = "active"
	StatusPaused    Status = "paused"
	StatusAchieved  Status = "achieved"
	StatusCancelled Status = "cancelled"
	StatusArchived  Status = "archived"
)

// Statuses lists every lifecycle status.
func Statuses() []Status {
	return []Status{StatusDraft, StatusActive, StatusPaused, StatusAchieved, StatusCancelled, StatusArchived}
}

// Priority is how important a goal is relative to others.
type Priority string

// Goal priorities.
const (
	PriorityLow      Priority = "low"
	PriorityMedium   Priority = "medium"
	PriorityHigh     Priority = "high"
	PriorityCritical Priority = "critical"
)

// Priorities lists every accepted priority, in display order (most important
// first).
func Priorities() []Priority {
	return []Priority{PriorityCritical, PriorityHigh, PriorityMedium, PriorityLow}
}

// OwnerType names who is accountable for a goal.
const (
	OwnerHuman = "human"
	OwnerAgent = "agent"
)

// Owner identifies who a goal is accountable to.
type Owner struct {
	Type    string `yaml:"type" json:"type"`
	AgentID string `yaml:"agent_id" json:"agent_id"`
}

// Timeframe places a goal in the project's planning calendar.
type Timeframe struct {
	Milestone  string     `yaml:"milestone" json:"milestone"`
	Sprint     int        `yaml:"sprint" json:"sprint"`
	TargetDate *time.Time `yaml:"target_date" json:"target_date"`
}

// Goal is one strategic outcome — the contents of a single file under
// .foundry/work/goals/.
type Goal struct {
	Version int `yaml:"version" json:"version"`

	ID    string `yaml:"id" json:"id"`
	Slug  string `yaml:"slug" json:"slug"`
	Title string `yaml:"title" json:"title"`

	Description string   `yaml:"description" json:"description"`
	Status      Status   `yaml:"status" json:"status"`
	Priority    Priority `yaml:"priority" json:"priority"`

	Owner     Owner     `yaml:"owner" json:"owner"`
	Timeframe Timeframe `yaml:"timeframe" json:"timeframe"`

	SuccessCriteria []string `yaml:"success_criteria" json:"success_criteria"`
	Labels          []string `yaml:"labels" json:"labels"`

	CreatedAt time.Time  `yaml:"created_at" json:"created_at"`
	UpdatedAt time.Time  `yaml:"updated_at" json:"updated_at"`
	ClosedAt  *time.Time `yaml:"closed_at" json:"closed_at"`
}

// New builds a goal record at the current schema version.
func New(id, slug, title string, now time.Time) Goal {
	return Goal{
		Version:   schema.Version,
		ID:        id,
		Slug:      slug,
		Title:     strings.TrimSpace(title),
		Status:    StatusActive,
		Priority:  PriorityMedium,
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}
}

// Slugify turns a display title into a slug: lowercase, alphanumeric runs
// joined by hyphens. Identical to agent.Slugify, kept local so this package
// does not depend on the organization domain for a formatting rule.
func Slugify(title string) string {
	var out strings.Builder
	pending := false

	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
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

// ValidSlug reports whether a candidate slug is safe to use as a file name.
func ValidSlug(slug string) bool {
	if slug == "" || len([]rune(slug)) > MaxTitleLen {
		return false
	}
	if strings.HasPrefix(slug, "-") || strings.HasSuffix(slug, "-") {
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

// Open reports whether a goal still represents work in flight — used to
// enforce the maximum-open-goals limit and to order listings.
func (g Goal) Open() bool {
	switch g.Status {
	case StatusAchieved, StatusCancelled, StatusArchived:
		return false
	default:
		return true
	}
}

// Merge combines two label/criteria lists, preserving order and dropping
// duplicates and blanks.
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
