package exec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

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

// Each command derives its own deadline, so a sequence of slow-but-legal
// commands does not share one expiring budget.
func TestEachCommandGetsAFreshDeadline(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "tick", "sleep 0.4\necho tick\n")
	t.Setenv("PATH", dir+":/usr/bin:/bin")

	e := WithTimeout(System(), time.Second)
	for i := 0; i < 3; i++ {
		if _, err := e.Output(context.Background(), "tick"); err != nil {
			t.Fatalf("command %d failed: %v", i+1, err)
		}
	}
}
