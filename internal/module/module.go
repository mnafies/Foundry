// Package module validates and derives Go module paths.
//
// Module paths reach Foundry from the command line and end up inside generated
// go.mod files and import statements, so they are treated as untrusted input.
package module

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ErrInvalidModulePath reports a module path Foundry will not write into a
// generated project.
var ErrInvalidModulePath = errors.New("invalid go module path")

// MaxLen bounds a module path. Real paths are far shorter; anything longer is
// a mistake or an attack.
const MaxLen = 255

// Validate checks a Go module path.
//
// It is deliberately permissive about hosts — private and self-hosted paths
// such as gitlab.example.com/platform/service must work — and strict about the
// shapes that break builds or escape directories.
func Validate(path string) error {
	switch {
	case strings.TrimSpace(path) == "":
		return fmt.Errorf("%w: module path is empty", ErrInvalidModulePath)
	case len(path) > MaxLen:
		return fmt.Errorf("%w: longer than %d characters", ErrInvalidModulePath, MaxLen)
	case strings.ContainsAny(path, " \t\n\r"):
		return fmt.Errorf("%w: %q contains whitespace", ErrInvalidModulePath, path)
	case strings.Contains(path, "://"):
		return fmt.Errorf("%w: %q looks like a URL; drop the scheme", ErrInvalidModulePath, path)
	case strings.HasPrefix(path, "/"):
		return fmt.Errorf("%w: %q must not start with a slash", ErrInvalidModulePath, path)
	case strings.HasSuffix(path, "/"):
		return fmt.Errorf("%w: %q must not end with a slash", ErrInvalidModulePath, path)
	case strings.Contains(path, `\`):
		return fmt.Errorf("%w: %q must use forward slashes", ErrInvalidModulePath, path)
	}

	for _, r := range path {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: %q contains a control character", ErrInvalidModulePath, path)
		}
	}

	for _, segment := range strings.Split(path, "/") {
		if err := validateSegment(path, segment); err != nil {
			return err
		}
	}
	return nil
}

func validateSegment(path, segment string) error {
	switch segment {
	case "":
		return fmt.Errorf("%w: %q has an empty path element", ErrInvalidModulePath, path)
	case ".", "..":
		return fmt.Errorf("%w: %q contains a %q path element", ErrInvalidModulePath, path, segment)
	}

	for _, r := range segment {
		if !allowed(r) {
			return fmt.Errorf("%w: %q contains the unsupported character %q", ErrInvalidModulePath, path, r)
		}
	}
	return nil
}

// allowed lists the characters Go module paths use in practice: alphanumerics
// plus the punctuation permitted in import paths.
func allowed(r rune) bool {
	if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
		return true
	}
	switch r {
	case '-', '.', '_', '~', '+':
		return true
	}
	return false
}

// Derive builds a safe placeholder module path for a project that was given no
// explicit module. It is intentionally an example.com path: a wrong-but-obvious
// placeholder is better than guessing a host the project does not own.
func Derive(slug string) string {
	if slug == "" {
		slug = "project"
	}
	return "example.com/" + slug
}
