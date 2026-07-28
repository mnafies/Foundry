package organization

import (
	"context"
	"fmt"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/exec"
	"github.com/mnafies/foundry/internal/provider"
)

// Availability records which providers this machine can actually drive.
//
// It is a snapshot of the host, taken once per command, and never stored: an
// agent file records the provider that was chosen, not what happened to be
// installed on the machine that chose it.
type Availability map[agent.Provider]bool

// Installed reports whether a provider can be used here. The shell adapter is
// always available: it is a local convention, not a binary.
func (a Availability) Installed(p agent.Provider) bool {
	if p == agent.ProviderShell {
		return true
	}
	return a[p]
}

// AnyAI reports whether at least one AI provider is installed.
func (a Availability) AnyAI() bool {
	for _, p := range preferenceOrder {
		if a[p] {
			return true
		}
	}
	return false
}

// preferenceOrder is the deterministic order auto-selection falls back
// through. It is fixed so two machines with the same tools make the same
// choice.
var preferenceOrder = []agent.Provider{agent.ProviderClaude, agent.ProviderCodex, agent.ProviderGemini}

// DetectAvailability probes the host for installed AI providers, reusing the
// same provider descriptors the doctor engine uses. It never reads
// credentials and never invokes a provider beyond asking for its version.
func DetectAvailability(ctx context.Context, e exec.Executor) Availability {
	if e == nil {
		e = exec.System()
	}

	available := make(Availability, len(provider.All()))
	for _, p := range provider.All() {
		detection := p.Detect(ctx, e)
		available[agent.Provider(p.ID)] = detection.Found
	}
	return available
}

// Selection is the outcome of choosing a provider for an agent.
type Selection struct {
	// Provider is the concrete provider recorded on the agent.
	Provider agent.Provider

	// Available reports whether that provider is installed here.
	Available bool

	// Source explains how the provider was chosen, for the operator.
	Source string

	// Warning is set when the choice deserves explanation.
	Warning string
}

// Sources of a provider selection.
const (
	SourceExplicit       = "explicit"
	SourceRoleDefault    = "role recommendation"
	SourceFallback       = "fallback to an installed provider"
	SourceOrgDefault     = "organization default"
	SourceUnavailableAll = "no AI provider installed"
)

// SelectProvider decides which provider an agent is hired with.
//
// The rules, in order:
//
//  1. An explicit provider wins, and must be installed unless the caller
//     accepts an unavailable one.
//  2. "auto" prefers the role's recommendation when it is installed.
//  3. Otherwise it falls back to any installed AI provider, in a fixed order.
//  4. With nothing installed, the recommendation is still recorded — so the
//     organization is portable — and the caller is told the agent cannot work
//     here yet.
func SelectProvider(requested, roleRecommendation, orgDefault agent.Provider, available Availability, allowUnavailable bool) (Selection, error) {
	if requested != "" && requested != agent.ProviderAuto {
		if !available.Installed(requested) && !allowUnavailable {
			return Selection{}, fmt.Errorf(
				"%w: %q is not installed; install it or pass --allow-unavailable",
				ErrProviderUnavailable, requested)
		}
		selection := Selection{Provider: requested, Available: available.Installed(requested), Source: SourceExplicit}
		if !selection.Available {
			selection.Warning = fmt.Sprintf("%s is not installed on this machine", requested.Display())
		}
		return selection, nil
	}

	// "auto": start from the role's recommendation, then the organization
	// default, then the fixed preference order.
	preferred := roleRecommendation
	source := SourceRoleDefault
	if preferred == "" || preferred == agent.ProviderAuto {
		preferred, source = orgDefault, SourceOrgDefault
	}
	if preferred == "" || preferred == agent.ProviderAuto {
		preferred, source = agent.ProviderClaude, SourceFallback
	}

	if available.Installed(preferred) {
		return Selection{Provider: preferred, Available: true, Source: source}, nil
	}

	for _, candidate := range preferenceOrder {
		if available.Installed(candidate) {
			return Selection{
				Provider:  candidate,
				Available: true,
				Source:    SourceFallback,
				Warning: fmt.Sprintf("%s is not installed; hired with %s instead",
					preferred.Display(), candidate.Display()),
			}, nil
		}
	}

	return Selection{
		Provider:  preferred,
		Available: false,
		Source:    SourceUnavailableAll,
		Warning: fmt.Sprintf(
			"no AI provider is installed; recorded %s and hired inactive — install a provider, then run \"foundry org update\" with --status active",
			preferred.Display()),
	}, nil
}
