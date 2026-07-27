package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeScript creates an executable POSIX shell script in dir and returns its
// path. Scripts are used rather than compiled binaries so the tests stay fast;
// they are invoked by path, never through a shell interpreter of our own.
func writeScript(t *testing.T, dir, name, body string) string {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("shell-script fixtures are POSIX only")
	}

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func TestLookPathFindsInstalledBinary(t *testing.T) {
	dir := t.TempDir()
	want := writeScript(t, dir, "installed-tool", "echo hi\n")
	t.Setenv("PATH", dir)

	got, err := System().LookPath("installed-tool")
	if err != nil {
		t.Fatalf("LookPath() error = %v, want nil", err)
	}
	if got != want {
		t.Errorf("LookPath() = %q, want %q", got, want)
	}
}

func TestLookPathReportsMissingBinary(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	if _, err := System().LookPath("definitely-not-installed"); !errors.Is(err, ErrNotFound) {
		t.Errorf("LookPath() error = %v, want ErrNotFound", err)
	}
}

func TestLookPathAcceptsAbsolutePath(t *testing.T) {
	dir := t.TempDir()
	path := writeScript(t, dir, "local-tool", "echo hi\n")
	t.Setenv("PATH", "")

	if got, err := System().LookPath(path); err != nil || got != path {
		t.Errorf("LookPath(%q) = %q, %v; want the same path and no error", path, got, err)
	}

	notExecutable := filepath.Join(dir, "data.txt")
	if err := os.WriteFile(notExecutable, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := System().LookPath(notExecutable); !errors.Is(err, ErrNotFound) {
		t.Errorf("LookPath(non-executable) error = %v, want ErrNotFound", err)
	}
}

func TestDetectReportsVersionOfInstalledBinary(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "versioned-tool", "echo 'versioned-tool version 1.2.3'\n")
	t.Setenv("PATH", dir)

	got := Detect(context.Background(), System(), []string{"versioned-tool"}, []string{"--version"})

	if !got.Found || got.Err != nil {
		t.Fatalf("Detect() = %+v, want found with no error", got)
	}
	if got.Version != "versioned-tool version 1.2.3" {
		t.Errorf("Version = %q, want the full banner", got.Version)
	}
}

func TestDetectReportsMissingBinary(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	got := Detect(context.Background(), System(), []string{"definitely-not-installed"}, []string{"--version"})

	if got.Found {
		t.Errorf("Found = true, want false")
	}
	if !errors.Is(got.Err, ErrNotFound) {
		t.Errorf("Err = %v, want ErrNotFound", got.Err)
	}
	if got.Version != "" {
		t.Errorf("Version = %q, want empty", got.Version)
	}
}

// A tool that exists but cannot report a version must still count as installed.
func TestDetectKeepsBinaryFoundWhenVersionFails(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "silent-tool", "exit 3\n")
	t.Setenv("PATH", dir)

	got := Detect(context.Background(), System(), []string{"silent-tool"}, []string{"--version"})

	if !got.Found {
		t.Errorf("Found = false, want true for an installed but silent tool")
	}
	if got.Version != "" {
		t.Errorf("Version = %q, want empty", got.Version)
	}
	if got.Err != nil {
		t.Errorf("Err = %v, want nil: a failed version probe is not a failed check", got.Err)
	}
}

// Several tools print their banner and then exit non-zero. The banner wins.
func TestDetectKeepsOutputFromNonZeroExit(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "grumpy-tool", "echo 'grumpy 0.9.0'\nexit 1\n")
	t.Setenv("PATH", dir)

	got := Detect(context.Background(), System(), []string{"grumpy-tool"}, []string{"--version"})

	if !got.Found || got.Version != "grumpy 0.9.0" {
		t.Errorf("Detect() = %+v, want found with version %q", got, "grumpy 0.9.0")
	}
}

func TestDetectPrefersFirstAvailableCandidate(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "fallback-tool", "echo 'fallback 2.0.0'\n")
	t.Setenv("PATH", dir)

	got := Detect(context.Background(), System(),
		[]string{"", "definitely-not-installed", "fallback-tool"}, []string{"--version"})

	if !got.Found || !strings.Contains(got.Version, "fallback 2.0.0") {
		t.Errorf("Detect() = %+v, want the fallback candidate", got)
	}
}

func TestOutputHonoursContextCancellation(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "sleepy-tool", "sleep 30\n")
	t.Setenv("PATH", dir)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := System().Output(ctx, "sleepy-tool"); err == nil {
		t.Error("Output() error = nil, want a cancellation error")
	}
}
