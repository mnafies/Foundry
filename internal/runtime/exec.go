// Package runtime is Foundry's boundary with the host machine. Everything that
// touches PATH or spawns a process goes through the Executor interface, so the
// rest of the system stays deterministic and testable.
//
// Programs are executed directly with an argument array — never through a
// shell — so nothing in a tool name or argument can be interpreted as shell
// syntax.
package runtime

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/version"
)

// ErrNotFound reports that no candidate binary could be resolved.
var ErrNotFound = errors.New("executable not found")

// DefaultTimeout bounds a single probe. A hung third-party CLI must never hang
// Foundry.
const DefaultTimeout = 5 * time.Second

// Executor resolves and runs external programs. Foundry depends on this
// interface, never on os/exec directly, so hosts can be faked in tests.
type Executor interface {
	// LookPath resolves a binary name, or an absolute path, to an executable.
	// It returns ErrNotFound when the tool is absent.
	LookPath(name string) (string, error)

	// Output runs the program and returns its combined stdout/stderr, trimmed.
	// Many CLIs print their version banner to stderr, so both are captured.
	// A non-zero exit is returned as an error alongside whatever was printed.
	Output(ctx context.Context, name string, args ...string) (string, error)
}

// System returns the Executor backed by the real host.
func System() Executor { return systemExecutor{timeout: DefaultTimeout} }

type systemExecutor struct {
	timeout time.Duration
}

func (s systemExecutor) LookPath(name string) (string, error) {
	if name == "" {
		return "", ErrNotFound
	}

	// An explicit path (e.g. ~/.claude/local/claude) bypasses PATH resolution
	// but must still name an executable file.
	if strings.ContainsRune(name, os.PathSeparator) {
		info, err := os.Stat(name)
		if err != nil || info.IsDir() || info.Mode().Perm()&0o111 == 0 {
			return "", ErrNotFound
		}
		return name, nil
	}

	path, err := exec.LookPath(name)
	if err != nil {
		return "", ErrNotFound
	}
	return path, nil
}

func (s systemExecutor) Output(ctx context.Context, name string, args ...string) (string, error) {
	timeout := s.timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// Detection is the outcome of probing the host for a single tool.
type Detection struct {
	Path    string
	Version string
	Found   bool
	Err     error
}

// Detect resolves the first available candidate and asks it for its version.
// It is the single detection primitive in Foundry: environment checkers and AI
// provider checkers both funnel through here.
//
// A tool that is present but refuses to report a version is still Found, with
// an empty Version. A missing tool is an ordinary Detection with Err set to
// ErrNotFound — never a panic, never a fatal error.
func Detect(ctx context.Context, e Executor, candidates []string, versionArgs []string) Detection {
	name, path, err := Resolve(e, candidates...)
	if err != nil {
		return Detection{Err: err}
	}

	detection := Detection{Path: path, Found: true}
	if len(versionArgs) == 0 {
		return detection
	}

	// A non-zero exit is tolerated: some tools print their banner and exit 1.
	// Only genuinely empty output leaves the version unknown.
	out, _ := e.Output(ctx, name, versionArgs...)
	detection.Version = version.Normalize(out)
	return detection
}

// Resolve returns the first candidate installed on the host, with its resolved
// executable path. Candidates may be bare names or absolute paths.
func Resolve(e Executor, candidates ...string) (name, path string, err error) {
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if resolved, err := e.LookPath(candidate); err == nil {
			return candidate, resolved, nil
		}
	}
	return "", "", ErrNotFound
}

// Home returns the user's home directory, or "" when it cannot be determined.
// Used to expand well-known per-user install locations.
func Home() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}
