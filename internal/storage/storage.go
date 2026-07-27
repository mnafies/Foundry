// Package storage is the only place Foundry touches the filesystem for runtime
// data. Domain packages ask it to read and write typed documents; they never
// call os.WriteFile themselves.
//
// Every write is atomic (temp file in the destination directory, fsync,
// rename), so a crashed or failed write can never leave a half-written runtime
// file behind.
package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Errors returned by this package. Callers distinguish them with errors.Is.
var (
	// ErrNotFound reports a missing file.
	ErrNotFound = errors.New("not found")

	// ErrMalformed reports a file whose contents could not be parsed.
	ErrMalformed = errors.New("malformed data")

	// ErrTooLarge reports a file beyond the read limit.
	ErrTooLarge = errors.New("file too large")
)

// File and directory permissions. Nothing Foundry writes is group- or
// world-writable.
const (
	FileMode fs.FileMode = 0o644
	DirMode  fs.FileMode = 0o755
)

// MaxReadBytes caps any single runtime document. Runtime files are
// human-scale; anything larger is a mistake or an attack, not a project.
const MaxReadBytes int64 = 4 << 20 // 4 MiB

// ReadYAML decodes the YAML document at path into v.
func ReadYAML(path string, v any) error {
	data, err := ReadBytes(path)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w: %v", path, ErrMalformed, err)
	}
	return nil
}

// WriteYAML atomically encodes v as YAML at path, creating parent directories.
func WriteYAML(path string, v any) error {
	data, err := yaml.Marshal(v)
	if err != nil {
		return fmt.Errorf("%s: encode yaml: %w", path, err)
	}
	return WriteBytes(path, data)
}

// ReadText reads a text document.
func ReadText(path string) (string, error) {
	data, err := ReadBytes(path)
	return string(data), err
}

// WriteText atomically writes a text document.
func WriteText(path, content string) error {
	return WriteBytes(path, []byte(content))
}

// ReadBytes reads a runtime file, enforcing the size cap.
func ReadBytes(path string) ([]byte, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%s: %w", path, ErrNotFound)
	case err != nil:
		return nil, fmt.Errorf("stat %s: %w", path, err)
	case info.IsDir():
		return nil, fmt.Errorf("%s: %w: expected a file", path, ErrMalformed)
	case info.Size() > MaxReadBytes:
		return nil, fmt.Errorf("%s: %w: %d bytes", path, ErrTooLarge, info.Size())
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return data, nil
}

// WriteBytes atomically writes data to path.
//
// The temporary file is created in the destination directory so the final
// rename stays on one filesystem and is therefore atomic.
func WriteBytes(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := EnsureDir(dir); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()

	// From here on, any failure must leave the destination untouched.
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync %s: %w", path, err)
	}
	if err := tmp.Chmod(FileMode); err != nil {
		cleanup()
		return fmt.Errorf("chmod %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("rename into %s: %w", path, err)
	}
	return nil
}

// Copy duplicates a file, used when taking backups before a forced rewrite.
func Copy(src, dst string) error {
	data, err := ReadBytes(src)
	if err != nil {
		return err
	}
	return WriteBytes(dst, data)
}

// EnsureDir creates dir and its parents if needed.
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, DirMode); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	return nil
}

// Exists reports whether path exists. A stat error other than "not exist" is
// returned, so a permission problem is never mistaken for absence.
func Exists(path string) (bool, error) {
	_, err := os.Stat(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, fmt.Errorf("stat %s: %w", path, err)
	}
}

// IsEmpty reports whether path is missing or holds no meaningful bytes.
// Backups are skipped for empty files.
func IsEmpty(path string) (bool, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return true, nil
	case err != nil:
		return false, fmt.Errorf("stat %s: %w", path, err)
	}
	return info.Size() == 0, nil
}
