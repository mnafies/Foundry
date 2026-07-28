package generator

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/module"
	"github.com/mnafies/foundry/internal/schema"
)

var specTime = time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)

func specOptions(t *testing.T) Options {
	t.Helper()
	return Options{
		Name:       "SecureLens",
		WorkingDir: t.TempDir(),
		Clock:      clock.Fixed(specTime),
	}
}

func TestBuildSpecificationAppliesDefaults(t *testing.T) {
	opts := specOptions(t)

	spec, err := BuildSpecification(opts)
	if err != nil {
		t.Fatalf("BuildSpecification() error = %v", err)
	}

	if spec.SchemaVersion != schema.Version {
		t.Errorf("SchemaVersion = %d, want %d", spec.SchemaVersion, schema.Version)
	}
	if spec.Stack.Type != DefaultStack {
		t.Errorf("Stack = %q, want %q", spec.Stack.Type, DefaultStack)
	}
	if spec.Deployment.Type != DefaultDeployment {
		t.Errorf("Deployment = %q, want %q", spec.Deployment.Type, DefaultDeployment)
	}
	if spec.Runtime.Provider != DefaultProvider || spec.Runtime.Orchestrator != DefaultOrchestrator {
		t.Errorf("runtime = %+v, want the defaults", spec.Runtime)
	}
	if spec.Git.DefaultBranch != DefaultBranch || !spec.Git.Enabled {
		t.Errorf("git = %+v, want an enabled repository on %q", spec.Git, DefaultBranch)
	}
	if spec.Project.Description != DefaultDescription {
		t.Errorf("Description = %q, want the generic default", spec.Project.Description)
	}
	if spec.Project.Module != "example.com/securelens" {
		t.Errorf("Module = %q, want the derived placeholder", spec.Project.Module)
	}
	if want := filepath.Join(opts.WorkingDir, "SecureLens"); spec.Project.Directory != want {
		t.Errorf("Directory = %q, want %q", spec.Project.Directory, want)
	}
	if !spec.Project.CreatedAt.Equal(specTime) {
		t.Errorf("CreatedAt = %v, want the injected clock value", spec.Project.CreatedAt)
	}
	if spec.Deployment.InternalPort != DefaultPort {
		t.Errorf("InternalPort = %d, want %d", spec.Deployment.InternalPort, DefaultPort)
	}
}

func TestBuildSpecificationPreservesExplicitOptions(t *testing.T) {
	opts := specOptions(t)
	opts.Module = "github.com/mnafies/securelens"
	opts.Description = "Unified security scanner aggregation platform"
	opts.Stack = string(StackGoAPI)
	opts.Deployment = string(DeploymentNone)
	opts.Provider = string(ProviderClaude)
	opts.Orchestrator = string(OrchestratorNone)

	spec, err := BuildSpecification(opts)
	if err != nil {
		t.Fatalf("BuildSpecification() error = %v", err)
	}

	if spec.Project.Module != opts.Module {
		t.Errorf("Module = %q, want %q", spec.Project.Module, opts.Module)
	}
	if spec.Project.Description != opts.Description {
		t.Errorf("Description = %q", spec.Project.Description)
	}
	if spec.Deployment.Type != DeploymentNone {
		t.Errorf("Deployment = %q, want none", spec.Deployment.Type)
	}
	if spec.Deployment.ServiceName != "" {
		t.Errorf("ServiceName = %q, want empty for deployment none", spec.Deployment.ServiceName)
	}
	if spec.Runtime.Provider != ProviderClaude || spec.Runtime.Orchestrator != OrchestratorNone {
		t.Errorf("runtime = %+v", spec.Runtime)
	}
}

func TestBuildSpecificationResolvesDirectories(t *testing.T) {
	base := t.TempDir()
	absolute := filepath.Join(base, "elsewhere", "Project")

	opts := specOptions(t)
	opts.WorkingDir = base
	opts.Directory = absolute
	spec, err := BuildSpecification(opts)
	if err != nil {
		t.Fatalf("BuildSpecification() error = %v", err)
	}
	if spec.Project.Directory != absolute {
		t.Errorf("Directory = %q, want the absolute path %q", spec.Project.Directory, absolute)
	}

	// A relative --directory may contain separators; it resolves against the
	// working directory, unlike the project name.
	opts.Directory = "nested/target"
	spec, err = BuildSpecification(opts)
	if err != nil {
		t.Fatalf("BuildSpecification() error = %v", err)
	}
	if want := filepath.Join(base, "nested", "target"); spec.Project.Directory != want {
		t.Errorf("Directory = %q, want %q", spec.Project.Directory, want)
	}
}

func TestBuildSpecificationRejectsUnsupportedValues(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Options)
		wantErr error
	}{
		{"stack", func(o *Options) { o.Stack = "rust-api" }, ErrUnsupportedStack},
		{"deployment", func(o *Options) { o.Deployment = "kubernetes" }, ErrUnsupportedDeployment},
		{"provider", func(o *Options) { o.Provider = "hal9000" }, ErrUnsupportedProvider},
		{"orchestrator", func(o *Options) { o.Orchestrator = "conductor" }, ErrUnsupportedOrchestrator},
		{"module", func(o *Options) { o.Module = "https://github.com/x/y" }, module.ErrInvalidModulePath},
		{"name", func(o *Options) { o.Name = "../escape" }, ErrInvalidProjectName},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			opts := specOptions(t)
			test.mutate(&opts)

			if _, err := BuildSpecification(opts); !errors.Is(err, test.wantErr) {
				t.Errorf("BuildSpecification() error = %v, want %v", err, test.wantErr)
			}
		})
	}
}

func TestBuildSpecificationRejectsBlankWithCompose(t *testing.T) {
	opts := specOptions(t)
	opts.Stack = string(StackBlank)
	opts.Deployment = string(DeploymentCompose)

	_, err := BuildSpecification(opts)

	if !errors.Is(err, ErrIncompatibleOptions) {
		t.Fatalf("error = %v, want ErrIncompatibleOptions", err)
	}
	if !strings.Contains(err.Error(), "--deployment none") {
		t.Errorf("error = %v, want it to suggest the fix", err)
	}
}

// The blank stack generates no Go code, so it carries no module at all.
func TestBlankStackHasNoModule(t *testing.T) {
	opts := specOptions(t)
	opts.Stack = string(StackBlank)
	opts.Deployment = string(DeploymentNone)

	spec, err := BuildSpecification(opts)
	if err != nil {
		t.Fatalf("BuildSpecification() error = %v", err)
	}
	if spec.Project.Module != "" {
		t.Errorf("Module = %q, want empty for the blank stack", spec.Project.Module)
	}
	if spec.Stack.LanguageVersion != "" {
		t.Errorf("LanguageVersion = %q, want empty for the blank stack", spec.Stack.LanguageVersion)
	}
}

// --no-git would produce a project whose own runtime cannot validate, so it is
// refused rather than silently generating something broken.
func TestNoGitIsRefusedWithAnExplanation(t *testing.T) {
	opts := specOptions(t)
	opts.NoGit = true

	_, err := BuildSpecification(opts)

	if !errors.Is(err, ErrUnsupportedOption) {
		t.Fatalf("error = %v, want ErrUnsupportedOption", err)
	}
	if !strings.Contains(err.Error(), "requires a Git repository") {
		t.Errorf("error = %v, want it to explain why", err)
	}
}

func TestGoVersionIsConservative(t *testing.T) {
	// The generated go.mod, CI workflow and container image all use this
	// version; it must be a real published Go release line, not the version
	// that happens to be installed here.
	if !strings.HasPrefix(GoVersion, "1.") {
		t.Errorf("GoVersion = %q, want a 1.x release line", GoVersion)
	}
	if strings.Count(GoVersion, ".") != 1 {
		t.Errorf("GoVersion = %q, want a major.minor line usable as a container tag", GoVersion)
	}
}
