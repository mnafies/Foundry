// Package runtime is Foundry's boundary with the host machine. Everything that
// touches PATH or spawns a process goes through the Executor interface, so the
// rest of the system stays deterministic and testable.
//
// Programs are executed directly with an argument array — never through a
// shell — so nothing in a tool name or argument can be interpreted as shell
// syntax.
package exec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/version"
)

// Errors reported by this package.
var (
	// ErrNotFound reports that no candidate binary could be resolved.
	ErrNotFound = errors.New("executable not found")

	// ErrTimeout reports a command killed by its own deadline. It is
	// deliberately distinguishable from a command that ran and failed: the
	// first means "give it more time", the second means "fix the code".
	ErrTimeout = errors.New("command timed out")

	// ErrCanceled reports a command stopped because the caller's context was
	// cancelled, such as an interrupted CLI session.
	ErrCanceled = errors.New("command canceled")
)

// DefaultTimeout bounds a single probe. A hung third-party CLI must never hang
// Foundry.
//
// It is sized for asking a tool its version, not for running a build: work
// that compiles or tests anything must derive a longer-lived executor with
// WithTimeout, because a cold Go build cache turns a two-second command into a
// half-minute one.
const DefaultTimeout = 5 * time.Second

// CommandError describes a process that did not succeed.
//
// It keeps what an operator or a test actually needs to diagnose the failure:
// which command ran, how it ended, and what it printed before it stopped.
type CommandError struct {
	// Command is the program and its arguments, as invoked.
	Command string

	// Timeout is the budget the command was given.
	Timeout time.Duration

	// TimedOut reports that the command was killed by that budget.
	TimedOut bool

	// Canceled reports that the caller's context ended the command.
	Canceled bool

	// ExitCode is the process exit status, or -1 when it never exited.
	ExitCode int

	// Output is the combined stdout and stderr captured before the end. It is
	// populated by every command, regardless of how it was run.
	Output string

	// Stdout and Stderr are populated only when the command was run through
	// Run/SplitExecutor, which captures the two streams separately rather
	// than interleaving them. Both are empty for a command run through the
	// plain Output method, which never had separate streams to report.
	Stdout string
	Stderr string

	// Err is the underlying os/exec error.
	Err error
}

func (e *CommandError) Error() string {
	switch {
	case e.TimedOut:
		return fmt.Sprintf("%s: timed out after %s", e.Command, e.Timeout)
	case e.Canceled:
		return fmt.Sprintf("%s: canceled", e.Command)
	case e.ExitCode >= 0:
		return fmt.Sprintf("%s: exit status %d", e.Command, e.ExitCode)
	default:
		return fmt.Sprintf("%s: %v", e.Command, e.Err)
	}
}

// Unwrap lets callers test the failure mode with errors.Is.
func (e *CommandError) Unwrap() error {
	switch {
	case e.TimedOut:
		return ErrTimeout
	case e.Canceled:
		return ErrCanceled
	default:
		return e.Err
	}
}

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

// Result is the outcome of running a command with its streams captured
// separately, for a caller that needs to tell structured stdout apart from
// diagnostic stderr rather than treating them as one blob.
type Result struct {
	// Stdout is the trimmed contents of the process's standard output.
	Stdout string

	// Stderr is the trimmed contents of the process's standard error.
	Stderr string

	// ExitCode is the process exit status, or -1 when it never exited.
	ExitCode int
}

// SplitExecutor is implemented by executors that can report a command's
// stdout and stderr separately, rather than interleaving them the way the
// plain Output method does.
//
// It is a separate, optional interface — not an addition to Executor — so
// every existing fake executor across the codebase (which implements only
// LookPath and Output) keeps compiling unchanged. A caller that needs
// separated streams type-asserts for this interface and falls back to
// Output when an executor does not provide it.
type SplitExecutor interface {
	// Run behaves like Output, except the two streams are captured into
	// separate buffers instead of one, so a caller parsing structured output
	// from stdout is never tripped up by a diagnostic line a program wrote to
	// stderr landing in the middle of it.
	Run(ctx context.Context, name string, args ...string) (Result, error)
}

// System returns the Executor backed by the real host.
func System() Executor { return systemExecutor{timeout: DefaultTimeout} }

// WithTimeout returns an executor that bounds each command by d.
//
// Executors that do not manage their own timeouts — the fakes tests inject —
// are returned unchanged, so raising a budget never changes test behaviour.
func WithTimeout(e Executor, d time.Duration) Executor {
	if setter, ok := e.(interface{ withTimeout(time.Duration) Executor }); ok && d > 0 {
		return setter.withTimeout(d)
	}
	return e
}

func (s systemExecutor) withTimeout(d time.Duration) Executor {
	s.timeout = d
	return s
}

// InDir returns an executor that runs commands in dir.
//
// Some tools resolve their state from the working directory rather than from a
// flag — ORCH finds its workspace that way — so running them correctly means
// controlling where they run, not building a path into an argument.
//
// Executors Foundry does not own are returned unchanged, so injected fakes are
// unaffected.
func InDir(e Executor, dir string) Executor {
	if setter, ok := e.(interface{ inDir(string) Executor }); ok && dir != "" {
		return setter.inDir(dir)
	}
	return e
}

func (s systemExecutor) inDir(dir string) Executor {
	s.dir = dir
	return s
}

type systemExecutor struct {
	timeout time.Duration

	// dir is the working directory commands run in. Empty means the process's
	// own directory.
	dir string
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

	// Each command gets its own deadline derived from the caller's context, so
	// a sequence of commands never shares one expiring budget.
	parent := ctx
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = s.dir
	// Give a killed process a moment to die on its own before it is signalled,
	// so partial output is flushed rather than lost.
	cmd.WaitDelay = time.Second

	out, err := cmd.CombinedOutput()
	trimmed := strings.TrimSpace(string(out))
	if err == nil {
		return trimmed, nil
	}

	return trimmed, &CommandError{
		Command:  command(name, args),
		Timeout:  timeout,
		TimedOut: errors.Is(ctx.Err(), context.DeadlineExceeded) && parent.Err() == nil,
		Canceled: parent.Err() != nil,
		ExitCode: exitCode(err),
		Output:   trimmed,
		Err:      err,
	}
}

// Run behaves like Output but captures stdout and stderr into separate
// buffers, implementing SplitExecutor. It shares Output's timeout, working
// directory and deadline-attribution behaviour exactly — only how the two
// streams are captured differs.
func (s systemExecutor) Run(ctx context.Context, name string, args ...string) (Result, error) {
	timeout := s.timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	parent := ctx
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = s.dir
	cmd.WaitDelay = time.Second

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	result := Result{
		Stdout: strings.TrimSpace(stdout.String()),
		Stderr: strings.TrimSpace(stderr.String()),
	}
	if runErr == nil {
		result.ExitCode = 0
		return result, nil
	}
	result.ExitCode = exitCode(runErr)

	combined := strings.TrimSpace(strings.TrimSpace(stdout.String()) + "\n" + strings.TrimSpace(stderr.String()))
	return result, &CommandError{
		Command:  command(name, args),
		Timeout:  timeout,
		TimedOut: errors.Is(ctx.Err(), context.DeadlineExceeded) && parent.Err() == nil,
		Canceled: parent.Err() != nil,
		ExitCode: result.ExitCode,
		Output:   combined,
		Stdout:   result.Stdout,
		Stderr:   result.Stderr,
		Err:      runErr,
	}
}

// command renders an invocation for a diagnostic message.
func command(name string, args []string) string {
	if len(args) == 0 {
		return name
	}
	return name + " " + strings.Join(args, " ")
}

// exitCode extracts a process exit status, or -1 when the process never
// exited — which is what a killed or unstartable command looks like.
func exitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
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
