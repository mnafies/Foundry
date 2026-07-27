package version

import (
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"git", "git version 2.47.1\n", "git version 2.47.1"},
		{"go", "go version go1.26.5 darwin/arm64", "go version go1.26.5 darwin/arm64"},
		{"docker strips build metadata", "Docker version 27.4.0, build bde2b89", "Docker version 27.4.0"},
		{"claude", "2.0.14 (Claude Code)\n", "2.0.14 (Claude Code)"},
		{"first line wins", "\n\n1.3.2\nextra chatter\n", "1.3.2"},
		{"collapses whitespace", "  orch    version   1.0.0  ", "orch version 1.0.0"},
		{"empty", "   \n\t\n", ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Normalize(test.raw); got != test.want {
				t.Errorf("Normalize(%q) = %q, want %q", test.raw, got, test.want)
			}
		})
	}
}

func TestNormalizeTruncatesRunawayOutput(t *testing.T) {
	got := Normalize(strings.Repeat("x", 500))

	if len([]rune(got)) > maxLen {
		t.Errorf("Normalize() returned %d runes, want at most %d", len([]rune(got)), maxLen)
	}
}

func TestIdentity(t *testing.T) {
	if Name != "Foundry" {
		t.Errorf("Name = %q", Name)
	}
	if Tagline != "AI Software Company Operating System" {
		t.Errorf("Tagline = %q", Tagline)
	}
	if !strings.HasPrefix(Version, "v") {
		t.Errorf("Version = %q, want a v-prefixed version", Version)
	}
}
