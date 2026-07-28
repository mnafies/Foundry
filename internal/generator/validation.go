package generator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mnafies/foundry/internal/doctor"
	"github.com/mnafies/foundry/internal/exec"
)

// CheckDestination verifies that a destination is somewhere Foundry is willing
// to create a project.
//
// Every rejection here is a place where a mistyped flag would otherwise write
// files across a developer's machine: the filesystem root, a home directory, an
// ancestor of the working directory, or a path reached through a symlink that
// leaves the tree the operator named.
func CheckDestination(destination, workingDir string, force bool) error {
	clean := filepath.Clean(destination)
	if !filepath.IsAbs(clean) {
		return fmt.Errorf("%w: %q is not an absolute path", ErrUnsafeDestination, destination)
	}

	if err := checkForbiddenRoots(clean, workingDir); err != nil {
		return err
	}
	if err := checkSymlinkEscape(clean); err != nil {
		return err
	}
	return checkEmptiness(clean, force)
}

func checkForbiddenRoots(clean, workingDir string) error {
	if clean == string(filepath.Separator) || filepath.Dir(clean) == clean {
		return fmt.Errorf("%w: refusing to generate into the filesystem root", ErrUnsafeDestination)
	}

	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if sameOrResolved(clean, home) {
			return fmt.Errorf("%w: refusing to generate into the home directory itself", ErrUnsafeDestination)
		}
	}

	if workingDir != "" {
		absWorking, err := filepath.Abs(workingDir)
		if err == nil {
			// Generating into an ancestor of the working directory would scatter
			// a project on top of whatever is already there.
			if absWorking != clean && isParent(clean, absWorking) {
				return fmt.Errorf(
					"%w: %s contains the current directory; choose a subdirectory instead",
					ErrUnsafeDestination, clean)
			}
		}
	}
	return nil
}

// checkSymlinkEscape resolves the nearest existing ancestor and refuses a
// destination that symlinks out of it. The destination itself need not exist.
func checkSymlinkEscape(clean string) error {
	existing := clean
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return nil
		}
		existing = parent
	}

	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return fmt.Errorf("%w: resolving %s: %w", ErrUnsafeDestination, existing, err)
	}

	// The resolved ancestor must still be an ancestor of the destination,
	// modulo the platform's own root symlinks (macOS /var -> /private/var),
	// which resolve consistently for both paths.
	resolvedDestination := filepath.Join(resolved, strings.TrimPrefix(clean, existing))
	if resolvedDestination != clean && !isParent(resolved, resolvedDestination) {
		return fmt.Errorf("%w: %s is reached through a symlink that leaves the destination",
			ErrUnsafeDestination, clean)
	}

	info, err := os.Lstat(clean)
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: %s is a symlink", ErrUnsafeDestination, clean)
	}
	return nil
}

func checkEmptiness(clean string, force bool) error {
	entries, err := os.ReadDir(clean)
	switch {
	case os.IsNotExist(err):
		return nil
	case err != nil:
		if info, statErr := os.Stat(clean); statErr == nil && !info.IsDir() {
			return fmt.Errorf("%w: %s is a file", ErrUnsafeDestination, clean)
		}
		return fmt.Errorf("%w: reading %s: %w", ErrUnsafeDestination, clean, err)
	case len(entries) == 0:
		return nil
	case force:
		return nil
	default:
		return fmt.Errorf(
			"%w: %s already contains %d entries; use --force to generate into it, which backs up any file it replaces",
			ErrDestinationNotEmpty, clean, len(entries))
	}
}

// sameOrResolved compares two paths, tolerating platform symlinks.
func sameOrResolved(a, b string) bool {
	if a == b {
		return true
	}
	resolvedA, errA := filepath.EvalSymlinks(a)
	resolvedB, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && resolvedA == resolvedB
}

// isParent reports whether parent contains child.
func isParent(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "."
}

// requiredTools checks the machine can actually produce the project.
//
// Detection is the doctor engine's job, not the generator's: this reuses the
// same checkers "foundry doctor" reports.
func requiredTools(ctx context.Context, e exec.Executor, spec Specification) error {
	checkers := []doctor.Checker{doctor.NewGitChecker(e)}
	if spec.Stack.Type == StackGoAPI {
		checkers = append(checkers, doctor.NewGoChecker(e))
	}

	probeCtx, cancel := context.WithTimeout(ctx, ToolCheckTimeout)
	defer cancel()

	report := doctor.NewRunner(checkers).Run(probeCtx)
	for _, section := range report.Sections {
		for _, result := range section.Results {
			if !result.Found {
				return fmt.Errorf("%w: %s is required to generate this project", ErrToolMissing, result.Name)
			}
		}
	}
	return nil
}

// dockerComposeAvailable reports whether "docker compose" can be used to
// validate the generated Compose file. Its absence is a skipped check, never a
// failed generation.
func dockerComposeAvailable(ctx context.Context, e exec.Executor) bool {
	if _, err := e.LookPath("docker"); err != nil {
		return false
	}
	_, err := runStage(ctx, e, ToolCheckTimeout, "docker", "compose", "version")
	return err == nil
}
