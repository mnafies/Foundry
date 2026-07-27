// Package doctor inspects the machine Foundry is running on and reports
// whether it can operate: the base toolchain plus the AI engineers available
// to be put to work.
//
// The package owns the checker contract, the readiness policy and the runner.
// Knowledge of how a specific tool installs itself lives either in this
// package's small per-tool files or, for AI engineers, in internal/provider.
package doctor

import (
	"context"

	"github.com/mnafies/foundry/internal/provider"
	"github.com/mnafies/foundry/internal/runtime"
)

// DefaultCheckers is the standard Foundry registry: the environment toolchain
// followed by every known AI provider. Callers may filter or extend the slice
// before handing it to NewRunner.
func DefaultCheckers(e runtime.Executor) []Checker {
	checkers := []Checker{
		NewGitChecker(e),
		NewGoChecker(e),
		NewDockerChecker(e),
		NewOrchChecker(e),
	}
	return append(checkers, ProviderCheckers(e)...)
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

// Run is the entry point used by the CLI: inspect the given host with the
// standard registry.
func Run(ctx context.Context, e runtime.Executor) Report {
	if e == nil {
		e = runtime.System()
	}
	return NewRunner(DefaultCheckers(e)).Run(ctx)
}

// providerChecker adapts a provider.Provider to the Checker contract. The
// adapter lives here so internal/provider stays unaware of the doctor.
type providerChecker struct {
	provider provider.Provider
	exec     runtime.Executor
}

func (p providerChecker) Name() string       { return p.provider.Name() }
func (p providerChecker) Category() Category { return CategoryProviders }

// Requirement is Optional for every AI provider: Foundry reports what is
// available and lets the operator decide which engineer to hire.
func (p providerChecker) Requirement() Requirement { return Optional }

func (p providerChecker) Check(ctx context.Context) Result {
	return fromDetection(p.Name(), p.provider.Detect(ctx, p.exec))
}
