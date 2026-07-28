package generator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/organization"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

// fakeHost stands in for the machine's toolchain.
//
// Git commands are executed for real — they are cheap and their behaviour is
// what the generator depends on — while the Go and Docker toolchains are
// simulated, so unit tests never compile a project or need Docker installed.
// The end-to-end test in integration_test.go uses the real executor.
// realExec runs the commands the fake host chooses not to simulate.
var realExec = exec.System()

type fakeHost struct {
	missing    map[string]bool
	failing    map[string]bool
	noIdentity bool
	calls      []string
}

func newFakeHost() *fakeHost {
	return &fakeHost{missing: map[string]bool{}, failing: map[string]bool{}}
}

func (f *fakeHost) LookPath(name string) (string, error) {
	if f.missing[name] {
		return "", errors.New("not found")
	}
	return "/fake/bin/" + name, nil
}

func (f *fakeHost) Output(ctx context.Context, name string, args ...string) (string, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))

	if f.missing[name] {
		return "", errors.New("not found")
	}
	if f.failing[name] {
		return name + " failed", errors.New("exit status 1")
	}

	switch name {
	case "git":
		return f.git(ctx, args)
	case "go", "gofmt":
		// A simulated toolchain: formatting is a no-op and the gates pass.
		return "", nil
	case "docker":
		return "", nil
	default:
		return "", nil
	}
}

// git runs real Git, with an identity supplied per-command so the test never
// reads or writes the developer's global configuration.
func (f *fakeHost) git(ctx context.Context, args []string) (string, error) {
	if f.noIdentity && len(args) > 0 {
		// Simulate a machine with no configured identity.
		if args[len(args)-1] == "GIT_AUTHOR_IDENT" {
			return "", errors.New("no identity")
		}
	}

	full := append([]string{
		"-c", "user.name=Foundry Test",
		"-c", "user.email=foundry@example.invalid",
		"-c", "commit.gpgsign=false",
		"-c", "init.defaultBranch=trunk", // proves the generator sets its own
	}, args...)

	// The real system executor runs Git; only Go and Docker are simulated.
	return realExec.Output(ctx, "git", full...)
}

func testOptions(t *testing.T, host *fakeHost) Options {
	t.Helper()
	return Options{
		Name:       "SecureLens",
		Module:     "github.com/mnafies/securelens",
		WorkingDir: tempRoot(t),
		Clock:      clock.Fixed(specTime),
		IDs:        id.Sequence(),
		Exec:       host,
	}
}

// tempRoot returns a symlink-resolved temporary directory, so path comparisons
// hold on macOS where /var is a symlink to /private/var.
func tempRoot(t *testing.T) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func generateProject(t *testing.T, opts Options) Result {
	t.Helper()
	result, err := Generate(context.Background(), opts)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	return result
}

func TestGenerateCreatesACompleteGoAPIProject(t *testing.T) {
	opts := testOptions(t, newFakeHost())

	result := generateProject(t, opts)

	root := result.Project.Directory
	for _, rel := range []string{
		"go.mod", "cmd/api/main.go", "internal/app/app.go", "internal/config/config.go",
		"internal/health/handler.go", "internal/health/handler_test.go", "internal/server/server.go",
		"Makefile", "Dockerfile", "docker-compose.yml", ".dockerignore", ".env.example",
		".github/workflows/ci.yml", ".vscode/settings.json", "scripts/dev.sh", "scripts/test.sh",
		"README.md", "PRODUCT.md", "ROADMAP.md", "SECURITY.md", "CLAUDE.md", "AGENTS.md",
		".gitignore", ".editorconfig", "docs/architecture.md", "docs/adr/0001-initial-architecture.md",
		".foundry/config.yaml", ".foundry/project.yaml", ".foundry/state.yaml", ".foundry/constitution.md",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("missing generated file %s", rel)
		}
	}

	if !result.RuntimeInitialized || !result.GitInitialized || !result.InitialCommitCreated {
		t.Errorf("result flags = %+v, want everything initialized", result)
	}
	if result.Status != StatusSuccess || result.DryRun {
		t.Errorf("status = %q, dryRun = %v", result.Status, result.DryRun)
	}
	if result.FilesCreated < 30 {
		t.Errorf("FilesCreated = %d, want the full project", result.FilesCreated)
	}

	// Generated content carries the project's identity, not the template's.
	readme, err := storage.ReadText(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readme, "SecureLens") {
		t.Error("README does not name the project")
	}

	goMod, err := storage.ReadText(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(goMod, "module github.com/mnafies/securelens") {
		t.Errorf("go.mod = %q", goMod)
	}
	if !strings.Contains(goMod, "go "+GoVersion) {
		t.Errorf("go.mod does not pin the conservative Go version: %q", goMod)
	}
}

func TestGenerateMarksScriptsExecutable(t *testing.T) {
	result := generateProject(t, testOptions(t, newFakeHost()))

	for _, script := range []string{"scripts/dev.sh", "scripts/test.sh"} {
		info, err := os.Stat(filepath.Join(result.Project.Directory, script))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode()&0o100 == 0 {
			t.Errorf("%s is not executable (mode %v)", script, info.Mode())
		}
		if info.Mode()&0o002 != 0 {
			t.Errorf("%s is world-writable (mode %v)", script, info.Mode())
		}
	}
}

func TestGenerateBlankProject(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	opts.Name = "Notebook"
	opts.Module = ""
	opts.Stack = string(StackBlank)
	opts.Deployment = string(DeploymentNone)

	result := generateProject(t, opts)

	root := result.Project.Directory
	for _, rel := range []string{"README.md", "PRODUCT.md", "AGENTS.md", ".gitignore", "docs/architecture.md", ".foundry/state.yaml"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("blank project is missing %s", rel)
		}
	}
	for _, rel := range []string{"go.mod", "cmd", "internal", "Dockerfile", "docker-compose.yml", "Makefile", ".github"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			t.Errorf("blank project generated %s, which belongs to the go-api stack", rel)
		}
	}
}

func TestDeploymentNoneOmitsContainerFiles(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	opts.Deployment = string(DeploymentNone)

	result := generateProject(t, opts)

	root := result.Project.Directory
	for _, rel := range []string{"Dockerfile", "docker-compose.yml", ".dockerignore"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			t.Errorf("%s was generated for --deployment none", rel)
		}
	}
	// The application itself is untouched by the deployment choice.
	if _, err := os.Stat(filepath.Join(root, "cmd/api/main.go")); err != nil {
		t.Error("the application was not generated")
	}
}

func TestGenerateInitializesAndCustomizesTheRuntime(t *testing.T) {
	result := generateProject(t, testOptions(t, newFakeHost()))

	rt, err := runtime.Open(result.Project.Directory, runtime.LoadOptions{})
	if err != nil {
		t.Fatalf("runtime.Open() error = %v", err)
	}

	if rt.Project.Name != "SecureLens" {
		t.Errorf("project name = %q, want SecureLens (not the staging directory)", rt.Project.Name)
	}
	if rt.Project.Repository.DefaultBranch != DefaultBranch {
		t.Errorf("default branch = %q, want %q", rt.Project.Repository.DefaultBranch, DefaultBranch)
	}
	if got, want := string(rt.State.Phase), "inception"; got != want {
		t.Errorf("phase = %q, want %q", got, want)
	}
	if !strings.Contains(rt.State.CurrentGoal, "SecureLens") {
		t.Errorf("goal = %q, want it to name the project", rt.State.CurrentGoal)
	}
	if rt.State.CurrentMilestone != "v0.1" || rt.State.CurrentSprint != 1 {
		t.Errorf("milestone/sprint = %q/%d", rt.State.CurrentMilestone, rt.State.CurrentSprint)
	}

	// "auto" must survive generation: pinning the provider to whatever this
	// machine has installed would make the project non-portable.
	if rt.Config.Runtime.Provider != string(ProviderAuto) {
		t.Errorf("provider = %q, want it kept as auto", rt.Config.Runtime.Provider)
	}
	if !strings.Contains(rt.Constitution, "Generated Stack Rules") {
		t.Error("constitution does not carry the stack rules")
	}
	if !strings.Contains(rt.Context, "Current Objective") {
		t.Error("context document is missing its sections")
	}
}

func TestGenerateSeedsMemoryFromRealSelections(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	opts.Deployment = string(DeploymentNone)

	result := generateProject(t, opts)

	rt, err := runtime.Open(result.Project.Directory, runtime.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := rt.Memory.LoadAll()
	if err != nil {
		t.Fatal(err)
	}

	titles := map[string]bool{}
	for _, category := range entries {
		for _, entry := range category {
			titles[entry.Title] = true
		}
	}

	for _, want := range []string{
		"Use Go for the initial API stack",
		"Use project-local Foundry runtime",
		"Default API port is 8080",
		"Health endpoint is GET /health",
		"Project module is github.com/mnafies/securelens",
	} {
		if !titles[want] {
			t.Errorf("memory is missing %q", want)
		}
	}
	// Compose was not selected, so its decision must not be claimed.
	if titles["Use Docker Compose for standalone deployment"] {
		t.Error("memory claims a Docker Compose decision that was never made")
	}
	// A fresh project has learned nothing yet.
	if len(entries["lesson"]) != 0 {
		t.Errorf("lessons = %+v, want none for a new project", entries["lesson"])
	}
}

func TestGenerateProducesAStructuredResult(t *testing.T) {
	result := generateProject(t, testOptions(t, newFakeHost()))

	if result.Version != ResultVersion {
		t.Errorf("Version = %d, want %d", result.Version, ResultVersion)
	}
	if result.Project.Branch != DefaultBranch {
		t.Errorf("Branch = %q, want %q", result.Project.Branch, DefaultBranch)
	}
	if result.Stack != string(StackGoAPI) || result.Deployment != string(DeploymentCompose) {
		t.Errorf("stack/deployment = %q/%q", result.Stack, result.Deployment)
	}
	if result.Failed() {
		t.Errorf("checks failed: %+v", result.Checks)
	}
	if len(result.Checks) == 0 {
		t.Error("result carries no validation checks")
	}
}

func TestGenerateCleansStagingOnSuccess(t *testing.T) {
	opts := testOptions(t, newFakeHost())

	result := generateProject(t, opts)

	assertNoStagingLeftovers(t, filepath.Dir(result.Project.Directory))
}

func TestGenerateCleansStagingAndLeavesNothingOnFailure(t *testing.T) {
	host := newFakeHost()
	host.failing["go"] = true // the generated project fails its own gates
	opts := testOptions(t, host)

	_, err := Generate(context.Background(), opts)

	if !errors.Is(err, ErrValidationFailed) {
		t.Fatalf("Generate() error = %v, want ErrValidationFailed", err)
	}

	destination := filepath.Join(opts.WorkingDir, "SecureLens")
	if _, statErr := os.Stat(destination); !os.IsNotExist(statErr) {
		t.Error("a failed generation left a half-written destination behind")
	}
	assertNoStagingLeftovers(t, opts.WorkingDir)
}

func TestGenerateFailsWhenARequiredToolIsMissing(t *testing.T) {
	host := newFakeHost()
	host.missing["go"] = true
	opts := testOptions(t, host)

	_, err := Generate(context.Background(), opts)

	if !errors.Is(err, ErrToolMissing) {
		t.Fatalf("Generate() error = %v, want ErrToolMissing", err)
	}
	if _, statErr := os.Stat(filepath.Join(opts.WorkingDir, "SecureLens")); !os.IsNotExist(statErr) {
		t.Error("the destination was created despite a missing toolchain")
	}
}

// A machine with no Git identity still gets a repository; only the commit is
// skipped, and the operator is told exactly how to finish the job.
func TestGenerateSkipsCommitWithoutGitIdentity(t *testing.T) {
	host := newFakeHost()
	host.noIdentity = true

	result := generateProject(t, testOptions(t, host))

	if !result.GitInitialized {
		t.Error("the repository was not initialized")
	}
	if result.InitialCommitCreated {
		t.Error("a commit was reported despite there being no identity")
	}

	var explained bool
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "initial commit skipped") && strings.Contains(warning, "git commit") {
			explained = true
		}
	}
	if !explained {
		t.Errorf("warnings = %v, want an explanation of the skipped commit", result.Warnings)
	}
}

// The generated repository must start on main regardless of the developer's
// init.defaultBranch, which the fake host deliberately sets to "trunk".
func TestGeneratedRepositoryIsOnMain(t *testing.T) {
	host := newFakeHost()

	result := generateProject(t, testOptions(t, host))

	head, err := storage.ReadText(filepath.Join(result.Project.Directory, ".git", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(head, "refs/heads/main") {
		t.Errorf("HEAD = %q, want refs/heads/main", strings.TrimSpace(head))
	}
}

// Foundry must never write to the developer's global Git configuration.
func TestGenerateNeverTouchesGlobalGitConfig(t *testing.T) {
	host := newFakeHost()

	generateProject(t, testOptions(t, host))

	for _, call := range host.calls {
		if strings.Contains(call, "config --global") || strings.Contains(call, "config --system") {
			t.Errorf("generation touched shared Git configuration: %q", call)
		}
	}
}

func assertNoStagingLeftovers(t *testing.T, parent string) {
	t.Helper()

	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), stagingPrefix) || strings.HasPrefix(entry.Name(), backupPrefix) {
			t.Errorf("temporary directory %q was left behind in %s", entry.Name(), parent)
		}
	}
}

func TestGeneratedProjectHasAnOrganization(t *testing.T) {
	result := generateProject(t, testOptions(t, newFakeHost()))
	root := result.Project.Directory

	for _, rel := range []string{
		".foundry/organization/organization.yaml",
		".foundry/organization/roles.yaml",
		".foundry/organization/departments.yaml",
		".foundry/organization/agents/.gitkeep",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("generated project is missing %s", rel)
		}
	}

	service := organization.NewService(root, organization.Options{Availability: organization.Availability{}})
	snapshot, err := service.Load()
	if err != nil {
		t.Fatalf("organization does not load: %v", err)
	}

	if snapshot.Organization.Organization.Name != "SecureLens AI Engineering" {
		t.Errorf("organization name = %q", snapshot.Organization.Organization.Name)
	}
	// The organization belongs to the generated project.
	rt, err := runtime.Open(root, runtime.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Organization.Organization.ProjectID != rt.Project.ID {
		t.Error("the organization is not linked to the project")
	}
	// A generated project starts unstaffed: hiring is the owner's decision.
	if len(snapshot.Agents) != 0 {
		t.Errorf("generation hired %d agents, want none", len(snapshot.Agents))
	}
	if report := service.Validate(context.Background()); !report.Valid() {
		t.Errorf("generated organization is invalid: %s", report.FirstFailure())
	}
}

func TestNoOrganizationSkipsIt(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	opts.NoOrganization = true

	result := generateProject(t, opts)
	root := result.Project.Directory

	if _, err := os.Stat(filepath.Join(root, ".foundry", "organization")); err == nil {
		t.Error("an organization was created despite --no-organization")
	}
	// The runtime is still valid: the organization is an optional extension.
	if report := runtime.ValidateRuntime(root); !report.Valid() {
		t.Errorf("runtime invalid without an organization: %+v", report.Failures())
	}
}
