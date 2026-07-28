package generator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanWritesNothing(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	opts.DryRun = true

	result, err := Plan(context.Background(), opts)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}

	if _, statErr := os.Stat(result.Project.Directory); !os.IsNotExist(statErr) {
		t.Error("the dry run created the destination")
	}
	entries, err := os.ReadDir(opts.WorkingDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("the dry run left %d entries in the working directory", len(entries))
	}
}

func TestPlanDescribesTheGeneration(t *testing.T) {
	opts := testOptions(t, newFakeHost())

	result, err := Plan(context.Background(), opts)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}

	if result.Status != StatusPlanned || !result.DryRun {
		t.Errorf("status = %q, dryRun = %v", result.Status, result.DryRun)
	}
	if result.FilesCreated != len(result.Files) || result.FilesCreated == 0 {
		t.Errorf("FilesCreated = %d, files = %d", result.FilesCreated, len(result.Files))
	}
	if result.RuntimeInitialized || result.GitInitialized || result.InitialCommitCreated {
		t.Error("a plan reported work it did not do")
	}

	names := strings.Join(result.Files, " ")
	for _, want := range []string{"go.mod", "cmd/api/main.go", "docker-compose.yml", "README.md"} {
		if !strings.Contains(names, want) {
			t.Errorf("plan does not list %q", want)
		}
	}
	for _, check := range []string{"Project name", "Module path", "Destination", "Templates", "Runtime specification"} {
		if !hasCheck(result, check) {
			t.Errorf("plan is missing the %q check", check)
		}
	}
}

func TestPlanIsDeterministic(t *testing.T) {
	opts := testOptions(t, newFakeHost())

	first, err := Plan(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Plan(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Join(first.Files, "\n") != strings.Join(second.Files, "\n") {
		t.Error("two plans for the same options listed different files")
	}
}

func TestPlanDetectsAnExistingDestination(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	destination := filepath.Join(opts.WorkingDir, "SecureLens")
	mustWrite(t, filepath.Join(destination, "existing.txt"), "mine")

	_, err := Plan(context.Background(), opts)

	if !errors.Is(err, ErrDestinationNotEmpty) {
		t.Errorf("Plan() error = %v, want ErrDestinationNotEmpty", err)
	}
}

func TestGenerateRefusesANonEmptyDestination(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	destination := filepath.Join(opts.WorkingDir, "SecureLens")
	mustWrite(t, filepath.Join(destination, "notes.md"), "important\n")

	_, err := Generate(context.Background(), opts)

	if !errors.Is(err, ErrDestinationNotEmpty) {
		t.Fatalf("Generate() error = %v, want ErrDestinationNotEmpty", err)
	}
	if !strings.Contains(err.Error(), "--force") {
		t.Errorf("error = %v, want it to mention --force", err)
	}

	// The operator's file is untouched.
	content, readErr := os.ReadFile(filepath.Join(destination, "notes.md"))
	if readErr != nil || string(content) != "important\n" {
		t.Errorf("existing file was disturbed: %q, %v", content, readErr)
	}
}

func TestGenerateUsesAnEmptyExistingDestination(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	destination := filepath.Join(opts.WorkingDir, "SecureLens")
	if err := os.MkdirAll(destination, 0o755); err != nil {
		t.Fatal(err)
	}

	result := generateProject(t, opts)

	if result.Project.Directory != destination {
		t.Errorf("directory = %q, want %q", result.Project.Directory, destination)
	}
	if _, err := os.Stat(filepath.Join(destination, "go.mod")); err != nil {
		t.Error("nothing was generated into the empty directory")
	}
}

// --force may replace files Foundry generates, but it must never touch a file
// the operator wrote, and it must back up everything it replaces.
func TestForcePreservesUnknownFilesAndBacksUpReplacements(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	opts.Force = true

	destination := filepath.Join(opts.WorkingDir, "SecureLens")
	mustWrite(t, filepath.Join(destination, "README.md"), "# My own readme\n")
	mustWrite(t, filepath.Join(destination, "notes/private.md"), "do not touch\n")

	result := generateProject(t, opts)

	// The unknown file survives, byte for byte.
	private, err := os.ReadFile(filepath.Join(destination, "notes/private.md"))
	if err != nil || string(private) != "do not touch\n" {
		t.Errorf("unknown file was disturbed: %q, %v", private, err)
	}

	// The generated file replaced the old one.
	readme, err := os.ReadFile(filepath.Join(destination, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "SecureLens") {
		t.Error("README was not regenerated under --force")
	}

	// The replaced content is recoverable.
	backups := findBackup(t, destination)
	backedUp, err := os.ReadFile(filepath.Join(backups, "README.md"))
	if err != nil {
		t.Fatalf("no backup of the replaced README: %v", err)
	}
	if string(backedUp) != "# My own readme\n" {
		t.Errorf("backup = %q, want the replaced content", backedUp)
	}

	var reported bool
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "replaced") {
			reported = true
		}
	}
	if !reported {
		t.Errorf("warnings = %v, want the replacements reported", result.Warnings)
	}
}

func TestCheckDestinationRefusesDangerousPaths(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory on this machine")
	}
	working := tempRoot(t)

	// An empty working directory is a legitimate destination; an ancestor of
	// it is not, because generating there would scatter a project on top of
	// whatever else lives in the tree.
	tests := map[string]string{
		"filesystem root": string(filepath.Separator),
		"home directory":  home,
		"ancestor":        filepath.Dir(working),
	}

	for name, destination := range tests {
		t.Run(name, func(t *testing.T) {
			err := CheckDestination(destination, working, false)
			if !errors.Is(err, ErrUnsafeDestination) && !errors.Is(err, ErrDestinationNotEmpty) {
				t.Errorf("CheckDestination(%q) error = %v, want a refusal", destination, err)
			}
		})
	}
}

func TestCheckDestinationRejectsRelativePaths(t *testing.T) {
	if err := CheckDestination("relative/path", tempRoot(t), false); !errors.Is(err, ErrUnsafeDestination) {
		t.Errorf("error = %v, want ErrUnsafeDestination", err)
	}
}

// A destination reached through a symlink that leaves the tree is refused: a
// generated project must land where the operator said, not where a link points.
func TestCheckDestinationRejectsSymlinkEscape(t *testing.T) {
	working := tempRoot(t)
	outside := tempRoot(t)

	link := filepath.Join(working, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks are unavailable here: %v", err)
	}

	err := CheckDestination(link, working, false)

	if err == nil {
		t.Fatal("CheckDestination() accepted a symlinked destination")
	}
	if !errors.Is(err, ErrUnsafeDestination) {
		t.Errorf("error = %v, want ErrUnsafeDestination", err)
	}
}

func TestGenerateWritesNothingOutsideTheDestination(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	sibling := filepath.Join(opts.WorkingDir, "sibling")
	mustWrite(t, filepath.Join(sibling, "keep.txt"), "keep\n")

	result := generateProject(t, opts)

	entries, err := os.ReadDir(opts.WorkingDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "SecureLens", "sibling":
		default:
			t.Errorf("generation created %q outside the destination", entry.Name())
		}
	}

	content, err := os.ReadFile(filepath.Join(sibling, "keep.txt"))
	if err != nil || string(content) != "keep\n" {
		t.Errorf("a neighbouring file was disturbed: %q, %v", content, err)
	}
	if !strings.HasPrefix(result.Project.Directory, opts.WorkingDir) {
		t.Errorf("destination %q escaped the working directory", result.Project.Directory)
	}
}

func hasCheck(result Result, name string) bool {
	for _, check := range result.Checks {
		if check.Name == name {
			return true
		}
	}
	return false
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// findBackup returns the single generator backup directory in a project.
func findBackup(t *testing.T, destination string) string {
	t.Helper()

	base := filepath.Join(destination, ".foundry", "backups", "generator")
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatalf("no backup directory at %s: %v", base, err)
	}
	if len(entries) != 1 {
		t.Fatalf("found %d backup directories, want 1", len(entries))
	}
	return filepath.Join(base, entries[0].Name())
}
