package runner

import (
	"context"
	"os/exec"
	"time"
)

// process implements Process over a real os/exec.Cmd. It is shared by every
// adapter — building and starting the command differs per provider, but
// supervising it once started does not.
type process struct {
	cmd    *exec.Cmd
	waited chan struct{}
	result ExitResult
}

// startProcess builds, starts and returns a supervised process running cmd
// with the given timeout. The command's context is derived from ctx so a
// caller cancelling ctx (a caller-level shutdown) also ends the process,
// distinct from this package's own timeout handling.
func startProcess(ctx context.Context, path string, args []string, workDir string, env []string, io ExecutionIO, timeout time.Duration) (*process, error) {
	runCtx, cancel := context.WithTimeout(ctx, timeout)

	cmd := exec.CommandContext(runCtx, path, args...)
	cmd.Dir = workDir
	cmd.Env = env
	cmd.Stdout = io.Stdout
	cmd.Stderr = io.Stderr
	setProcessGroup(cmd)

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}

	p := &process{cmd: cmd, waited: make(chan struct{})}
	go func() {
		defer cancel()
		err := cmd.Wait()
		p.result = ExitResult{
			ExitCode: exitCodeOf(cmd, err),
			TimedOut: runCtx.Err() == context.DeadlineExceeded,
		}
		close(p.waited)
	}()
	return p, nil
}

func (p *process) PID() int { return p.cmd.Process.Pid }

func (p *process) Wait(ctx context.Context) (ExitResult, error) {
	select {
	case <-p.waited:
		return p.result, nil
	case <-ctx.Done():
		return ExitResult{}, ctx.Err()
	}
}

func (p *process) Signal() error { return terminate(p.cmd) }

func (p *process) Kill() error { return forceKill(p.cmd) }

// exitCodeOf extracts a process exit status. A killed process (SIGTERM,
// SIGKILL, or context cancellation) never "exited" in the ordinary sense;
// -1 distinguishes that from a real exit code, exactly as internal/exec's
// CommandError already does for the plain command executor.
func exitCodeOf(cmd *exec.Cmd, err error) int {
	if err == nil {
		return 0
	}
	if cmd.ProcessState != nil {
		if code := cmd.ProcessState.ExitCode(); code >= 0 {
			return code
		}
	}
	return -1
}
