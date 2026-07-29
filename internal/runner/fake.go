package runner

import (
	"context"
	"time"
)

// Fake is a deterministic, in-memory Runner for tests across every package
// that depends on execution — internal/run's own tests, and any future
// caller — so none of them need a real provider CLI installed, and their
// process-lifecycle behaviour never depends on a real subprocess's timing.
//
// It is exported (not a _test.go helper) precisely so packages other than
// internal/runner can use it without duplicating a fake implementation.
type Fake struct {
	IDValue     string
	Capable     Capabilities
	InspectErr  error
	BuildErr    error
	StartErr    error
	ExitCode    int
	TimedOut    bool
	Stdout      string
	Stderr      string
	Delay       time.Duration
	LastSpec    ExecutionSpec
	LastCommand Command
}

// NewFake returns a Fake reporting itself available and non-interactive,
// exiting 0 immediately unless overridden.
func NewFake(id string) *Fake {
	return &Fake{IDValue: id, Capable: Capabilities{
		Available: true, SupportsNonInteractive: true, SupportsScopedPermissions: true, Version: "fake-1.0",
	}}
}

func (f *Fake) ID() string { return f.IDValue }

func (f *Fake) Inspect(context.Context) (Capabilities, error) {
	if f.InspectErr != nil {
		return Capabilities{}, f.InspectErr
	}
	return f.Capable, nil
}

func (f *Fake) BuildCommand(spec ExecutionSpec) (Command, error) {
	if f.BuildErr != nil {
		return Command{}, f.BuildErr
	}
	if err := validateSpec(spec); err != nil {
		return Command{}, err
	}
	cmd := Command{Path: "fake-" + f.IDValue, Args: []string{spec.Prompt}}
	f.LastCommand = cmd
	return cmd, nil
}

func (f *Fake) Start(ctx context.Context, spec ExecutionSpec, io ExecutionIO) (Process, error) {
	if f.StartErr != nil {
		return nil, f.StartErr
	}
	if _, err := f.BuildCommand(spec); err != nil {
		return nil, err
	}
	f.LastSpec = spec

	if io.Stdout != nil && f.Stdout != "" {
		io.Stdout.Write([]byte(f.Stdout))
	}
	if io.Stderr != nil && f.Stderr != "" {
		io.Stderr.Write([]byte(f.Stderr))
	}

	p := &fakeProcess{
		pid:    424242,
		waited: make(chan struct{}),
	}
	go func() {
		if f.Delay > 0 {
			time.Sleep(f.Delay)
		}
		p.result = ExitResult{ExitCode: f.ExitCode, TimedOut: f.TimedOut}
		close(p.waited)
	}()
	return p, nil
}

type fakeProcess struct {
	pid      int
	waited   chan struct{}
	result   ExitResult
	signaled bool
	killed   bool
}

func (p *fakeProcess) PID() int { return p.pid }

func (p *fakeProcess) Wait(ctx context.Context) (ExitResult, error) {
	select {
	case <-p.waited:
		return p.result, nil
	case <-ctx.Done():
		return ExitResult{}, ctx.Err()
	}
}

func (p *fakeProcess) Signal() error { p.signaled = true; return nil }
func (p *fakeProcess) Kill() error   { p.killed = true; return nil }
