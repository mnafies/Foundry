package memory

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/storage"
)

var base = time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)

// newTestStore builds a store over empty files with a controllable clock and
// deterministic identifiers.
func newTestStore(t *testing.T) (*Store, *time.Time) {
	t.Helper()

	dir := t.TempDir()
	paths := map[Category]string{
		Decision: filepath.Join(dir, "decisions.yaml"),
		Fact:     filepath.Join(dir, "facts.yaml"),
		Lesson:   filepath.Join(dir, "lessons.yaml"),
	}
	for _, path := range paths {
		if err := storage.WriteYAML(path, NewFile()); err != nil {
			t.Fatal(err)
		}
	}

	now := base
	moving := clock.Func(func() time.Time { return now })
	return NewStore(paths, moving, id.Sequence()), &now
}

func TestAddStoresEntryInEveryCategory(t *testing.T) {
	for _, category := range Categories() {
		t.Run(string(category), func(t *testing.T) {
			store, _ := newTestStore(t)

			entry, err := store.Add(category, Input{
				Title:   "Title for " + string(category),
				Content: "Content for " + string(category),
				Tags:    []string{"Architecture", "architecture", " runtime "},
			})
			if err != nil {
				t.Fatalf("Add() error = %v", err)
			}

			if entry.Category != category {
				t.Errorf("Category = %q, want %q", entry.Category, category)
			}
			if !strings.HasPrefix(entry.ID, "mem_") {
				t.Errorf("ID = %q, want a mem_ prefix", entry.ID)
			}
			if entry.Source != SourceHuman {
				t.Errorf("Source = %q, want the human default", entry.Source)
			}
			if !entry.CreatedAt.Equal(base) || !entry.UpdatedAt.Equal(base) {
				t.Errorf("timestamps = %v/%v, want the injected clock value %v", entry.CreatedAt, entry.UpdatedAt, base)
			}
			// Tags are normalised and de-duplicated.
			if got, want := strings.Join(entry.Tags, ","), "architecture,runtime"; got != want {
				t.Errorf("Tags = %q, want %q", got, want)
			}

			reloaded, err := store.Load(category)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if len(reloaded.Entries) != 1 {
				t.Fatalf("file holds %d entries, want 1", len(reloaded.Entries))
			}
		})
	}
}

func TestParseCategoryRejectsUnknownValues(t *testing.T) {
	for _, valid := range []string{"decision", "FACT", " lesson "} {
		if _, err := ParseCategory(valid); err != nil {
			t.Errorf("ParseCategory(%q) error = %v, want nil", valid, err)
		}
	}
	for _, invalid := range []string{"", "opinion", "decisions", "note"} {
		if _, err := ParseCategory(invalid); !errors.Is(err, ErrUnknownCategory) {
			t.Errorf("ParseCategory(%q) error = %v, want ErrUnknownCategory", invalid, err)
		}
	}
}

func TestAddRejectsInvalidInput(t *testing.T) {
	store, _ := newTestStore(t)

	tests := map[string]Input{
		"empty title":       {Title: "   ", Content: "content"},
		"empty content":     {Title: "title", Content: "\n\t "},
		"oversized title":   {Title: strings.Repeat("t", MaxTitleLen+1), Content: "content"},
		"oversized content": {Title: "title", Content: strings.Repeat("c", MaxContentLen+1)},
		"too many tags":     {Title: "title", Content: "content", Tags: manyTags(MaxTags + 1)},
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := store.Add(Decision, input); !errors.Is(err, ErrInvalidEntry) {
				t.Errorf("Add() error = %v, want ErrInvalidEntry", err)
			}
		})
	}
}

func TestAddRejectsUnknownCategory(t *testing.T) {
	store, _ := newTestStore(t)

	if _, err := store.Add(Category("opinion"), Input{Title: "t", Content: "c"}); !errors.Is(err, ErrUnknownCategory) {
		t.Errorf("Add() error = %v, want ErrUnknownCategory", err)
	}
}

func TestListFiltersByCategoryAndTag(t *testing.T) {
	store, now := newTestStore(t)

	add(t, store, now, Decision, "Adopt YAML", "architecture")
	add(t, store, now, Fact, "Module path is github.com/mnafies/foundry", "repo")
	add(t, store, now, Lesson, "Placeholders are not completion", "architecture")

	all, err := store.List(Filter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 3 {
		t.Errorf("List() returned %d entries, want 3", len(all))
	}

	decisions, err := store.List(Filter{Category: Decision})
	if err != nil {
		t.Fatalf("List(category) error = %v", err)
	}
	if len(decisions) != 1 || decisions[0].Category != Decision {
		t.Errorf("List(category=decision) = %+v", decisions)
	}

	tagged, err := store.List(Filter{Tag: "ARCHITECTURE"})
	if err != nil {
		t.Fatalf("List(tag) error = %v", err)
	}
	if len(tagged) != 2 {
		t.Errorf("List(tag=architecture) returned %d entries, want 2", len(tagged))
	}
}

func TestListIsNewestFirstAndDeterministic(t *testing.T) {
	store, now := newTestStore(t)

	add(t, store, now, Decision, "oldest", "")
	add(t, store, now, Decision, "middle", "")
	add(t, store, now, Fact, "newest", "")

	first, err := store.List(Filter{})
	if err != nil {
		t.Fatal(err)
	}
	titles := []string{first[0].Title, first[1].Title, first[2].Title}
	if want := []string{"newest", "middle", "oldest"}; !equal(titles, want) {
		t.Errorf("order = %v, want %v", titles, want)
	}

	// Same inputs, same order, every time.
	second, err := store.List(Filter{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatalf("ordering is not deterministic at index %d", i)
		}
	}
}

// Entries created in the same instant still order deterministically.
func TestSortBreaksTimestampTiesByID(t *testing.T) {
	entries := []Entry{
		{ID: "mem_a", CreatedAt: base},
		{ID: "mem_c", CreatedAt: base},
		{ID: "mem_b", CreatedAt: base},
	}
	Sort(entries)

	if got := []string{entries[0].ID, entries[1].ID, entries[2].ID}; !equal(got, []string{"mem_c", "mem_b", "mem_a"}) {
		t.Errorf("order = %v, want descending IDs", got)
	}
}

func TestValidateDetectsDuplicateIDs(t *testing.T) {
	file := File{Version: 1, Entries: []Entry{
		{ID: "mem_1", Title: "a", Content: "a", CreatedAt: base, UpdatedAt: base},
		{ID: "mem_1", Title: "b", Content: "b", CreatedAt: base, UpdatedAt: base},
	}}

	if err := Validate(Decision, file); !errors.Is(err, ErrDuplicateID) {
		t.Errorf("Validate() error = %v, want ErrDuplicateID", err)
	}
}

func TestValidateRejectsUnsupportedSchemaVersion(t *testing.T) {
	if err := Validate(Decision, File{Version: 99}); err == nil {
		t.Error("Validate() = nil, want an unsupported schema error")
	}
}

func TestValidateRejectsEntryFromAnotherCategory(t *testing.T) {
	file := File{Version: 1, Entries: []Entry{
		{ID: "mem_1", Category: Fact, Title: "a", Content: "a", CreatedAt: base, UpdatedAt: base},
	}}

	if err := Validate(Decision, file); !errors.Is(err, ErrInvalidEntry) {
		t.Errorf("Validate() error = %v, want ErrInvalidEntry", err)
	}
}

func add(t *testing.T, store *Store, now *time.Time, category Category, title, tag string) Entry {
	t.Helper()

	// Advance the injected clock so ordering is unambiguous.
	*now = now.Add(time.Minute)

	input := Input{Title: title, Content: "content of " + title}
	if tag != "" {
		input.Tags = []string{tag}
	}
	entry, err := store.Add(category, input)
	if err != nil {
		t.Fatalf("Add(%s) error = %v", category, err)
	}
	return entry
}

func manyTags(n int) []string {
	tags := make([]string, 0, n)
	for i := 0; i < n; i++ {
		tags = append(tags, string(rune('a'+i))+"tag")
	}
	return tags
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
