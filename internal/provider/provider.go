// Package provider describes the AI engineers Foundry can put to work.
//
// A provider is declarative: a label plus the ways its CLI installs itself on a
// machine. Detection is delegated to internal/runtime, so this package has no
// knowledge of the doctor, the UI, or how results are reported.
package provider

import (
	"context"
	"path/filepath"

	"github.com/mnafies/foundry/internal/runtime"
)

// Provider is an AI engineer Foundry can delegate work to.
type Provider struct {
	// ID is the stable machine-readable key (e.g. "claude").
	ID string

	// Label is the human name shown to operators (e.g. "Claude Code").
	Label string

	// Candidates are executables to try, in priority order. Entries may be
	// bare names resolved through PATH or absolute install paths.
	Candidates []string

	// VersionArgs asks the CLI to print its version. Empty means "presence
	// only": the provider is detected but not interrogated.
	VersionArgs []string
}

// Name implements the naming half of the doctor's checker contract.
func (p Provider) Name() string { return p.Label }

// Detect probes the host for this provider.
func (p Provider) Detect(ctx context.Context, e runtime.Executor) runtime.Detection {
	return runtime.Detect(ctx, e, p.Candidates, p.VersionArgs)
}

// All returns every provider Foundry knows how to drive, in display order.
func All() []Provider {
	return []Provider{Claude(), Codex(), Gemini()}
}

// userPath joins a path relative to the current user's home directory,
// returning "" when there is no home to anchor to.
func userPath(elem ...string) string {
	home := runtime.Home()
	if home == "" {
		return ""
	}
	return filepath.Join(append([]string{home}, elem...)...)
}
