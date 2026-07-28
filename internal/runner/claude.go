package runner

import (
	"context"
	"time"

	"github.com/mnafies/foundry/internal/exec"
)

// claudeRunner drives Anthropic's Claude Code CLI.
//
// Command shape: "claude -p <prompt> --output-format text". "-p" (print
// mode) is Claude Code's documented non-interactive entry point: it runs the
// given prompt once, to completion, and exits — there is no interactive
// session to get stuck waiting on. This was not verified against an
// installed binary (none is present on the machine this was built on); see
// docs/architecture/controlled-execution.md for how to confirm and correct
// it against a real install.
type claudeRunner struct {
	exec exec.Executor
}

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
		Args: []string{"-p", spec.Prompt, "--output-format", "text"},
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
