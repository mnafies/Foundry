package generator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/git"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/template"
)

// checkComposeConfig names the Compose syntax gate. It is deliberately not
// called "Docker" or "Docker runtime": nothing here proves a container runs.
const checkComposeConfig = "Docker Compose config"

// formatGenerated runs the real Go formatter over the staged project.
//
// Foundry does not implement its own formatter: generated code is formatted by
// the same gofmt the project's own quality gate will use, so a generated
// project is never born failing its own check.
func formatGenerated(ctx context.Context, root string, spec Specification, opts Options) error {
	if spec.Stack.Type != StackGoAPI {
		return nil
	}

	if _, err := opts.executor().Output(ctx, "gofmt", "-w", root); err != nil {
		return fmt.Errorf("%w: gofmt failed on the generated project: %w", ErrGenerationFailed, err)
	}
	return nil
}

// validateGenerated runs every gate a generated project must pass before it is
// allowed to reach its destination.
func validateGenerated(ctx context.Context, root string, spec Specification, opts Options, result *Result) error {
	e := opts.executor()

	checkManifestFiles(root, spec, opts, result)
	checkPlaceholders(root, result)
	checkRuntime(root, result)
	checkGit(ctx, e, root, spec, result)

	if spec.Stack.Type == StackGoAPI {
		checkGoToolchain(ctx, e, root, result)
	}
	if spec.Deployment.Type == DeploymentCompose {
		checkCompose(ctx, e, root, result)
	}
	return nil
}

// checkManifestFiles confirms every declared file exists, and that nothing
// escaped the project directory.
func checkManifestFiles(root string, spec Specification, opts Options, result *Result) {
	manifest, err := opts.templates().Manifest(string(spec.Stack.Type))
	if err != nil {
		result.fail("Generated files", err.Error())
		return
	}

	expected := manifest.Select(string(spec.Deployment.Type))
	for _, file := range expected {
		path := projectPath(root, file.Destination)
		info, err := os.Stat(path)
		if err != nil {
			result.fail("Generated files", "missing "+file.Destination)
			return
		}
		if !strings.HasPrefix(path, root+string(filepath.Separator)) {
			result.fail("Generated files", file.Destination+" escaped the project directory")
			return
		}
		if file.Executable && info.Mode()&0o100 == 0 {
			result.fail("Generated files", file.Destination+" is not executable")
			return
		}
	}
	result.pass("Generated files", fmt.Sprintf("%d files", len(expected)))
}

// checkPlaceholders scans generated text for template syntax that did not
// render. An unresolved placeholder means a broken project, not a cosmetic bug.
func checkPlaceholders(root string, result *Result) {
	var offenders []string

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !isTextFile(path) {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if found := template.Placeholders(content); len(found) > 0 {
			rel, _ := filepath.Rel(root, path)
			offenders = append(offenders, fmt.Sprintf("%s (%s)", filepath.ToSlash(rel), strings.Join(found, " ")))
		}
		return nil
	})
	if err != nil {
		result.fail("Template placeholders", err.Error())
		return
	}
	if len(offenders) > 0 {
		result.fail("Template placeholders", "unresolved in "+strings.Join(offenders, ", "))
		return
	}
	result.pass("Template placeholders", "none remaining")
}

// checkRuntime validates the generated .foundry through the runtime engine
// itself, so a generated project is held to exactly the same standard as an
// existing one.
func checkRuntime(root string, result *Result) {
	report := runtime.ValidateRuntime(root)
	if !report.Valid() {
		var details []string
		for _, failure := range report.Failures() {
			details = append(details, failure.Name+": "+failure.Detail)
		}
		result.fail("Foundry runtime", strings.Join(details, "; "))
		return
	}
	result.pass("Foundry runtime", fmt.Sprintf("%d checks", len(report.Checks)))
}

func checkGit(ctx context.Context, e exec.Executor, root string, spec Specification, result *Result) {
	initializer := git.NewInitializer(git.NewInspector(e, root))

	branch, err := initializer.CurrentBranch(ctx)
	if err != nil {
		result.fail("Git repository", "could not read the current branch: "+err.Error())
		return
	}
	if branch != spec.Git.DefaultBranch {
		result.fail("Git repository", fmt.Sprintf("branch is %q, want %q", branch, spec.Git.DefaultBranch))
		return
	}
	result.pass("Git repository", "branch "+branch)
}

// checkGoToolchain runs the generated project's own gates: it must build, vet
// cleanly, pass its tests and already be formatted.
func checkGoToolchain(ctx context.Context, e exec.Executor, root string, result *Result) {
	if out, err := e.Output(ctx, "gofmt", "-l", root); err != nil {
		result.fail("Go formatting", err.Error())
	} else if strings.TrimSpace(out) != "" {
		result.fail("Go formatting", "unformatted: "+strings.TrimSpace(out))
	} else {
		result.pass("Go formatting", "clean")
	}

	gates := []struct {
		name string
		args []string
	}{
		{"Go build", []string{"-C", root, "build", "./..."}},
		{"Go vet", []string{"-C", root, "vet", "./..."}},
		{"Go tests", []string{"-C", root, "test", "./..."}},
	}
	for _, gate := range gates {
		out, err := e.Output(ctx, "go", gate.args...)
		if err != nil {
			result.fail(gate.name, summarize(out, err))
			continue
		}
		result.pass(gate.name, "passed")
	}
}

// checkCompose validates the generated Compose file when Docker Compose is
// available. Its absence is a skipped check: Docker is recommended for running
// the project, never required to create it.
//
// This is syntax validation only. "docker compose config" parses a file
// happily while the container it describes fails to start or never becomes
// healthy — which is exactly how a health check depending on a missing tool
// slips through. Runtime health is proven separately, by building and running
// the image, in the generator's Docker integration test and in manual
// validation. Generation itself stays fast.
func checkCompose(ctx context.Context, e exec.Executor, root string, result *Result) {
	if !dockerComposeAvailable(ctx, e) {
		result.skip(checkComposeConfig, "docker compose is not available on this machine")
		return
	}

	composeFile := projectPath(root, "docker-compose.yml")
	if out, err := e.Output(ctx, "docker", "compose", "-f", composeFile, "config", "--quiet"); err != nil {
		result.fail(checkComposeConfig, summarize(out, err))
		return
	}
	result.pass(checkComposeConfig, "syntax valid; container health checked separately")
}

// summarize turns tool output into a short, useful failure detail without
// dumping an entire build log into a CLI error.
func summarize(out string, err error) string {
	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return err.Error()
	}

	lines := strings.Split(trimmed, "\n")
	if len(lines) > 5 {
		lines = append(lines[:5], fmt.Sprintf("... (%d more lines)", len(lines)-5))
	}
	return strings.Join(lines, "; ")
}
