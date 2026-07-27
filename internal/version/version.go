// Package version carries the Foundry build identity and helpers for reading
// version strings out of arbitrary tool output.
package version

import (
	"regexp"
	"strings"
)

const (
	// Name is the product name.
	Name = "Foundry"

	// Tagline is the one line product description.
	Tagline = "AI Software Company Operating System"

	// Version is the current Foundry version. Overridable at build time with
	// -ldflags "-X github.com/mnafies/foundry/internal/version.Version=v1.2.3".
	Version = "v0.1.0-dev"
)

// semver matches the first dotted numeric sequence in a string, which is how
// virtually every CLI reports its version ("git version 2.39.5",
// "go version go1.26.5 darwin/arm64", "Docker version 28.0.1, build abc").
var semver = regexp.MustCompile(`\d+(?:\.\d+)+(?:[-+][0-9A-Za-z.-]+)?`)

// Extract pulls the first version-looking token out of raw tool output.
// It falls back to the first non-empty line so a tool that reports something
// unusual is still surfaced rather than silently dropped.
func Extract(raw string) string {
	if match := semver.FindString(raw); match != "" {
		return match
	}
	for _, line := range strings.Split(raw, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}
