// Package template renders Foundry's embedded project templates.
//
// The engine is deliberately small. Templates are data: they are rendered with
// text/template against an explicit data model, with no custom functions, no
// filesystem access and no process execution. Every template ships inside the
// Foundry binary; nothing is ever fetched from the network.
package template

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

// Errors reported by this package.
var (
	// ErrInvalidManifest reports a manifest Foundry will not act on.
	ErrInvalidManifest = errors.New("invalid template manifest")

	// ErrRenderFailed reports a template that could not be rendered.
	ErrRenderFailed = errors.New("template render failed")

	// ErrUnsupportedManifestVersion reports a manifest from a newer Foundry.
	ErrUnsupportedManifestVersion = errors.New("unsupported template manifest version")
)

// ManifestVersion is the manifest schema this build writes and reads.
// Unsupported versions are refused, never migrated.
const ManifestVersion = 1

// ManifestFile is the file name of a stack's manifest.
const ManifestFile = "manifest.yaml"

// Manifest is a stack's typed inventory of template files.
//
// Foundry never scans a directory and generates whatever it finds: every
// generated file is declared here, which is what makes the plan knowable
// before anything is written.
type Manifest struct {
	Version     int    `yaml:"version"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Files       []File `yaml:"files"`
}

// File declares one generated file.
type File struct {
	// Source is the template path, relative to the templates root.
	Source string `yaml:"source"`

	// Destination is the generated path, relative to the project root.
	Destination string `yaml:"destination"`

	// Executable marks a generated script.
	Executable bool `yaml:"executable"`

	// When narrows the file to specific selections. An empty condition means
	// the file is always generated.
	When Condition `yaml:"when"`
}

// Condition selects files by specification values. It is an explicit, typed
// allow-list rather than an expression language: templates must never become a
// place where logic hides.
type Condition struct {
	Deployment []string `yaml:"deployment"`
}

// matches reports whether the condition admits the given deployment.
func (c Condition) matches(deployment string) bool {
	if len(c.Deployment) == 0 {
		return true
	}
	for _, candidate := range c.Deployment {
		if candidate == deployment {
			return true
		}
	}
	return false
}

// LoadManifest reads and validates the manifest for a stack.
func LoadManifest(fsys fs.FS, stack string) (Manifest, error) {
	manifestPath := path.Join("projects", stack, ManifestFile)

	data, err := fs.ReadFile(fsys, manifestPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: reading %s: %w", ErrInvalidManifest, manifestPath, err)
	}

	var manifest Manifest
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("%w: %s: %w", ErrInvalidManifest, manifestPath, err)
	}
	if err := manifest.Validate(fsys); err != nil {
		return Manifest{}, fmt.Errorf("%s: %w", manifestPath, err)
	}
	return manifest, nil
}

// Validate checks a manifest against the template filesystem.
//
// It enforces the properties that keep generation safe and predictable: a
// supported version, real sources, relative destinations that cannot escape the
// project, and no two files claiming the same destination.
func (m Manifest) Validate(fsys fs.FS) error {
	if m.Version != ManifestVersion {
		return fmt.Errorf("%w: version %d (this build supports %d)",
			ErrUnsupportedManifestVersion, m.Version, ManifestVersion)
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("%w: manifest has no name", ErrInvalidManifest)
	}
	if len(m.Files) == 0 {
		return fmt.Errorf("%w: manifest declares no files", ErrInvalidManifest)
	}

	seen := make(map[string]string, len(m.Files))
	for _, file := range m.Files {
		destination, err := SafeDestination(file.Destination)
		if err != nil {
			return err
		}
		if other, duplicate := seen[destination]; duplicate {
			return fmt.Errorf("%w: %q and %q both generate %q",
				ErrInvalidManifest, other, file.Source, destination)
		}
		seen[destination] = file.Source

		if strings.TrimSpace(file.Source) == "" {
			return fmt.Errorf("%w: %q has no source template", ErrInvalidManifest, file.Destination)
		}
		if err := checkSource(fsys, file); err != nil {
			return err
		}
	}
	return nil
}

func checkSource(fsys fs.FS, file File) error {
	info, err := fs.Stat(fsys, file.Source)
	if err != nil {
		return fmt.Errorf("%w: missing source template %q for %q", ErrInvalidManifest, file.Source, file.Destination)
	}
	if info.IsDir() {
		return fmt.Errorf("%w: source %q is a directory", ErrInvalidManifest, file.Source)
	}
	if file.Executable && info.IsDir() {
		return fmt.Errorf("%w: %q is a directory and cannot be executable", ErrInvalidManifest, file.Destination)
	}
	return nil
}

// Select returns the files generated for a deployment, in manifest order.
func (m Manifest) Select(deployment string) []File {
	var selected []File
	for _, file := range m.Files {
		if file.When.matches(deployment) {
			selected = append(selected, file)
		}
	}
	return selected
}

// SafeDestination normalises a manifest destination and refuses anything that
// would write outside the generated project.
func SafeDestination(destination string) (string, error) {
	trimmed := strings.TrimSpace(destination)
	switch {
	case trimmed == "":
		return "", fmt.Errorf("%w: empty destination", ErrInvalidManifest)
	case path.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/"):
		return "", fmt.Errorf("%w: destination %q must be relative", ErrInvalidManifest, destination)
	case strings.Contains(trimmed, `\`):
		return "", fmt.Errorf("%w: destination %q must use forward slashes", ErrInvalidManifest, destination)
	case strings.ContainsRune(trimmed, 0):
		return "", fmt.Errorf("%w: destination %q contains a null byte", ErrInvalidManifest, destination)
	}

	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("%w: destination %q escapes the project", ErrInvalidManifest, destination)
	}
	return cleaned, nil
}
