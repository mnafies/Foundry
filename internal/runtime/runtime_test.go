package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/storage"
)

var testTime = time.Date(2026, 7, 1, 10, 30, 0, 0, time.UTC)

// fakeExec is a host with no Git binary: initialization must work anyway, and
// tests must never depend on the developer's Git or its configuration.
type fakeExec struct {
	outputs map[string]string
	hasGit  bool
}

func (f fakeExec) LookPath(name string) (string, error) {
	if name == "git" && f.hasGit {
		return "/fake/bin/git", nil
	}
	return "", errors.New("not found")
}

func (f fakeExec) Output(_ context.Context, _ string, args ...string) (string, error) {
	if out, ok := f.outputs[strings.Join(args, " ")]; ok {
		return out, nil
	}
	return "", errors.New("command failed")
}

// testRepo creates a bare directory that looks like a Git repository.
func testRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Resolve symlinks (macOS /var -> /private/var) so path comparisons hold.
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func testOptions() Options {
	return Options{
		Clock: clock.Fixed(testTime),
		IDs:   id.Sequence(),
		Exec:  fakeExec{},
	}
}

func initRepo(t *testing.T, root string, opts Options) InitResult {
	t.Helper()
	result, err := Init(context.Background(), root, opts)
	if err != nil {
		t.Fatalf("Init() error = %v", err)
	}
	return result
}

func TestInitCreatesTheCompleteRuntimeTree(t *testing.T) {
	root := testRepo(t)

	result := initRepo(t, root, testOptions())

	want := []string{
		"config.yaml",
		"project.yaml",
		"state.yaml",
		"constitution.md",
		"context/current.md",
		"memory/decisions.yaml",
		"memory/facts.yaml",
		"memory/lessons.yaml",
		".gitignore",
		"runs/.gitkeep",
		"locks/.gitkeep",
	}
	for _, rel := range want {
		path := filepath.Join(root, DirName, rel)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("missing runtime file %s: %v", rel, err)
		}
	}
	if got := result.Count(ActionCreated); got != len(want) {
		t.Errorf("created %d resources, want %d", got, len(want))
	}
	if !strings.HasPrefix(result.ProjectID, "prj_") {
		t.Errorf("ProjectID = %q, want a prj_ prefix", result.ProjectID)
	}

	// Paths reported to the operator stay repository-relative.
	for _, resource := range result.Resources {
		if filepath.IsAbs(resource.Path) {
			t.Errorf("resource path %q is absolute", resource.Path)
		}
	}
}

func TestInitGeneratesValidDefaults(t *testing.T) {
	root := testRepo(t)
	initRepo(t, root, testOptions())

	report := ValidateRuntime(root)
	if !report.Valid() {
		t.Fatalf("fresh runtime is invalid: %+v", report.Failures())
	}

	rt, err := Open(root, LoadOptions{Clock: clock.Fixed(testTime), IDs: id.Sequence()})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if rt.Config.Version != 1 || rt.State.Version != 1 || rt.Project.Version != 1 {
		t.Errorf("schema versions = %d/%d/%d, want 1", rt.Config.Version, rt.State.Version, rt.Project.Version)
	}
	if !rt.Project.CreatedAt.Equal(testTime) {
		t.Errorf("CreatedAt = %v, want the injected clock value %v", rt.Project.CreatedAt, testTime)
	}
	if rt.Constitution == "" || !strings.Contains(rt.Constitution, "# Project Constitution") {
		t.Error("constitution default is missing or malformed")
	}
	if !strings.Contains(rt.Context, "# Current Context") {
		t.Error("context default is missing")
	}
}

func TestInitIsIdempotent(t *testing.T) {
	root := testRepo(t)
	first := initRepo(t, root, testOptions())

	second := initRepo(t, root, testOptions())

	if got := second.Count(ActionPreserved); got != len(second.Resources) {
		t.Errorf("preserved %d of %d resources, want all of them", got, len(second.Resources))
	}
	if second.Count(ActionCreated) != 0 {
		t.Errorf("created %d resources on a second run, want 0", second.Count(ActionCreated))
	}
	if second.ProjectID != first.ProjectID {
		t.Errorf("project id changed from %q to %q", first.ProjectID, second.ProjectID)
	}
}

func TestInitPreservesUserEditsWithoutForce(t *testing.T) {
	root := testRepo(t)
	initRepo(t, root, testOptions())

	edited := filepath.Join(root, DirName, "constitution.md")
	if err := storage.WriteText(edited, "# My Rules\n\n- Ship on Fridays.\n"); err != nil {
		t.Fatal(err)
	}

	initRepo(t, root, testOptions())

	got, err := storage.ReadText(edited)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Ship on Fridays") {
		t.Errorf("constitution was overwritten: %q", got)
	}
}

func TestForceBacksUpBeforeReplacing(t *testing.T) {
	root := testRepo(t)
	initRepo(t, root, testOptions())

	edited := filepath.Join(root, DirName, "constitution.md")
	if err := storage.WriteText(edited, "# My Rules\n"); err != nil {
		t.Fatal(err)
	}

	opts := testOptions()
	opts.Force = true
	result := initRepo(t, root, opts)

	if result.Count(ActionReplaced) == 0 {
		t.Fatal("nothing was replaced under --force")
	}
	if result.BackupDir == "" {
		t.Fatal("no backup directory was reported")
	}

	backup := filepath.Join(root, result.BackupDir, "constitution.md")
	content, err := storage.ReadText(backup)
	if err != nil {
		t.Fatalf("reading backup: %v", err)
	}
	if content != "# My Rules\n" {
		t.Errorf("backup content = %q, want the replaced file", content)
	}

	regenerated, err := storage.ReadText(edited)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(regenerated, "# Project Constitution") {
		t.Error("constitution was not regenerated under --force")
	}
}

// The project identity is not a regenerable default: --force must not mint a
// new ID or forget when the project was created.
func TestForcePreservesProjectIdentity(t *testing.T) {
	root := testRepo(t)
	first := initRepo(t, root, testOptions())

	opts := testOptions()
	opts.Force = true
	forced := initRepo(t, root, opts)

	if forced.ProjectID != first.ProjectID {
		t.Errorf("project id changed under --force: %q → %q", first.ProjectID, forced.ProjectID)
	}

	rt, err := Open(root, LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !rt.Project.CreatedAt.Equal(testTime) {
		t.Errorf("CreatedAt = %v, want it preserved as %v", rt.Project.CreatedAt, testTime)
	}
}

func TestInitRefusesOutsideARepository(t *testing.T) {
	_, err := Init(context.Background(), t.TempDir(), testOptions())

	if !errors.Is(err, project.ErrNotARepository) {
		t.Errorf("Init() error = %v, want ErrNotARepository", err)
	}
}

func TestInitRecordsGitDetailsWhenAvailable(t *testing.T) {
	root := testRepo(t)
	opts := testOptions()
	opts.Exec = fakeExec{
		hasGit: true,
		outputs: map[string]string{
			"-C " + root + " config --get remote.origin.url": "git@example.invalid:acme/demo.git",
			"-C " + root + " rev-parse --abbrev-ref HEAD":    "trunk",
		},
	}

	initRepo(t, root, opts)

	rt, err := Open(root, LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rt.Project.Repository.Remote != "git@example.invalid:acme/demo.git" {
		t.Errorf("remote = %q", rt.Project.Repository.Remote)
	}
	if rt.Project.Repository.DefaultBranch != "trunk" {
		t.Errorf("default branch = %q, want trunk", rt.Project.Repository.DefaultBranch)
	}
	if rt.Project.Repository.Root != "." {
		t.Errorf("repository root = %q, want a relative \".\"", rt.Project.Repository.Root)
	}
}

func TestOpenReportsUninitializedRuntime(t *testing.T) {
	_, err := Open(testRepo(t), LoadOptions{})

	if !errors.Is(err, ErrNotInitialized) {
		t.Errorf("Open() error = %v, want ErrNotInitialized", err)
	}
}
