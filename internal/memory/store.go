package memory

import (
	"fmt"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/storage"
)

// Store reads and writes the per-category memory files.
//
// It is constructed with the resolved absolute path of each category file, so
// it never derives paths itself: path safety is settled by the runtime layout
// before the store ever sees them.
type Store struct {
	paths map[Category]string
	clock clock.Clock
	ids   id.Generator
}

// NewStore builds a Store over the given category files.
func NewStore(paths map[Category]string, c clock.Clock, g id.Generator) *Store {
	resolved := make(map[Category]string, len(paths))
	for category, path := range paths {
		resolved[category] = path
	}
	return &Store{paths: resolved, clock: clock.Or(c), ids: id.Or(g)}
}

// Path returns the file backing a category.
func (s *Store) Path(category Category) (string, error) {
	path, ok := s.paths[category]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrUnknownCategory, category)
	}
	return path, nil
}

// Load reads and validates one category file.
func (s *Store) Load(category Category) (File, error) {
	path, err := s.Path(category)
	if err != nil {
		return File{}, err
	}

	var file File
	if err := storage.ReadYAML(path, &file); err != nil {
		return File{}, err
	}
	if file.Entries == nil {
		file.Entries = []Entry{}
	}
	if err := Validate(category, file); err != nil {
		return File{}, fmt.Errorf("%s: %w", path, err)
	}

	// The category is implied by the file; fill it in so callers that merge
	// categories never see a blank one.
	for i := range file.Entries {
		file.Entries[i].Category = category
	}
	return file, nil
}

// Add appends an entry to a category and writes the file atomically.
func (s *Store) Add(category Category, in Input) (Entry, error) {
	path, err := s.Path(category)
	if err != nil {
		return Entry{}, err
	}
	normalized, err := in.normalize()
	if err != nil {
		return Entry{}, err
	}

	file, err := s.Load(category)
	if err != nil {
		return Entry{}, err
	}
	if len(file.Entries) >= MaxEntries {
		return Entry{}, fmt.Errorf("%w: %s memory already holds the maximum of %d entries",
			ErrInvalidEntry, category, MaxEntries)
	}

	now := s.clock.Now().UTC()
	entry := Entry{
		ID:        s.ids.NewID(id.PrefixMemory),
		Category:  category,
		Title:     normalized.Title,
		Content:   normalized.Content,
		Tags:      normalized.Tags,
		Source:    normalized.Source,
		CreatedAt: now,
		UpdatedAt: now,
	}

	file.Version = fileVersion(file.Version)
	file.Entries = append(file.Entries, entry)
	if err := storage.WriteYAML(path, file); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

// Filter narrows a listing.
type Filter struct {
	// Category limits results to one category; empty means all categories.
	Category Category

	// Tag limits results to entries carrying the tag; empty means any.
	Tag string
}

// List returns matching entries, newest first.
func (s *Store) List(filter Filter) ([]Entry, error) {
	categories := Categories()
	if filter.Category != "" {
		if _, ok := s.paths[filter.Category]; !ok {
			return nil, fmt.Errorf("%w: %q", ErrUnknownCategory, filter.Category)
		}
		categories = []Category{filter.Category}
	}

	entries := []Entry{}
	for _, category := range categories {
		file, err := s.Load(category)
		if err != nil {
			return nil, err
		}
		for _, entry := range file.Entries {
			if filter.Tag != "" && !entry.HasTag(filter.Tag) {
				continue
			}
			entries = append(entries, entry)
		}
	}

	Sort(entries)
	return entries, nil
}

// LoadAll reads every category, keyed by category.
func (s *Store) LoadAll() (map[Category][]Entry, error) {
	all := make(map[Category][]Entry, len(s.paths))
	for _, category := range Categories() {
		if _, ok := s.paths[category]; !ok {
			continue
		}
		file, err := s.Load(category)
		if err != nil {
			return nil, err
		}
		entries := file.Entries
		Sort(entries)
		all[category] = entries
	}
	return all, nil
}

func fileVersion(v int) int {
	if v == 0 {
		return 1
	}
	return v
}
