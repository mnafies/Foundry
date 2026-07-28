package project

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

func TestDiscoverFindsRootFromTheRootItself(t *testing.T) {
	root := repoWithGitDir(t)

	got, err := Discover(root)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}
	if got != resolve(t, root) {
		t.Errorf("Discover() = %q, want %q", got, root)
	}
}

func TestDiscoverFindsRootFromNestedDirectory(t *testing.T) {
	root := repoWithGitDir(t)
	nested := filepath.Join(root, "internal", "deeply", "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := Discover(nested)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}
	if got != resolve(t, root) {
		t.Errorf("Discover() = %q, want %q", got, root)
	}
}

// A linked worktree or submodule has a .git *file* holding "gitdir: …".
func TestDiscoverSupportsWorktreeGitFile(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, gitMarker), []byte("gitdir: /elsewhere/.git/worktrees/wt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "pkg")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := Discover(nested)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}
	if got != resolve(t, root) {
		t.Errorf("Discover() = %q, want %q", got, root)
	}
}

func TestDiscoverReturnsTypedErrorOutsideRepository(t *testing.T) {
	// t.TempDir() sits under the OS temp root, which is not a repository.
	_, err := Discover(t.TempDir())

	if !errors.Is(err, ErrNotARepository) {
		t.Errorf("Discover() error = %v, want ErrNotARepository", err)
	}
}

func TestNameFromRoot(t *testing.T) {
	tests := map[string]string{
		"/home/dev/foundry":  "foundry",
		"/home/dev/foundry/": "foundry",
		"/":                  "project",
	}
	for root, want := range tests {
		if got := NameFromRoot(root); got != want {
			t.Errorf("NameFromRoot(%q) = %q, want %q", root, got, want)
		}
	}
}

func TestValidateRejectsUntrustworthyMetadata(t *testing.T) {
	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	valid := NewMetadata("prj_1", "foundry", Repository{Root: "."}, now)

	if err := Validate(valid); err != nil {
		t.Fatalf("Validate(valid) = %v, want nil", err)
	}

	tests := map[string]func(Metadata) Metadata{
		"missing id":      func(m Metadata) Metadata { m.ID = ""; return m },
		"missing name":    func(m Metadata) Metadata { m.Name = " "; return m },
		"missing created": func(m Metadata) Metadata { m.CreatedAt = time.Time{}; return m },
		"reversed times":  func(m Metadata) Metadata { m.UpdatedAt = now.Add(-time.Hour); return m },
		"absolute root":   func(m Metadata) Metadata { m.Repository.Root = "/abs"; return m },
		"unsupported schema": func(m Metadata) Metadata {
			m.Version = schema.Version + 99
			return m
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			if err := Validate(mutate(valid)); err == nil {
				t.Error("Validate() = nil, want an error")
			}
		})
	}
}

func TestMergePreservesIdentityAndOnlyStampsRealChanges(t *testing.T) {
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	later := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)

	existing := NewMetadata("prj_original", "foundry", Repository{Root: ".", DefaultBranch: "main"}, created)
	observed := NewMetadata("prj_fresh", "foundry", Repository{Root: ".", DefaultBranch: "main"}, later)

	unchanged := Merge(existing, observed, later)
	if unchanged.ID != "prj_original" {
		t.Errorf("ID = %q, want the original identity preserved", unchanged.ID)
	}
	if !unchanged.CreatedAt.Equal(created) {
		t.Errorf("CreatedAt = %v, want %v", unchanged.CreatedAt, created)
	}
	if !unchanged.UpdatedAt.Equal(created) {
		t.Errorf("UpdatedAt = %v, want it untouched when nothing changed", unchanged.UpdatedAt)
	}

	observed.Repository.Remote = "git@example.invalid:acme/foundry.git"
	changed := Merge(existing, observed, later)
	if !changed.UpdatedAt.Equal(later) {
		t.Errorf("UpdatedAt = %v, want %v after a meaningful change", changed.UpdatedAt, later)
	}
	if changed.ID != "prj_original" {
		t.Errorf("ID = %q, want the original identity preserved", changed.ID)
	}
}

func repoWithGitDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, gitMarker), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func resolve(t *testing.T, path string) string {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}
