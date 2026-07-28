package exec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Helper-process pattern (the same one os/exec's own tests use): this test
// binary can re-invoke itself as a controlled child process, selected by an
// environment variable TestMain checks before anything else runs.
//
// This exists because a freshly written-and-chmod'd shell script's *first*
// execution can carry a large, host-dependent startup cost — on this machine,
// roughly 500-600ms, plausibly macOS verifying a newly created executable —
// on top of whatever the script itself does. That cost is invisible to a
// script's own logic but very visible to a test with a tight timing margin.
// Re-invoking the already-running, already-verified test binary has none of
// that variance: it is simply another fork+exec of a binary the OS has
// already validated once, this run.
const helperModeEnv = "FOUNDRY_EXEC_TEST_HELPER_MODE"
const helperWaitEnv = "FOUNDRY_EXEC_TEST_HELPER_WAIT"

func TestMain(m *testing.M) {
	// Checked before m.Run() is ever called, so a re-executed child can never
	// fall through into running the whole suite recursively, regardless of
	// what arguments or testing flags happen to be present.
	if mode := os.Getenv(helperModeEnv); mode != "" {
		os.Exit(runHelperProcess(mode))
	}
	os.Exit(m.Run())
}

// runHelperProcess implements the modes a test can select. Each is a small,
// deterministic behaviour a real-world command exhibits, without needing a
// shell.
func runHelperProcess(mode string) int {
	switch mode {
	case "instant":
		return 0
	case "wait":
		d, err := time.ParseDuration(os.Getenv(helperWaitEnv))
		if err != nil {
			fmt.Fprintln(os.Stderr, "invalid helper wait duration:", err)
			return 2
		}
		time.Sleep(d)
		fmt.Println("tick")
		return 0
	case "block":
		// A bare `select {}` is detected by the Go runtime as a permanent
		// deadlock (no goroutine could ever make progress) and crashes the
		// process immediately instead of actually blocking. A goroutine
		// sleeping on a real timer is "waiting", not deadlocked, so this
		// blocks until the parent kills it via context cancellation, as
		// intended.
		for {
			time.Sleep(time.Hour)
		}
	case "fail":
		fmt.Fprintln(os.Stderr, "boom")
		return 3
	case "split":
		// Interleaves writes to both streams, so a caller that combines them
		// (as CombinedOutput does) is likely to see the two blocks mixed
		// together, while a caller that captures them separately (Run) must
		// still see each stream exactly as written, regardless of timing.
		fmt.Fprint(os.Stdout, "STDOUT-A\n")
		fmt.Fprint(os.Stderr, "STDERR-A\n")
		time.Sleep(5 * time.Millisecond)
		fmt.Fprint(os.Stdout, "STDOUT-B\n")
		fmt.Fprint(os.Stderr, "STDERR-B\n")
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown helper mode: %q\n", mode)
		return 2
	}
}

// helperSelf returns the path of this compiled test binary, to be re-invoked
// as a helper subprocess. helperMode additionally arms the environment
// variable that routes the child into runHelperProcess instead of the test
// suite; t.Setenv restores it automatically, so nothing leaks between tests.
func helperSelf(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("locating the test binary: %v", err)
	}
	return exe
}

func helperMode(t *testing.T, mode string) {
	t.Helper()
	t.Setenv(helperModeEnv, mode)
}

// fakeExecutor stands in for an executor Foundry does not own, such as the
// fakes injected by tests in other packages.
type fakeExecutor struct{}

func (fakeExecutor) LookPath(string) (string, error) { return "", ErrNotFound }
func (fakeExecutor) Output(context.Context, string, ...string) (string, error) {
	return "", nil
}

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
	t.Setenv("PATH", dir+":/usr/bin:/bin")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := System().Output(ctx, "sleepy-tool"); err == nil {
		t.Error("Output() error = nil, want a cancellation error")
	}
}

// The executor's default budget suits version probes. Work that compiles
// anything must be able to ask for more, or a cold build cache kills it.
func TestWithTimeoutRaisesTheBudget(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "slow-tool", "sleep 2\necho done\n")
	// The scripts call sleep, so the system paths must remain reachable.
	t.Setenv("PATH", dir+":/usr/bin:/bin")

	quick := WithTimeout(System(), 200*time.Millisecond)
	if _, err := quick.Output(context.Background(), "slow-tool"); !errors.Is(err, ErrTimeout) {
		t.Fatalf("a 200ms budget did not stop a 2s command: %v", err)
	}

	patient := WithTimeout(System(), 30*time.Second)
	out, err := patient.Output(context.Background(), "slow-tool")
	if err != nil {
		t.Fatalf("a 30s budget failed a 2s command: %v", err)
	}
	if out != "done" {
		t.Errorf("output = %q, want %q", out, "done")
	}
}

// An executor that manages no timeouts of its own — the fakes tests inject —
// must be returned unchanged, so raising a budget never alters test behaviour.
func TestWithTimeoutLeavesForeignExecutorsAlone(t *testing.T) {
	fake := fakeExecutor{}

	if got := WithTimeout(fake, time.Minute); got != Executor(fake) {
		t.Error("WithTimeout replaced an executor it does not own")
	}
}

func TestTimeoutErrorCarriesDiagnostics(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "chatty-tool", "echo first line\necho second line\nsleep 5\n")
	t.Setenv("PATH", dir+":/usr/bin:/bin")

	// The budget is comfortably longer than the two echoes take, so the output
	// is certainly drained before the deadline kills the sleep. A shorter
	// budget would race the process's own startup and make the assertion about
	// retained output flaky rather than meaningful.
	out, err := WithTimeout(System(), 1500*time.Millisecond).
		Output(context.Background(), "chatty-tool", "--flag", "value")

	var commandErr *CommandError
	if !errors.As(err, &commandErr) {
		t.Fatalf("error = %v (%T), want a *CommandError", err, err)
	}
	if !commandErr.TimedOut || commandErr.Canceled {
		t.Errorf("error = %+v, want TimedOut", commandErr)
	}
	if !errors.Is(err, ErrTimeout) {
		t.Error("the error does not match ErrTimeout")
	}
	// The command is named, so a failure says what ran.
	if !strings.Contains(commandErr.Command, "chatty-tool --flag value") {
		t.Errorf("Command = %q", commandErr.Command)
	}
	if commandErr.Timeout != 1500*time.Millisecond {
		t.Errorf("Timeout = %v", commandErr.Timeout)
	}
	// Whatever the command managed to print is preserved.
	if !strings.Contains(commandErr.Output, "first line") || !strings.Contains(out, "first line") {
		t.Errorf("output was lost: %q / %q", commandErr.Output, out)
	}
	// A killed process never exited.
	if commandErr.ExitCode != -1 {
		t.Errorf("ExitCode = %d, want -1 for a killed process", commandErr.ExitCode)
	}
	if !strings.Contains(commandErr.Error(), "timed out") {
		t.Errorf("Error() = %q", commandErr.Error())
	}
}

// A command that ran and failed must stay distinguishable from one that was
// killed: the first means fix the code, the second means give it more time.
func TestExitFailureIsNotATimeout(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "failing-tool", "echo boom >&2\nexit 3\n")
	t.Setenv("PATH", dir)

	_, err := System().Output(context.Background(), "failing-tool")

	var commandErr *CommandError
	if !errors.As(err, &commandErr) {
		t.Fatalf("error = %v, want a *CommandError", err)
	}
	if errors.Is(err, ErrTimeout) {
		t.Error("a failing command was reported as a timeout")
	}
	if commandErr.ExitCode != 3 {
		t.Errorf("ExitCode = %d, want 3", commandErr.ExitCode)
	}
	if !strings.Contains(commandErr.Output, "boom") {
		t.Errorf("stderr was not captured: %q", commandErr.Output)
	}
}

// A caller-supplied deadline (as opposed to an explicit Cancel call) must
// still be attributed to the parent, not to the executor's own budget: the
// two have different fixes. Widening the executor's timeout does nothing for
// a caller that only ever gave the operation 50ms in the first place.
func TestParentDeadlineIsDistinguishedFromExecutorTimeout(t *testing.T) {
	helperMode(t, "block")
	self := helperSelf(t)

	parent, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	// The helper blocks until killed, so this never races a real duration
	// against the parent's deadline: only the parent's 100ms can possibly end
	// it, since the executor's own budget is vastly larger.
	_, err := WithTimeout(System(), 5*time.Second).Output(parent, self)

	var commandErr *CommandError
	if !errors.As(err, &commandErr) {
		t.Fatalf("error = %v, want a *CommandError", err)
	}
	if !commandErr.Canceled || commandErr.TimedOut {
		t.Errorf("error = %+v, want Canceled from the parent deadline, not TimedOut", commandErr)
	}
	if !errors.Is(err, ErrCanceled) {
		t.Error("the error does not match ErrCanceled")
	}
	if errors.Is(err, ErrTimeout) {
		t.Error("a parent deadline was reported as the executor's own timeout")
	}
}

// A trivial command that finishes well inside its budget succeeds cleanly —
// the baseline every other case in this file is contrasted against.
func TestSuccessfulCommandCompletesWithinBudget(t *testing.T) {
	helperMode(t, "instant")
	self := helperSelf(t)

	// Generous on purpose: under -race, the re-executed binary is much larger
	// and slower to fork+exec, and this host's load has been observed to spike
	// launch latency well past a naive budget (see TestEachCommandGetsAFreshDeadline).
	if _, err := WithTimeout(System(), 15*time.Second).Output(context.Background(), self); err != nil {
		t.Errorf("Output() error = %v, want nil", err)
	}
}

func TestCancellationIsReportedAsCancellation(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "sleepy-tool", "sleep 30\n")
	t.Setenv("PATH", dir+":/usr/bin:/bin")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := System().Output(ctx, "sleepy-tool")

	if !errors.Is(err, ErrCanceled) {
		t.Errorf("error = %v, want ErrCanceled", err)
	}
	if errors.Is(err, ErrTimeout) {
		t.Error("a cancelled command was reported as a timeout")
	}
}

// Each command derives its own deadline, so a sequence of commands does not
// share one expiring budget.
//
// This guards a specific regression: if a future refactor computed the
// deadline once — say, when the executor is constructed by WithTimeout,
// rather than fresh inside every Output call — a command run after that
// budget had already been spent would inherit an already-expired context
// instead of a full new one.
//
// Proving that without racing the wall clock: the first call uses a helper
// that never exits on its own ("block"), so the executor's own timeout is
// the *only* thing that can end it, and it reliably does — this doesn't
// depend on how quickly the process happened to start, only on it
// eventually running, since exec.CommandContext kills whatever is running
// (or about to run) the moment its context's deadline fires. So the first
// call is guaranteed, by construction, to spend the executor's full budget.
//
// The second call then reuses the same executor and expects to succeed
// quickly. If the deadline were shared or computed once at construction, that
// budget is already spent: the second call's context would already be Done,
// and exec.CommandContext's Start returns that error synchronously, before
// even forking. A properly fresh-per-call deadline gives this call its own
// full window, so it succeeds regardless of how long the first call's
// timeout took in wall-clock terms.
//
// The budget is set generously (well beyond ordinary process-launch jitter,
// including under heavy host load) because unlike a design that races a
// helper's own work against the deadline, nothing here depends on that
// jitter stayed small — only on both calls eventually completing within it.
func TestEachCommandGetsAFreshDeadline(t *testing.T) {
	helperMode(t, "block")
	self := helperSelf(t)

	const budget = 15 * time.Second
	e := WithTimeout(System(), budget)

	_, err := e.Output(context.Background(), self)
	var commandErr *CommandError
	if !errors.As(err, &commandErr) || !commandErr.TimedOut {
		t.Fatalf("first command error = %v, want a *CommandError with TimedOut", err)
	}

	// Switching the helper mode does not touch the executor's deadline in any
	// way; it only changes what the *next* invocation of the re-executed test
	// binary does once it starts.
	helperMode(t, "instant")

	if _, err := e.Output(context.Background(), self); err != nil {
		t.Fatalf("second command failed after the executor's budget had already elapsed once: %v", err)
	}
}

// Run must report stdout and stderr separately, even when a process
// interleaves writes to both — unlike Output, which combines them and would
// let a stderr line land in the middle of stdout's content.
func TestRunCapturesStdoutAndStderrSeparately(t *testing.T) {
	helperMode(t, "split")
	self := helperSelf(t)

	result, err := System().(SplitExecutor).Run(context.Background(), self)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Stdout != "STDOUT-A\nSTDOUT-B" {
		t.Errorf("Stdout = %q, want the two stdout lines only, in order", result.Stdout)
	}
	if result.Stderr != "STDERR-A\nSTDERR-B" {
		t.Errorf("Stderr = %q, want the two stderr lines only, in order", result.Stderr)
	}
	if result.ExitCode != 0 {
		t.Errorf("ExitCode = %d, want 0", result.ExitCode)
	}
}

// A failed command run through Run must still preserve both streams for
// diagnostics, on the returned CommandError.
func TestRunPreservesBothStreamsOnFailure(t *testing.T) {
	helperMode(t, "fail")
	self := helperSelf(t)

	_, err := System().(SplitExecutor).Run(context.Background(), self)
	var commandErr *CommandError
	if !errors.As(err, &commandErr) {
		t.Fatalf("error = %v, want a *CommandError", err)
	}
	if commandErr.Stderr != "boom" {
		t.Errorf("Stderr = %q, want %q", commandErr.Stderr, "boom")
	}
	if commandErr.ExitCode != 3 {
		t.Errorf("ExitCode = %d, want 3", commandErr.ExitCode)
	}
}
