package project

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// ErrInvalidMetadata reports project.yaml that cannot be trusted.
var ErrInvalidMetadata = errors.New("invalid project metadata")

// Metadata is .foundry/project.yaml: the durable identity of a project.
type Metadata struct {
	Version    int        `yaml:"version" json:"version"`
	ID         string     `yaml:"id" json:"id"`
	Name       string     `yaml:"name" json:"name"`
	Repository Repository `yaml:"repository" json:"repository"`
	CreatedAt  time.Time  `yaml:"created_at" json:"created_at"`
	UpdatedAt  time.Time  `yaml:"updated_at" json:"updated_at"`
}

// Repository records where the project lives. Paths are stored relative so a
// checked-in project.yaml stays valid on every machine.
type Repository struct {
	Root          string `yaml:"root" json:"root"`
	Remote        string `yaml:"remote" json:"remote"`
	DefaultBranch string `yaml:"default_branch" json:"default_branch"`
}

// NewMetadata builds metadata for a freshly initialized project.
func NewMetadata(id, name string, repo Repository, now time.Time) Metadata {
	return Metadata{
		Version:    schema.Version,
		ID:         id,
		Name:       name,
		Repository: repo,
		CreatedAt:  now.UTC(),
		UpdatedAt:  now.UTC(),
	}
}

// NameFromRoot infers a project name from the repository directory name.
func NameFromRoot(root string) string {
	name := filepath.Base(filepath.Clean(root))
	if name == "." || name == string(filepath.Separator) || name == "" {
		return "project"
	}
	return name
}

// Validate checks metadata read from disk.
func Validate(m Metadata) error {
	if err := schema.Check("project metadata", m.Version); err != nil {
		return err
	}
	if strings.TrimSpace(m.ID) == "" {
		return fmt.Errorf("%w: missing project id", ErrInvalidMetadata)
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("%w: missing project name", ErrInvalidMetadata)
	}
	if m.CreatedAt.IsZero() {
		return fmt.Errorf("%w: missing created_at", ErrInvalidMetadata)
	}
	if m.UpdatedAt.IsZero() {
		return fmt.Errorf("%w: missing updated_at", ErrInvalidMetadata)
	}
	if m.UpdatedAt.Before(m.CreatedAt) {
		return fmt.Errorf("%w: updated_at precedes created_at", ErrInvalidMetadata)
	}
	if filepath.IsAbs(m.Repository.Root) {
		return fmt.Errorf("%w: repository root must be relative, got %q", ErrInvalidMetadata, m.Repository.Root)
	}
	return nil
}

// Merge folds freshly observed repository details into existing metadata,
// preserving the project identity. UpdatedAt only moves when something
// meaningful actually changed, so re-initialising a project does not churn the
// file or its diff.
func Merge(existing, observed Metadata, now time.Time) Metadata {
	merged := existing
	merged.Version = schema.Version
	merged.Name = observed.Name
	merged.Repository = observed.Repository

	if strings.TrimSpace(merged.ID) == "" {
		merged.ID = observed.ID
	}
	if merged.CreatedAt.IsZero() {
		merged.CreatedAt = observed.CreatedAt
	}

	if changed(existing, merged) {
		merged.UpdatedAt = now.UTC()
	}
	return merged
}

func changed(before, after Metadata) bool {
	return before.Version != after.Version ||
		before.ID != after.ID ||
		before.Name != after.Name ||
		before.Repository != after.Repository ||
		!before.CreatedAt.Equal(after.CreatedAt)
}
