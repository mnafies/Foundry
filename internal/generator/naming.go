package generator

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ErrInvalidProjectName reports a project name Foundry will not turn into a
// directory, a module path or an identifier.
var ErrInvalidProjectName = errors.New("invalid project name")

// MaxNameLen bounds a project name. Real names are far shorter, and the limit
// keeps derived paths comfortably inside filesystem limits.
const MaxNameLen = 64

// Names holds every form of a project's name Foundry needs.
//
// The forms are derived once, at the boundary, so no template or command ever
// re-derives them differently:
//
//	Display   "SecureLens"   as the operator typed it, for prose and titles
//	Directory "SecureLens"   the destination directory, the display name verbatim
//	Slug      "securelens"   lowercase, hyphen-separated: URLs, containers, module paths
//	Package   "securelens"   a valid Go identifier
//	EnvPrefix "SECURELENS"   the environment variable namespace
//	Docker    "securelens"   the Docker Compose project name
type Names struct {
	Display   string `json:"display"`
	Directory string `json:"directory"`
	Slug      string `json:"slug"`
	Package   string `json:"package"`
	EnvPrefix string `json:"environment_prefix"`
	Docker    string `json:"docker"`
}

// reservedDeviceNames are refused because a directory with one of these names
// is unusable on Windows, and a project generated on macOS may well be cloned
// there.
var reservedDeviceNames = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
	"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

// ParseName validates a project name and derives every form Foundry needs.
//
// Accepted: "SecureLens", "Secure Lens", "secure-lens", "secure_lens".
// Rejected: empty names, "." and "..", path separators, traversal, control
// characters, reserved device names, anything that normalizes to nothing, and
// anything longer than MaxNameLen.
func ParseName(raw string) (Names, error) {
	display := strings.TrimSpace(raw)

	switch {
	case display == "":
		return Names{}, fmt.Errorf("%w: name is empty", ErrInvalidProjectName)
	case len(display) > MaxNameLen:
		return Names{}, fmt.Errorf("%w: %q is longer than %d characters", ErrInvalidProjectName, display, MaxNameLen)
	case display == "." || display == "..":
		return Names{}, fmt.Errorf("%w: %q is a directory reference, not a name", ErrInvalidProjectName, display)
	case strings.ContainsAny(display, `/\`):
		return Names{}, fmt.Errorf(
			"%w: %q contains a path separator; use --directory to choose where the project is created",
			ErrInvalidProjectName, display)
	case strings.Contains(display, ".."):
		return Names{}, fmt.Errorf("%w: %q contains a path traversal sequence", ErrInvalidProjectName, display)
	case strings.HasPrefix(display, "-"):
		return Names{}, fmt.Errorf("%w: %q must not start with a hyphen", ErrInvalidProjectName, display)
	}

	for _, r := range display {
		if unicode.IsControl(r) {
			return Names{}, fmt.Errorf("%w: %q contains a control character", ErrInvalidProjectName, display)
		}
	}

	slug := slugify(display)
	if slug == "" {
		return Names{}, fmt.Errorf("%w: %q has no letters or digits to derive a name from", ErrInvalidProjectName, display)
	}
	if reservedDeviceNames[slug] {
		return Names{}, fmt.Errorf("%w: %q is a reserved device name", ErrInvalidProjectName, display)
	}

	pkg := packageName(slug)
	return Names{
		Display:   display,
		Directory: display,
		Slug:      slug,
		Package:   pkg,
		EnvPrefix: strings.ToUpper(pkg),
		Docker:    slug,
	}, nil
}

// slugify lowercases a name and joins its alphanumeric runs with hyphens:
// "Secure Lens" and "secure_lens" both become "secure-lens".
func slugify(name string) string {
	var out strings.Builder
	pendingSeparator := false

	for _, r := range name {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if pendingSeparator && out.Len() > 0 {
				out.WriteByte('-')
			}
			pendingSeparator = false
			out.WriteRune(unicode.ToLower(r))
		default:
			pendingSeparator = true
		}
	}
	return out.String()
}

// packageName reduces a slug to a valid Go identifier: hyphens dropped, and a
// leading digit prefixed so the result is never a numeric literal.
func packageName(slug string) string {
	pkg := strings.ReplaceAll(slug, "-", "")
	if pkg == "" {
		return "project"
	}
	if unicode.IsDigit(rune(pkg[0])) {
		return "app" + pkg
	}
	return pkg
}
