package module

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateAcceptsRealModulePaths(t *testing.T) {
	valid := []string{
		"github.com/mnafies/securelens",
		"gitlab.example.com/platform/service",
		"example.com/securelens",
		"git.internal.corp/team/sub/group/service",
		"github.com/Acme/Project-Name",
		"gopkg.in/yaml.v3",
		"example.com/service_v2",
	}

	for _, path := range valid {
		t.Run(path, func(t *testing.T) {
			if err := Validate(path); err != nil {
				t.Errorf("Validate(%q) = %v, want nil", path, err)
			}
		})
	}
}

func TestValidateRejectsMalformedModulePaths(t *testing.T) {
	tests := map[string]string{
		"empty":             "",
		"blank":             "   ",
		"https scheme":      "https://github.com/mnafies/securelens",
		"ssh scheme":        "ssh://git@github.com/x/y",
		"internal space":    "github.com/my project",
		"tab":               "github.com/x\ty",
		"newline":           "github.com/x\ny",
		"leading slash":     "/github.com/x/y",
		"trailing slash":    "github.com/mnafies/securelens/",
		"empty element":     "github.com//securelens",
		"dot element":       "github.com/./securelens",
		"traversal":         "github.com/../securelens",
		"backslash":         `github.com\mnafies\securelens`,
		"control character": "github.com/x\x00y",
		"too long":          "example.com/" + strings.Repeat("a", MaxLen),
		"unsupported char":  "github.com/user/repo?ref=main",
	}

	for name, path := range tests {
		t.Run(name, func(t *testing.T) {
			if err := Validate(path); !errors.Is(err, ErrInvalidModulePath) {
				t.Errorf("Validate(%q) error = %v, want ErrInvalidModulePath", path, err)
			}
		})
	}
}

func TestDeriveProducesAValidPlaceholder(t *testing.T) {
	got := Derive("securelens")

	if got != "example.com/securelens" {
		t.Errorf("Derive() = %q, want example.com/securelens", got)
	}
	if err := Validate(got); err != nil {
		t.Errorf("the derived placeholder does not validate: %v", err)
	}
	if err := Validate(Derive("")); err != nil {
		t.Errorf("Derive(\"\") produced an invalid module: %v", err)
	}
}
