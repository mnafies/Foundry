package generator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/template"
)

// Plan validates the request and describes exactly what would be generated,
// without touching the filesystem.
//
// Everything a real run would decide is decided here: the specification, the
// destination, the manifest and the rendered files. Only the writing is
// skipped, so a plan that succeeds is a genuine rehearsal.
func Plan(ctx context.Context, opts Options) (Result, error) {
	opts.DryRun = true

	spec, manifest, rendered, err := prepare(ctx, opts)
	if err != nil {
		return Result{}, err
	}

	result := newResult(spec, true)
	result.Project.Branch = spec.Git.DefaultBranch
	result.FilesCreated = len(rendered)
	for _, file := range rendered {
		result.Files = append(result.Files, file.Path)
	}

	result.pass("Project name", spec.Project.Slug)
	if spec.Project.Module != "" {
		result.pass("Module path", spec.Project.Module)
	}
	result.pass("Destination", spec.Project.Directory)
	result.pass("Templates", fmt.Sprintf("%s manifest, %d files", manifest.Name, len(rendered)))
	result.pass("Runtime specification", fmt.Sprintf("provider %s, orchestrator %s",
		spec.Runtime.Provider, spec.Runtime.Orchestrator))

	// The runtime directory is created by the runtime engine during a real
	// run; a plan reports it rather than pretending to render it.
	result.warn(".foundry runtime files are created during generation and are not listed here")
	return result, nil
}

// Generate creates the project.
//
// The whole project is assembled and validated in a staging directory. Only a
// project that passes every gate is moved to the destination; a failure leaves
// the destination untouched and removes the staging area.
func Generate(ctx context.Context, opts Options) (Result, error) {
	opts.DryRun = false

	spec, _, rendered, err := prepare(ctx, opts)
	if err != nil {
		return Result{}, err
	}

	if err := requiredTools(ctx, opts.executor(), spec); err != nil {
		return Result{}, err
	}

	workspace, err := newWorkspace(spec.Project.Directory)
	if err != nil {
		return Result{}, err
	}
	// Cleanup runs on every path. After a successful move the workspace has
	// already been consumed, and this is a no-op.
	defer workspace.cleanup()

	result := newResult(spec, false)
	result.Project.Branch = spec.Git.DefaultBranch

	if err := workspace.writeRendered(rendered); err != nil {
		return Result{}, err
	}

	initializer := git.NewInitializer(git.NewInspector(opts.executor(), workspace.dir))
	if err := initializer.Init(ctx, spec.Git.DefaultBranch); err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrGitFailed, err)
	}
	result.GitInitialized = true

	// The runtime engine anchors a project to its repository, which is why the
	// repository is created first.
	if err := initializeRuntime(ctx, workspace.dir, spec, opts); err != nil {
		return Result{}, err
	}
	result.RuntimeInitialized = true

	if err := formatGenerated(ctx, workspace.dir, spec, opts); err != nil {
		return Result{}, err
	}

	if err := validateGenerated(ctx, workspace.dir, spec, opts, &result); err != nil {
		return Result{}, err
	}
	if result.Failed() {
		return result, fmt.Errorf("%w: %s", ErrValidationFailed, firstFailure(result))
	}

	commitCreated, err := commitGenerated(ctx, initializer, spec, &result)
	if err != nil {
		return Result{}, err
	}
	result.InitialCommitCreated = commitCreated

	files, err := workspace.files()
	if err != nil {
		return Result{}, err
	}
	result.FilesCreated = len(files)
	result.Files = files

	backupDir, replaced, err := workspace.move(spec.Project.Directory, opts.clock().Now())
	if err != nil {
		return Result{}, err
	}
	if backupDir != "" {
		result.warn(fmt.Sprintf("replaced %d existing file(s); backups are in %s", len(replaced), backupDir))
		for _, file := range replaced {
			result.warn("replaced " + file)
		}
	}
	return result, nil
}

// prepare performs the phases shared by planning and generation: validate
// input, resolve the destination, build the specification, check for conflicts
// and render every template in memory.
func prepare(ctx context.Context, opts Options) (Specification, template.Manifest, []template.Rendered, error) {
	_ = ctx

	if opts.WorkingDir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return Specification{}, template.Manifest{}, nil, fmt.Errorf("%w: %w", ErrGenerationFailed, err)
		}
		opts.WorkingDir = wd
	}

	spec, err := BuildSpecification(opts)
	if err != nil {
		return Specification{}, template.Manifest{}, nil, err
	}

	if err := CheckDestination(spec.Project.Directory, opts.WorkingDir, opts.Force); err != nil {
		return Specification{}, template.Manifest{}, nil, err
	}

	engine := opts.templates()
	manifest, err := engine.Manifest(string(spec.Stack.Type))
	if err != nil {
		return Specification{}, template.Manifest{}, nil, err
	}

	rendered, err := engine.Render(manifest, string(spec.Deployment.Type), spec)
	if err != nil {
		return Specification{}, template.Manifest{}, nil, err
	}
	return spec, manifest, rendered, nil
}

// commitGenerated stages the project and commits it when Git can attribute the
// commit. Without an identity the files stay staged and the caller is told: a
// generated project must not depend on the developer's global Git setup, and
// Foundry must never write one.
func commitGenerated(ctx context.Context, initializer *git.Initializer, spec Specification, result *Result) (bool, error) {
	if err := initializer.AddAll(ctx); err != nil {
		return false, fmt.Errorf("%w: %w", ErrGitFailed, err)
	}

	if !initializer.HasIdentity(ctx) {
		result.warn("initial commit skipped: no Git identity is configured on this machine. " +
			"The generated files are staged; set user.name and user.email, then run: git commit -m \"" +
			commitMessage(spec) + "\"")
		return false, nil
	}

	if err := initializer.Commit(ctx, commitMessage(spec)); err != nil {
		return false, fmt.Errorf("%w: %w", ErrGitFailed, err)
	}
	return true, nil
}

func commitMessage(spec Specification) string {
	return "chore: initialize " + spec.Project.Name + " with Foundry"
}

func firstFailure(result Result) string {
	for _, check := range result.Checks {
		if !check.OK && !check.Skipped {
			return check.Name + ": " + check.Detail
		}
	}
	return "unknown failure"
}

// projectPath joins a project-relative path onto a root.
func projectPath(root, rel string) string {
	return filepath.Join(root, filepath.FromSlash(rel))
}
