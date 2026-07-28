package runner

import (
	"context"
	"time"

	"github.com/mnafies/foundry/internal/exec"
)

// claudeRunner drives Anthropic's Claude Code CLI.
//
// Command shape: "claude -p <prompt> --output-format text --permission-mode
// acceptEdits". "-p" (print mode) is Claude Code's documented non-interactive
// entry point: it runs the given prompt once, to completion, and exits —
// there is no interactive session to get stuck waiting on.
//
// "--permission-mode acceptEdits" is what actually fixes the failure mode a
// real SecureLens run exposed: without it, Claude prints a request for the
// operator to approve a Write tool call and stops, and — critically — still
// exits 0, which a bare exit-code check reads as success. acceptEdits
// auto-approves file read/write/edit operations while leaving every other
// tool (Bash, web fetches, etc.) still gated — the narrowest mode that
// unblocks the specific interaction observed, deliberately short of
// "--dangerously-skip-permissions", which would disable ALL permission
// checking (including destructive Bash commands) merely for convenience.
// File operations are further bounded by the process's own working
// directory, which internal/run always sets to the run's isolated worktree
// — acceptEdits never grants access outside it.
//
// This was not verified against an installed binary (none is present on the
// machine this was built on); see docs/architecture/controlled-execution.md
// for how to confirm and correct it against a real install.
type claudeRunner struct {
	exec exec.Executor
}

// claudePermissionMode is Claude Code's narrowest non-interactive mode that
// still allows file reads and writes: it auto-accepts edit-shaped tool
// calls (Read, Write, Edit) without prompting, while leaving broader tools
// (Bash and anything else) subject to normal permission checks — which, in
// a non-interactive run, means they surface as an interaction-required
// outcome rather than silently hanging or silently being granted.
const claudePermissionMode = "acceptEdits"

// NewClaudeRunner returns a Runner for Claude Code.
func NewClaudeRunner(e exec.Executor) Runner {
	if e == nil {
		e = exec.System()
	}
	return &claudeRunner{exec: e}
}

func (r *claudeRunner) ID() string { return "claude" }

func (r *claudeRunner) Inspect(ctx context.Context) (Capabilities, error) {
	return inspectBinary(ctx, r.exec, "claude")
}

func (r *claudeRunner) BuildCommand(spec ExecutionSpec) (Command, error) {
	if err := validateSpec(spec); err != nil {
		return Command{}, err
	}
	return Command{
		Path: "claude",
		Args: []string{"-p", spec.Prompt, "--output-format", "text", "--permission-mode", claudePermissionMode},
	}, nil
}

func (r *claudeRunner) Start(ctx context.Context, spec ExecutionSpec, io ExecutionIO) (Process, error) {
	cmd, err := r.BuildCommand(spec)
	if err != nil {
		return nil, err
	}
	path, err := r.exec.LookPath(cmd.Path)
	if err != nil {
		return nil, ErrUnavailable
	}
	return startProcess(ctx, path, cmd.Args, spec.WorkDir, spec.Env, io, timeoutOrDefault(spec.Timeout))
}

func timeoutOrDefault(d time.Duration) time.Duration {
	if d <= 0 {
		return 30 * time.Minute
	}
	return d
}
