// Package task manages a project's actionable units of work: what needs
// doing, who is doing it, what it depends on, and what proves it is done.
//
// A task lives beside the rest of the runtime, in .foundry/work/tasks/, and is
// an optional extension of schema version 1: a project without one remains
// valid. Tasks may optionally belong to a goal (internal/goal), which this
// package reads by ID but never writes.
package task

import (
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// Limits on task fields.
const (
	MaxTitleLen             = 200
	MaxDescriptionLen       = 20000
	MaxAcceptanceCriteria   = 100
	MaxEvidenceEntries      = 100
	MaxLabels               = 50
	MaxLabelLen             = 80
	HardCapAssigneesPerTask = 20
	HardCapDependencies     = 500
	HardCapTasks            = 50000
)

// Type is the kind of work a task represents.
type Type string

// Supported task types.
const (
	TypeProduct       Type = "product"
	TypeArchitecture  Type = "architecture"
	TypeFeature       Type = "feature"
	TypeBug           Type = "bug"
	TypeSecurity      Type = "security"
	TypeTesting       Type = "testing"
	TypeDevOps        Type = "devops"
	TypeDocumentation Type = "documentation"
	TypeResearch      Type = "research"
	TypeReview        Type = "review"
	TypeMaintenance   Type = "maintenance"
	TypeRelease       Type = "release"
)

// Types lists every supported task type.
func Types() []Type {
	return []Type{
		TypeProduct, TypeArchitecture, TypeFeature, TypeBug, TypeSecurity, TypeTesting,
		TypeDevOps, TypeDocumentation, TypeResearch, TypeReview, TypeMaintenance, TypeRelease,
	}
}

// RecommendedRole maps a task type to the role best suited for it. This is a
// recommendation surfaced as a warning, never an enforced assignment.
func RecommendedRole(t Type) string {
	switch t {
	case TypeProduct:
		return "product"
	case TypeArchitecture:
		return "architect"
	case TypeFeature, TypeBug:
		return "backend"
	case TypeSecurity:
		return "security"
	case TypeTesting:
		return "qa"
	case TypeDevOps:
		return "devops"
	case TypeDocumentation:
		return "documentation"
	case TypeReview:
		return "reviewer"
	default:
		return ""
	}
}

// Status is a task's lifecycle state.
type Status string

// Task statuses.
const (
	StatusDraft      Status = "draft"
	StatusReady      Status = "ready"
	StatusAssigned   Status = "assigned"
	StatusInProgress Status = "in_progress"
	StatusBlocked    Status = "blocked"
	StatusInReview   Status = "in_review"
	StatusCompleted  Status = "completed"
	StatusCancelled  Status = "cancelled"
	StatusArchived   Status = "archived"
)

// Statuses lists every lifecycle status.
func Statuses() []Status {
	return []Status{
		StatusDraft, StatusReady, StatusAssigned, StatusInProgress, StatusBlocked,
		StatusInReview, StatusCompleted, StatusCancelled, StatusArchived,
	}
}

// Active reports whether a task still represents live work, for capacity and
// readiness accounting.
func (s Status) Active() bool {
	switch s {
	case StatusCompleted, StatusCancelled, StatusArchived:
		return false
	default:
		return true
	}
}

// Priority mirrors goal.Priority; tasks and goals share the same vocabulary.
type Priority string

// Task priorities.
const (
	PriorityLow      Priority = "low"
	PriorityMedium   Priority = "medium"
	PriorityHigh     Priority = "high"
	PriorityCritical Priority = "critical"
)

// Priorities lists every accepted priority, most important first.
func Priorities() []Priority {
	return []Priority{PriorityCritical, PriorityHigh, PriorityMedium, PriorityLow}
}

// Risk is how risky a task's execution is judged to be.
type Risk string

// Risk levels.
const (
	RiskLow    Risk = "low"
	RiskMedium Risk = "medium"
	RiskHigh   Risk = "high"
)

// Risks lists every accepted risk level.
func Risks() []Risk { return []Risk{RiskLow, RiskMedium, RiskHigh} }

// Complexity is an estimate of how much work a task represents.
type Complexity string

// Complexity levels.
const (
	ComplexityLow    Complexity = "low"
	ComplexityMedium Complexity = "medium"
	ComplexityHigh   Complexity = "high"
)

// Complexities lists every accepted complexity level.
func Complexities() []Complexity {
	return []Complexity{ComplexityLow, ComplexityMedium, ComplexityHigh}
}

// Assignment records who is doing a task.
type Assignment struct {
	AgentIDs   []string   `yaml:"agent_ids" json:"agent_ids"`
	AssignedAt *time.Time `yaml:"assigned_at" json:"assigned_at"`
}

// Dependencies records the task graph edges owned by this task's file.
// Blocks is derived at read time from other tasks' Requires, never trusted as
// stored data — it exists on the struct only so a query result can carry it
// alongside Requires without a second return value everywhere.
type Dependencies struct {
	Requires []string `yaml:"requires" json:"requires"`
	Blocks   []string `yaml:"-" json:"blocks"`
}

// Review records this task's review policy and state.
type Review struct {
	Required        bool         `yaml:"required" json:"required"`
	ReviewerAgentID string       `yaml:"reviewer_agent_id" json:"reviewer_agent_id"`
	Status          ReviewStatus `yaml:"status" json:"status"`
	Summary         string       `yaml:"summary,omitempty" json:"summary,omitempty"`
	ReviewedAt      *time.Time   `yaml:"reviewed_at,omitempty" json:"reviewed_at,omitempty"`
}

// ReviewStatus is where a task's review stands.
type ReviewStatus string

// Review statuses.
const (
	ReviewNone     ReviewStatus = "none"
	ReviewPending  ReviewStatus = "pending"
	ReviewApproved ReviewStatus = "approved"
	ReviewRejected ReviewStatus = "rejected"
)

// Execution records how a task is meant to run.
type Execution struct {
	EstimatedComplexity Complexity `yaml:"estimated_complexity" json:"estimated_complexity"`
	Risk                Risk       `yaml:"risk" json:"risk"`
	ProviderPreference  string     `yaml:"provider_preference" json:"provider_preference"`
	Parallelizable      bool       `yaml:"parallelizable" json:"parallelizable"`
}

// Result records what a completed task produced.
type Result struct {
	Summary     string     `yaml:"summary,omitempty" json:"summary,omitempty"`
	Evidence    []string   `yaml:"evidence,omitempty" json:"evidence,omitempty"`
	CompletedBy string     `yaml:"completed_by,omitempty" json:"completed_by,omitempty"`
	CompletedAt *time.Time `yaml:"completed_at,omitempty" json:"completed_at,omitempty"`
}

// Blocker records why a task is currently blocked.
type Blocker struct {
	Reason    string     `yaml:"reason,omitempty" json:"reason,omitempty"`
	BlockedAt *time.Time `yaml:"blocked_at,omitempty" json:"blocked_at,omitempty"`
	// PreviousStatus is where the task was before it was blocked, so unblock
	// can offer it back without the caller having to remember.
	PreviousStatus Status `yaml:"previous_status,omitempty" json:"previous_status,omitempty"`
}

// Task is one actionable unit of work — the contents of a single file under
// .foundry/work/tasks/.
type Task struct {
	Version int `yaml:"version" json:"version"`

	ID     string `yaml:"id" json:"id"`
	Slug   string `yaml:"slug" json:"slug"`
	GoalID string `yaml:"goal_id" json:"goal_id"`

	Title       string `yaml:"title" json:"title"`
	Description string `yaml:"description" json:"description"`

	Type     Type     `yaml:"type" json:"type"`
	Status   Status   `yaml:"status" json:"status"`
	Priority Priority `yaml:"priority" json:"priority"`

	Department string `yaml:"department" json:"department"`

	Assignment   Assignment   `yaml:"assignment" json:"assignment"`
	Dependencies Dependencies `yaml:"dependencies" json:"dependencies"`

	AcceptanceCriteria []string `yaml:"acceptance_criteria" json:"acceptance_criteria"`
	Labels             []string `yaml:"labels,omitempty" json:"labels,omitempty"`

	Review    Review    `yaml:"review" json:"review"`
	Execution Execution `yaml:"execution" json:"execution"`
	Result    Result    `yaml:"result" json:"result"`
	Blocker   Blocker   `yaml:"blocker" json:"blocker"`

	CreatedAt   time.Time  `yaml:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `yaml:"updated_at" json:"updated_at"`
	StartedAt   *time.Time `yaml:"started_at" json:"started_at"`
	CompletedAt *time.Time `yaml:"completed_at" json:"completed_at"`
	CancelledAt *time.Time `yaml:"cancelled_at" json:"cancelled_at"`
}

// New builds a task record at the current schema version.
func New(id, slug, title string, taskType Type, now time.Time) Task {
	return Task{
		Version:            schema.Version,
		ID:                 id,
		Slug:               slug,
		Title:              strings.TrimSpace(title),
		Type:               taskType,
		Status:             StatusDraft,
		Priority:           PriorityMedium,
		AcceptanceCriteria: []string{},
		Dependencies:       Dependencies{Requires: []string{}},
		Review:             Review{Status: ReviewNone},
		Execution:          Execution{EstimatedComplexity: ComplexityMedium, Risk: RiskMedium},
		CreatedAt:          now.UTC(),
		UpdatedAt:          now.UTC(),
	}
}

// Slugify turns a display title into a slug.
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

// Merge combines two string lists, preserving order and dropping duplicates
// and blanks.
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

// HasDependency reports whether the task requires dependencyID.
func (t Task) HasDependency(dependencyID string) bool {
	for _, d := range t.Dependencies.Requires {
		if d == dependencyID {
			return true
		}
	}
	return false
}

// HasAssignee reports whether agentID is already assigned.
func (t Task) HasAssignee(agentID string) bool {
	for _, a := range t.Assignment.AgentIDs {
		if a == agentID {
			return true
		}
	}
	return false
}
