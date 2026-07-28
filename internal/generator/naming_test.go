package generator

import (
	"errors"
	"strings"
	"testing"
)

func TestParseNameDerivesEveryForm(t *testing.T) {
	tests := []struct {
		raw  string
		want Names
	}{
		{
			raw: "SecureLens",
			want: Names{
				Display: "SecureLens", Directory: "SecureLens", Slug: "securelens",
				Package: "securelens", EnvPrefix: "SECURELENS", Docker: "securelens",
			},
		},
		{
			raw: "Secure Lens",
			want: Names{
				Display: "Secure Lens", Directory: "Secure Lens", Slug: "secure-lens",
				Package: "securelens", EnvPrefix: "SECURELENS", Docker: "secure-lens",
			},
		},
		{
			raw: "secure-lens",
			want: Names{
				Display: "secure-lens", Directory: "secure-lens", Slug: "secure-lens",
				Package: "securelens", EnvPrefix: "SECURELENS", Docker: "secure-lens",
			},
		},
		{
			raw: "secure_lens",
			want: Names{
				Display: "secure_lens", Directory: "secure_lens", Slug: "secure-lens",
				Package: "securelens", EnvPrefix: "SECURELENS", Docker: "secure-lens",
			},
		},
		{
			raw: "  Trimmed  ",
			want: Names{
				Display: "Trimmed", Directory: "Trimmed", Slug: "trimmed",
				Package: "trimmed", EnvPrefix: "TRIMMED", Docker: "trimmed",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.raw, func(t *testing.T) {
			got, err := ParseName(test.raw)
			if err != nil {
				t.Fatalf("ParseName(%q) error = %v", test.raw, err)
			}
			if got != test.want {
				t.Errorf("ParseName(%q)\n got: %+v\nwant: %+v", test.raw, got, test.want)
			}
		})
	}
}

func TestParseNameHandlesDigitsAndSymbols(t *testing.T) {
	got, err := ParseName("9 Lives!")
	if err != nil {
		t.Fatalf("ParseName() error = %v", err)
	}
	if got.Slug != "9-lives" {
		t.Errorf("Slug = %q, want 9-lives", got.Slug)
	}
	// A Go package name may not start with a digit.
	if got.Package != "app9lives" {
		t.Errorf("Package = %q, want a non-numeric identifier", got.Package)
	}
	if got.EnvPrefix != "APP9LIVES" {
		t.Errorf("EnvPrefix = %q", got.EnvPrefix)
	}
}

func TestParseNameRejectsUnsafeNames(t *testing.T) {
	tests := map[string]string{
		"empty":              "",
		"blank":              "   ",
		"current directory":  ".",
		"parent directory":   "..",
		"traversal":          "../escape",
		"unix separator":     "some/project",
		"windows separator":  `some\project`,
		"control character":  "bad\x00name",
		"newline":            "two\nlines",
		"leading hyphen":     "-flag",
		"symbols only":       "!!!",
		"reserved device":    "CON",
		"reserved device up": "nul",
		"too long":           strings.Repeat("x", MaxNameLen+1),
	}

	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseName(raw); !errors.Is(err, ErrInvalidProjectName) {
				t.Errorf("ParseName(%q) error = %v, want ErrInvalidProjectName", raw, err)
			}
		})
	}
}

func TestParseNameAcceptsTheLengthLimit(t *testing.T) {
	if _, err := ParseName(strings.Repeat("x", MaxNameLen)); err != nil {
		t.Errorf("ParseName(%d characters) error = %v, want nil", MaxNameLen, err)
	}
}

// The separator rejection must point the operator at the flag that does what
// they were trying to do.
func TestPathSeparatorErrorSuggestsDirectoryFlag(t *testing.T) {
	_, err := ParseName("nested/project")

	if err == nil || !strings.Contains(err.Error(), "--directory") {
		t.Errorf("error = %v, want it to suggest --directory", err)
	}
}
