package runner

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestRegistryFindsRegisteredRunner(t *testing.T) {
	fake := NewFake("claude")
	registry := NewRegistry(fake)

	found, ok := registry.Find("claude")
	if !ok || found.ID() != "claude" {
		t.Fatalf("Find(claude) = %v, %v", found, ok)
	}
	if _, ok := registry.Find("missing"); ok {
		t.Fatalf("Find(missing) should not be found")
	}
}

func TestClaudeBuildCommandShape(t *testing.T) {
	r := NewClaudeRunner(nil)
	cmd, err := r.BuildCommand(ExecutionSpec{Prompt: "do the thing", WorkDir: "/tmp/work"})
	if err != nil {
		t.Fatalf("BuildCommand() error = %v", err)
	}
	if cmd.Path != "claude" {
		t.Errorf("Path = %q, want claude", cmd.Path)
	}
	want := []string{"-p", "do the thing", "--output-format", "text", "--permission-mode", "acceptEdits"}
	if !equalArgs(cmd.Args, want) {
		t.Errorf("Args = %v, want %v", cmd.Args, want)
	}
}

func TestCodexBuildCommandShape(t *testing.T) {
	r := NewCodexRunner(nil)
	cmd, err := r.BuildCommand(ExecutionSpec{Prompt: "do the thing", WorkDir: "/tmp/work"})
	if err != nil {
		t.Fatalf("BuildCommand() error = %v", err)
	}
	if cmd.Path != "codex" {
		t.Errorf("Path = %q, want codex", cmd.Path)
	}
	want := []string{"exec", "do the thing"}
	if !equalArgs(cmd.Args, want) {
		t.Errorf("Args = %v, want %v", cmd.Args, want)
	}
}

func TestGeminiBuildCommandShape(t *testing.T) {
	r := NewGeminiRunner(nil)
	cmd, err := r.BuildCommand(ExecutionSpec{Prompt: "do the thing", WorkDir: "/tmp/work"})
	if err != nil {
		t.Fatalf("BuildCommand() error = %v", err)
	}
	if cmd.Path != "gemini" {
		t.Errorf("Path = %q, want gemini", cmd.Path)
	}
	want := []string{"-p", "do the thing"}
	if !equalArgs(cmd.Args, want) {
		t.Errorf("Args = %v, want %v", cmd.Args, want)
	}
}

func TestClaudeBuildCommandNeverExpandsAccessBeyondWorkDir(t *testing.T) {
	// No "--add-dir" or similar directory-expanding flag: Claude's file
	// access is bounded to whatever WorkDir the caller sets as the
	// subprocess's cwd (internal/run always sets this to the run's isolated
	// worktree), and BuildCommand must never widen that on its own.
	r := NewClaudeRunner(nil)
	cmd, err := r.BuildCommand(ExecutionSpec{Prompt: "do the thing", WorkDir: "/tmp/work"})
	if err != nil {
		t.Fatalf("BuildCommand() error = %v", err)
	}
	for _, arg := range cmd.Args {
		if strings.Contains(arg, "add-dir") || strings.Contains(arg, "dangerously-skip-permissions") {
			t.Errorf("Args = %v contains a permission-widening flag", cmd.Args)
		}
	}
}

func TestBuildCommandRejectsEmptyPrompt(t *testing.T) {
	r := NewClaudeRunner(nil)
	if _, err := r.BuildCommand(ExecutionSpec{WorkDir: "/tmp/work"}); err == nil {
		t.Fatal("expected an error for an empty prompt")
	}
}

func TestBuildCommandRejectsEmptyWorkDir(t *testing.T) {
	r := NewClaudeRunner(nil)
	if _, err := r.BuildCommand(ExecutionSpec{Prompt: "hi"}); err == nil {
		t.Fatal("expected an error for an empty work directory")
	}
}

func TestShellRunnerDisabledByDefault(t *testing.T) {
	r := NewShellRunner([]string{"echo", "hi"}, false)
	if _, err := r.Inspect(context.Background()); !errors.Is(err, ErrShellDisabled) {
		t.Errorf("Inspect() error = %v, want ErrShellDisabled", err)
	}
	if _, err := r.BuildCommand(ExecutionSpec{Prompt: "x", WorkDir: "/tmp"}); !errors.Is(err, ErrShellDisabled) {
		t.Errorf("BuildCommand() error = %v, want ErrShellDisabled", err)
	}
	if _, err := r.Start(context.Background(), ExecutionSpec{Prompt: "x", WorkDir: "/tmp"}, ExecutionIO{}); !errors.Is(err, ErrShellDisabled) {
		t.Errorf("Start() error = %v, want ErrShellDisabled", err)
	}
}

func TestFakeRunnerReportsSuccess(t *testing.T) {
	fake := NewFake("claude")
	fake.ExitCode = 0

	proc, err := fake.Start(context.Background(), ExecutionSpec{Prompt: "hi", WorkDir: "/tmp"}, ExecutionIO{})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	result, err := proc.Wait(context.Background())
	if err != nil {
		t.Fatalf("Wait() error = %v", err)
	}
	if result.ExitCode != 0 || result.TimedOut {
		t.Errorf("result = %+v, want exit 0, not timed out", result)
	}
}

func TestFakeRunnerReportsFailure(t *testing.T) {
	fake := NewFake("claude")
	fake.ExitCode = 1

	proc, _ := fake.Start(context.Background(), ExecutionSpec{Prompt: "hi", WorkDir: "/tmp"}, ExecutionIO{})
	result, _ := proc.Wait(context.Background())
	if result.ExitCode != 1 {
		t.Errorf("ExitCode = %d, want 1", result.ExitCode)
	}
}

func equalArgs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
