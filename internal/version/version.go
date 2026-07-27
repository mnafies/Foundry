// Package version carries the Foundry build identity and normalises the
// version banners printed by external tools.
package version

import "strings"

const (
	// Name is the product name.
	Name = "Foundry"

	// Tagline is the one line product description.
	Tagline = "AI Software Company Operating System"

	// Version is the current Foundry version. Overridable at build time with
	// -ldflags "-X github.com/mnafies/foundry/internal/version.Version=v1.2.3".
	Version = "v0.1.0-dev"
)

// maxLen keeps an unexpectedly chatty tool from wrecking the report layout.
const maxLen = 64

// Normalize condenses a tool's raw version output into one concise line.
//
// It deliberately preserves the tool's own phrasing ("git version 2.47.1",
// "go version go1.26.5 darwin/arm64") rather than extracting a bare semantic
// version: parsing every vendor's format is brittle, and the full string is
// more useful when diagnosing a machine. It returns "" for unusable output,
// which the UI renders as an unknown version.
func Normalize(raw string) string {
	line := firstNonEmptyLine(raw)
	if line == "" {
		return ""
	}

	// Build metadata ("Docker version 27.4.0, build bde2b89") is noise here.
	if cut, _, found := strings.Cut(line, ", build "); found {
		line = cut
	}

	line = strings.Join(strings.Fields(line), " ")
	if runes := []rune(line); len(runes) > maxLen {
		line = string(runes[:maxLen-1]) + "…"
	}
	return line
}

func firstNonEmptyLine(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}
