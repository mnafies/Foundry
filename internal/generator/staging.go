package generator

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/storage"
	"github.com/mnafies/foundry/internal/template"
)

// stagingPrefix names the temporary workspace. It is created beside the
// destination so the final move is a same-filesystem rename.
const stagingPrefix = ".foundry-staging-"

// backupPrefix names the temporary backup area used when --force replaces
// files. It starts outside the destination — the destination is about to be
// written — and is moved into .foundry/backups once the project is in place.
const backupPrefix = ".foundry-backup-"

// stagingDirMode keeps the workspace private while it is being assembled.
const stagingDirMode fs.FileMode = 0o700

// workspace is a temporary directory holding a project under construction.
type workspace struct {
	dir     string
	cleaned bool
}

// newWorkspace creates a staging directory beside the destination.
func newWorkspace(destination string) (*workspace, error) {
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, storage.DirMode); err != nil {
		return nil, fmt.Errorf("%w: creating %s: %w", ErrGenerationFailed, parent, err)
	}

	dir, err := os.MkdirTemp(parent, stagingPrefix)
	if err != nil {
		return nil, fmt.Errorf("%w: creating a staging directory in %s: %w", ErrGenerationFailed, parent, err)
	}
	if err := os.Chmod(dir, stagingDirMode); err != nil {
		os.RemoveAll(dir)
		return nil, fmt.Errorf("%w: securing the staging directory: %w", ErrGenerationFailed, err)
	}
	return &workspace{dir: dir}, nil
}

// cleanup removes the staging directory. It is safe to call more than once,
// and it is called on both the success and the failure path.
func (w *workspace) cleanup() {
	if w == nil || w.cleaned {
		return
	}
	w.cleaned = true
	os.RemoveAll(w.dir)
}

// path resolves a project-relative path inside the workspace, refusing
// anything that would escape it.
func (w *workspace) path(rel string) (string, error) {
	joined, err := storage.SafeJoin(w.dir, rel)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrGenerationFailed, err)
	}
	return joined, nil
}

// writeRendered writes the rendered templates into the workspace.
func (w *workspace) writeRendered(files []template.Rendered) error {
	for _, file := range files {
		target, err := w.path(file.Path)
		if err != nil {
			return err
		}
		if err := storage.EnsureDir(filepath.Dir(target)); err != nil {
			return err
		}
		if err := storage.WriteBytes(target, file.Content); err != nil {
			return err
		}
		if file.Executable {
			if err := os.Chmod(target, template.ExecutableMode); err != nil {
				return fmt.Errorf("%w: marking %s executable: %w", ErrGenerationFailed, file.Path, err)
			}
		}
	}
	return nil
}

// files lists every generated file, project-relative, excluding the Git
// database — which is repository plumbing, not generated content.
func (w *workspace) files() ([]string, error) {
	var out []string

	err := filepath.WalkDir(w.dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(w.dir, path)
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			return nil
		}
		if entry.IsDir() {
			if rel == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: listing generated files: %w", ErrGenerationFailed, err)
	}

	sort.Strings(out)
	return out, nil
}

// move puts the finished project at its destination.
//
// When the destination does not exist the move is a single rename, so the
// project appears atomically. Otherwise files are merged in one by one, and
// every existing file that would be replaced is backed up first. Nothing is
// ever deleted: files the operator had that Foundry did not generate are left
// exactly where they were.
func (w *workspace) move(destination string, now time.Time) (backupDir string, replaced []string, err error) {
	if _, statErr := os.Stat(destination); os.IsNotExist(statErr) {
		if renameErr := os.Rename(w.dir, destination); renameErr == nil {
			w.cleaned = true
			return "", nil, os.Chmod(destination, storage.DirMode)
		}
		// A rename across filesystems fails; fall through to the copy path.
		if mkErr := os.MkdirAll(destination, storage.DirMode); mkErr != nil {
			return "", nil, fmt.Errorf("%w: creating %s: %w", ErrGenerationFailed, destination, mkErr)
		}
	}

	backups, err := newBackupArea(destination, now)
	if err != nil {
		return "", nil, err
	}

	err = filepath.WalkDir(w.dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(w.dir, path)
		if relErr != nil || rel == "." {
			return relErr
		}

		target := filepath.Join(destination, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, storage.DirMode)
		}

		if _, statErr := os.Stat(target); statErr == nil {
			if backupErr := backups.save(rel, target); backupErr != nil {
				return backupErr
			}
			replaced = append(replaced, filepath.ToSlash(rel))
		}
		return copyFile(path, target)
	})
	if err != nil {
		return "", nil, fmt.Errorf("%w: installing the project into %s: %w", ErrGenerationFailed, destination, err)
	}

	backupDir, err = backups.finalize(destination)
	if err != nil {
		return "", nil, err
	}

	sort.Strings(replaced)
	w.cleanup()
	return backupDir, replaced, nil
}

// backupArea holds copies of files a forced generation replaces.
type backupArea struct {
	dir   string
	stamp string
	used  bool
}

func newBackupArea(destination string, now time.Time) (*backupArea, error) {
	dir, err := os.MkdirTemp(filepath.Dir(destination), backupPrefix)
	if err != nil {
		return nil, fmt.Errorf("%w: creating a backup area: %w", ErrBackupFailed, err)
	}
	if err := os.Chmod(dir, stagingDirMode); err != nil {
		os.RemoveAll(dir)
		return nil, fmt.Errorf("%w: securing the backup area: %w", ErrBackupFailed, err)
	}
	return &backupArea{dir: dir, stamp: now.UTC().Format("20060102T150405Z")}, nil
}

func (b *backupArea) save(rel, source string) error {
	target := filepath.Join(b.dir, rel)
	if err := storage.EnsureDir(filepath.Dir(target)); err != nil {
		return fmt.Errorf("%w: %w", ErrBackupFailed, err)
	}
	if err := copyFile(source, target); err != nil {
		return fmt.Errorf("%w: backing up %s: %w", ErrBackupFailed, rel, err)
	}
	b.used = true
	return nil
}

// finalize moves the backups under the project's runtime, where an operator
// will look for them, and reports the project-relative location.
func (b *backupArea) finalize(destination string) (string, error) {
	if !b.used {
		os.RemoveAll(b.dir)
		return "", nil
	}

	rel := filepath.Join(".foundry", "backups", "generator", b.stamp)
	target := filepath.Join(destination, rel)
	if err := storage.EnsureDir(filepath.Dir(target)); err != nil {
		return "", fmt.Errorf("%w: %w", ErrBackupFailed, err)
	}
	if err := os.Rename(b.dir, target); err != nil {
		return "", fmt.Errorf("%w: storing backups in %s: %w", ErrBackupFailed, rel, err)
	}
	if err := os.Chmod(target, storage.DirMode); err != nil {
		return "", fmt.Errorf("%w: %w", ErrBackupFailed, err)
	}
	return filepath.ToSlash(rel), nil
}

// copyFile duplicates a file, preserving its executable bit.
func copyFile(source, target string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err := storage.EnsureDir(filepath.Dir(target)); err != nil {
		return err
	}
	if err := os.WriteFile(target, data, storage.FileMode); err != nil {
		return err
	}
	if info.Mode()&0o111 != 0 {
		return os.Chmod(target, template.ExecutableMode)
	}
	return nil
}

// isTextFile reports whether a generated file should be scanned for unresolved
// template placeholders.
func isTextFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go", ".md", ".yaml", ".yml", ".json", ".sh", ".mod", ".example", ".txt":
		return true
	}
	switch filepath.Base(path) {
	case "Makefile", "Dockerfile", ".gitignore", ".dockerignore", ".editorconfig", ".env.example":
		return true
	}
	return false
}
