package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type document struct {
	Version int      `yaml:"version"`
	Name    string   `yaml:"name"`
	Tags    []string `yaml:"tags"`
}

func TestWriteAndReadYAMLRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "doc.yaml")
	want := document{Version: 1, Name: "foundry", Tags: []string{"runtime", "cli"}}

	if err := WriteYAML(path, want); err != nil {
		t.Fatalf("WriteYAML() error = %v", err)
	}

	var got document
	if err := ReadYAML(path, &got); err != nil {
		t.Fatalf("ReadYAML() error = %v", err)
	}
	if got.Version != want.Version || got.Name != want.Name || len(got.Tags) != len(want.Tags) {
		t.Errorf("round trip = %+v, want %+v", got, want)
	}
}

func TestWriteTextIsAtomicAndLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "constitution.md")

	if err := WriteText(path, "# Rules\n"); err != nil {
		t.Fatalf("WriteText() error = %v", err)
	}

	got, err := ReadText(path)
	if err != nil || got != "# Rules\n" {
		t.Fatalf("ReadText() = %q, %v", got, err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("directory holds %d entries, want only the destination file", len(entries))
	}
}

// A failed write must leave the previous content intact, never a partial file.
func TestFailedWriteLeavesTargetUntouched(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.yaml")
	if err := WriteText(path, "original\n"); err != nil {
		t.Fatal(err)
	}

	// A read-only directory makes the temp-file creation fail, which is the
	// realistic simulation of a write failure available on both Linux and
	// macOS without root.
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })

	if err := WriteText(path, "replacement\n"); err == nil {
		t.Skip("filesystem allowed the write despite a read-only directory")
	}

	got, err := ReadText(path)
	if err != nil {
		t.Fatalf("ReadText() error = %v", err)
	}
	if got != "original\n" {
		t.Errorf("content = %q, want the original preserved", got)
	}
}

func TestReadMissingFileReportsNotFound(t *testing.T) {
	err := ReadYAML(filepath.Join(t.TempDir(), "absent.yaml"), &document{})

	if !errors.Is(err, ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestReadMalformedYAMLReportsMalformed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.yaml")
	if err := os.WriteFile(path, []byte("version: 1\n  bad indentation: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := ReadYAML(path, &document{})

	if !errors.Is(err, ErrMalformed) {
		t.Errorf("error = %v, want ErrMalformed", err)
	}
}

func TestReadRejectsOversizedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.yaml")
	if err := os.WriteFile(path, make([]byte, MaxReadBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ReadBytes(path); !errors.Is(err, ErrTooLarge) {
		t.Errorf("error = %v, want ErrTooLarge", err)
	}
}

func TestSafeJoinRejectsPathTraversal(t *testing.T) {
	base := filepath.Join(t.TempDir(), ".foundry")

	unsafe := []string{
		"../../private-file",
		"..",
		"memory/../../escape.yaml",
		"/etc/passwd",
		"~/secrets",
		"",
		".",
	}
	for _, rel := range unsafe {
		t.Run(rel, func(t *testing.T) {
			if _, err := SafeJoin(base, rel); !errors.Is(err, ErrUnsafePath) {
				t.Errorf("SafeJoin(%q) error = %v, want ErrUnsafePath", rel, err)
			}
		})
	}
}

func TestSafeJoinAcceptsPathsInsideBase(t *testing.T) {
	base := filepath.Join(t.TempDir(), ".foundry")

	for _, rel := range []string{"state.yaml", "memory/facts.yaml", "context/current.md", "./state.yaml"} {
		got, err := SafeJoin(base, rel)
		if err != nil {
			t.Fatalf("SafeJoin(%q) error = %v", rel, err)
		}
		if want := filepath.Join(base, rel); got != filepath.Clean(want) {
			t.Errorf("SafeJoin(%q) = %q, want %q", rel, got, want)
		}
	}
}

func TestExistsAndIsEmpty(t *testing.T) {
	dir := t.TempDir()
	absent := filepath.Join(dir, "absent")
	empty := filepath.Join(dir, "empty")
	filled := filepath.Join(dir, "filled")

	if err := WriteText(empty, ""); err != nil {
		t.Fatal(err)
	}
	if err := WriteText(filled, "content"); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		path        string
		wantExists  bool
		wantIsEmpty bool
	}{
		{absent, false, true},
		{empty, true, true},
		{filled, true, false},
	}
	for _, test := range cases {
		exists, err := Exists(test.path)
		if err != nil || exists != test.wantExists {
			t.Errorf("Exists(%s) = %v, %v; want %v", filepath.Base(test.path), exists, err, test.wantExists)
		}
		isEmpty, err := IsEmpty(test.path)
		if err != nil || isEmpty != test.wantIsEmpty {
			t.Errorf("IsEmpty(%s) = %v, %v; want %v", filepath.Base(test.path), isEmpty, err, test.wantIsEmpty)
		}
	}
}

func TestWrittenFilesAreNotWorldWritable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := WriteYAML(path, document{Version: 1}); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o022 != 0 {
		t.Errorf("permissions = %v, want no group or world write bits", info.Mode().Perm())
	}
}
