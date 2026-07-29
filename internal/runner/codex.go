package runner

import (
	"context"

	"github.com/mnafies/foundry/internal/exec"
)

// codexRunner drives OpenAI's Codex CLI.
//
// Command shape: "codex exec <prompt>". "exec" is Codex CLI's documented
// non-interactive automation subcommand: it runs one prompt to completion
// in the current directory and exits, as opposed to the default interactive
// TUI. Not verified against an installed binary (none present here); see
// docs/architecture/controlled-execution.md.
type codexRunner struct {
	exec exec.Executor
}

// NewCodexRunner returns a Runner for Codex.
func NewCodexRunner(e exec.Executor) Runner {
	if e == nil {
		e = exec.System()
	}
	return &codexRunner{exec: e}
}

func (r *codexRunner) ID() string { return "codex" }

func (r *codexRunner) Inspect(ctx context.Context) (Capabilities, error) {
	return inspectBinary(ctx, r.exec, "codex")
}

func (r *codexRunner) BuildCommand(spec ExecutionSpec) (Command, error) {
	if err := validateSpec(spec); err != nil {
		return Command{}, err
	}
	return Command{
		Path: "codex",
		Args: []string{"exec", spec.Prompt},
	}, nil
}

func (r *codexRunner) Start(ctx context.Context, spec ExecutionSpec, io ExecutionIO) (Process, error) {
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
