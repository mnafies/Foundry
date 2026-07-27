// Package doctor inspects the machine Foundry is running on and reports
// whether it can operate: the base toolchain plus the AI engineers available
// to be put to work.
//
// The package owns the checker contract and the registry. Concrete knowledge
// about how a tool installs itself lives either in this package's small
// per-tool files or, for AI engineers, in internal/provider.
package doctor

import (
	"context"

	"github.com/mnafies/foundry/internal/provider"
	"github.com/mnafies/foundry/internal/runtime"
)

// Section titles used by the standard registry.
const (
	SectionEnvironment = "Environment"
	SectionProviders   = "AI Providers"
)

// New builds the standard Foundry registry. Passing a nil Executor uses the
// real host; tests inject their own.
func New(e runtime.Executor) *Runner {
	if e == nil {
		e = runtime.System()
	}

	runner := &Runner{}
	runner.Register(SectionEnvironment,
		NewGitChecker(e),
		NewGoChecker(e),
		NewDockerChecker(e),
		NewOrchChecker(e),
	)
	runner.RegisterAny(SectionProviders, ProviderCheckers(e)...)
	return runner
}

// Run is the one-line entry point used by the CLI.
func Run(ctx context.Context) Report {
	return New(nil).Run(ctx)
}

// ProviderCheckers wraps every known AI provider as a Checker. Adding a
// provider to internal/provider is enough to have the doctor report on it.
func ProviderCheckers(e runtime.Executor) []Checker {
	providers := provider.All()
	checkers := make([]Checker, 0, len(providers))
	for _, p := range providers {
		checkers = append(checkers, providerChecker{provider: p, exec: e})
	}
	return checkers
}

// providerChecker adapts a provider.Provider to the doctor's Checker contract.
// The adapter lives here so internal/provider stays unaware of the doctor.
type providerChecker struct {
	provider provider.Provider
	exec     runtime.Executor
}

func (p providerChecker) Name() string { return p.provider.Name() }

// Required is false for every individual provider: Foundry needs at least one
// AI engineer, not any particular one. That rule is enforced by the section.
func (p providerChecker) Required() bool { return false }

func (p providerChecker) Check(ctx context.Context) Result {
	return fromDetection(p.Name(), p.provider.Detect(ctx, p.exec))
}
