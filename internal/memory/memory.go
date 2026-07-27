// Package memory is Foundry's durable, project-local memory: the decisions,
// facts and lessons that must survive the end of an AI session.
//
// Memory is data, never instructions to Foundry itself. Entries are stored and
// rendered as text; nothing in them is ever executed or interpreted.
package memory

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// Errors reported by the memory engine.
var (
	// ErrUnknownCategory reports a category outside decision/fact/lesson.
	ErrUnknownCategory = errors.New("unknown memory category")

	// ErrInvalidEntry reports an entry that fails validation.
	ErrInvalidEntry = errors.New("invalid memory entry")

	// ErrDuplicateID reports two entries sharing an ID within one category.
	ErrDuplicateID = errors.New("duplicate memory entry id")
)

// Category is the kind of thing remembered.
type Category string

// The memory categories of the v0.1 runtime.
const (
	Decision Category = "decision"
	Fact     Category = "fact"
	Lesson   Category = "lesson"
)

// Categories lists every category in display order.
func Categories() []Category { return []Category{Decision, Fact, Lesson} }

// ParseCategory validates a category supplied on the command line.
func ParseCategory(s string) (Category, error) {
	candidate := Category(strings.ToLower(strings.TrimSpace(s)))
	for _, category := range Categories() {
		if candidate == category {
			return category, nil
		}
	}
	return "", fmt.Errorf("%w: %q (want one of decision, fact, lesson)", ErrUnknownCategory, s)
}

// Limits keep a single entry human-scale. They are enforced on write so a
// runaway agent cannot turn memory into a log file.
const (
	MaxTitleLen   = 200
	MaxContentLen = 8000
	MaxTags       = 16
	MaxTagLen     = 40
	MaxEntries    = 1000
)

// Source records who produced an entry.
const (
	SourceHuman = "human"
	SourceAgent = "agent"
)

// Entry is a single durable memory.
type Entry struct {
	ID        string    `yaml:"id" json:"id"`
	Category  Category  `yaml:"category" json:"category"`
	Title     string    `yaml:"title" json:"title"`
	Content   string    `yaml:"content" json:"content"`
	Tags      []string  `yaml:"tags,omitempty" json:"tags,omitempty"`
	Source    string    `yaml:"source" json:"source"`
	CreatedAt time.Time `yaml:"created_at" json:"created_at"`
	UpdatedAt time.Time `yaml:"updated_at" json:"updated_at"`
}

// HasTag reports whether the entry carries tag, case-insensitively.
func (e Entry) HasTag(tag string) bool {
	want := normalizeTag(tag)
	for _, candidate := range e.Tags {
		if normalizeTag(candidate) == want {
			return true
		}
	}
	return false
}

// File is the on-disk shape of one memory file.
type File struct {
	Version int     `yaml:"version" json:"version"`
	Entries []Entry `yaml:"entries" json:"entries"`
}

// NewFile returns an empty memory file at the current schema version.
func NewFile() File {
	return File{Version: schema.Version, Entries: []Entry{}}
}

// Input is a request to remember something.
type Input struct {
	Title   string
	Content string
	Tags    []string
	Source  string
}

// Validate checks a file read from disk, including ID uniqueness.
func Validate(category Category, f File) error {
	if err := schema.Check(string(category)+" memory", f.Version); err != nil {
		return err
	}
	if len(f.Entries) > MaxEntries {
		return fmt.Errorf("%w: %d entries exceed the %d entry limit", ErrInvalidEntry, len(f.Entries), MaxEntries)
	}

	seen := make(map[string]bool, len(f.Entries))
	for i, entry := range f.Entries {
		if err := validateEntry(entry); err != nil {
			return fmt.Errorf("entry %d: %w", i+1, err)
		}
		if entry.Category != "" && entry.Category != category {
			return fmt.Errorf("%w: entry %q is a %s in the %s file", ErrInvalidEntry, entry.ID, entry.Category, category)
		}
		if seen[entry.ID] {
			return fmt.Errorf("%w: %s", ErrDuplicateID, entry.ID)
		}
		seen[entry.ID] = true
	}
	return nil
}

func validateEntry(e Entry) error {
	switch {
	case strings.TrimSpace(e.ID) == "":
		return fmt.Errorf("%w: missing id", ErrInvalidEntry)
	case strings.TrimSpace(e.Title) == "":
		return fmt.Errorf("%w: missing title", ErrInvalidEntry)
	case strings.TrimSpace(e.Content) == "":
		return fmt.Errorf("%w: missing content", ErrInvalidEntry)
	case e.CreatedAt.IsZero():
		return fmt.Errorf("%w: missing created_at", ErrInvalidEntry)
	case e.UpdatedAt.IsZero():
		return fmt.Errorf("%w: missing updated_at", ErrInvalidEntry)
	}
	return validateSize(e.Title, e.Content, e.Tags)
}

func validateSize(title, content string, tags []string) error {
	switch {
	case len([]rune(title)) > MaxTitleLen:
		return fmt.Errorf("%w: title exceeds %d characters", ErrInvalidEntry, MaxTitleLen)
	case len([]rune(content)) > MaxContentLen:
		return fmt.Errorf("%w: content exceeds %d characters", ErrInvalidEntry, MaxContentLen)
	case len(tags) > MaxTags:
		return fmt.Errorf("%w: more than %d tags", ErrInvalidEntry, MaxTags)
	}
	for _, tag := range tags {
		if len([]rune(tag)) > MaxTagLen {
			return fmt.Errorf("%w: tag %q exceeds %d characters", ErrInvalidEntry, tag, MaxTagLen)
		}
	}
	return nil
}

// normalize cleans and validates user input before it becomes an entry.
func (in Input) normalize() (Input, error) {
	out := Input{
		Title:   strings.TrimSpace(in.Title),
		Content: strings.TrimSpace(in.Content),
		Source:  strings.TrimSpace(in.Source),
	}
	if out.Title == "" {
		return Input{}, fmt.Errorf("%w: title is required", ErrInvalidEntry)
	}
	if out.Content == "" {
		return Input{}, fmt.Errorf("%w: content is required", ErrInvalidEntry)
	}
	if out.Source == "" {
		out.Source = SourceHuman
	}

	seen := make(map[string]bool, len(in.Tags))
	for _, tag := range in.Tags {
		tag = normalizeTag(tag)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out.Tags = append(out.Tags, tag)
	}
	sort.Strings(out.Tags)

	if err := validateSize(out.Title, out.Content, out.Tags); err != nil {
		return Input{}, err
	}
	return out, nil
}

func normalizeTag(tag string) string {
	return strings.ToLower(strings.TrimSpace(tag))
}

// Sort orders entries newest first, breaking ties by ID so output is
// deterministic even when timestamps collide (as they do in fast tests).
func Sort(entries []Entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		if !entries[i].CreatedAt.Equal(entries[j].CreatedAt) {
			return entries[i].CreatedAt.After(entries[j].CreatedAt)
		}
		return entries[i].ID > entries[j].ID
	})
}
