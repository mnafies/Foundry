package runner

import (
	"context"

	"github.com/mnafies/foundry/internal/exec"
)

// geminiRunner drives Google's Gemini CLI.
//
// Command shape: "gemini -p <prompt>". "-p"/"--prompt" is Gemini CLI's
// documented non-interactive one-shot mode: it answers the given prompt and
// exits, rather than opening its interactive chat. Not verified against an
// installed binary (none present here); see
// docs/architecture/controlled-execution.md.
type geminiRunner struct {
	exec exec.Executor
}

// NewGeminiRunner returns a Runner for Gemini.
func NewGeminiRunner(e exec.Executor) Runner {
	if e == nil {
		e = exec.System()
	}
	return &geminiRunner{exec: e}
}

func (r *geminiRunner) ID() string { return "gemini" }

func (r *geminiRunner) Inspect(ctx context.Context) (Capabilities, error) {
	return inspectBinary(ctx, r.exec, "gemini")
}

func (r *geminiRunner) BuildCommand(spec ExecutionSpec) (Command, error) {
	if err := validateSpec(spec); err != nil {
		return Command{}, err
	}
	return Command{
		Path: "gemini",
		Args: []string{"-p", spec.Prompt},
	}, nil
}

func (r *geminiRunner) Start(ctx context.Context, spec ExecutionSpec, io ExecutionIO) (Process, error) {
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
