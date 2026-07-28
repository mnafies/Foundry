package template

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"text/template"
)

// templates holds every project template shipped inside the Foundry binary.
// The all: prefix is required so dotfile templates (.gitignore, .env) are
// embedded rather than skipped.
//
//go:embed all:templates
var templates embed.FS

// File permissions for generated content. Nothing generated is group- or
// world-writable.
const (
	FileMode       fs.FileMode = 0o644
	ExecutableMode fs.FileMode = 0o755
	DirMode        fs.FileMode = 0o755
)

// Rendered is one generated file, held in memory until the generator decides
// where — and whether — to write it.
type Rendered struct {
	Path       string      `json:"path"`
	Executable bool        `json:"executable"`
	Content    []byte      `json:"-"`
	Mode       fs.FileMode `json:"-"`
}

// Engine renders a manifest against a template filesystem.
type Engine struct {
	fsys fs.FS
}

// New returns an Engine over a template filesystem. Tests use it with an
// fstest.MapFS; production uses Embedded.
func New(fsys fs.FS) *Engine { return &Engine{fsys: fsys} }

// Embedded returns the Engine over Foundry's built-in templates.
func Embedded() *Engine {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		// Unreachable: the directory is embedded at build time.
		panic("template: embedded templates are unavailable: " + err.Error())
	}
	return &Engine{fsys: sub}
}

// FS exposes the template filesystem, for manifest loading and tests.
func (e *Engine) FS() fs.FS { return e.fsys }

// Manifest loads the manifest for a stack.
func (e *Engine) Manifest(stack string) (Manifest, error) {
	return LoadManifest(e.fsys, stack)
}

// Render renders every file a manifest selects for the deployment.
//
// Rendering is deterministic: the same manifest and data always produce the
// same bytes in the same order. Nothing is written to disk here.
func (e *Engine) Render(manifest Manifest, deployment string, data any) ([]Rendered, error) {
	selected := manifest.Select(deployment)
	rendered := make([]Rendered, 0, len(selected))

	for _, file := range selected {
		destination, err := SafeDestination(file.Destination)
		if err != nil {
			return nil, err
		}

		content, err := e.renderFile(file.Source, data)
		if err != nil {
			return nil, err
		}

		mode := FileMode
		if file.Executable {
			mode = ExecutableMode
		}
		rendered = append(rendered, Rendered{
			Path:       destination,
			Executable: file.Executable,
			Content:    content,
			Mode:       mode,
		})
	}

	sort.SliceStable(rendered, func(i, j int) bool { return rendered[i].Path < rendered[j].Path })
	return rendered, nil
}

// renderFile executes one template.
//
// The template is parsed with no function map at all — templates can read the
// data model and nothing else — and with missingkey=error so a typo in a
// template surfaces as a failed generation rather than an "<no value>" in a
// generated file.
func (e *Engine) renderFile(source string, data any) ([]byte, error) {
	raw, err := fs.ReadFile(e.fsys, source)
	if err != nil {
		return nil, fmt.Errorf("%w: reading %s: %w", ErrRenderFailed, source, err)
	}

	parsed, err := template.New(source).Option("missingkey=error").Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: parsing %s: %w", ErrRenderFailed, source, err)
	}

	var out bytes.Buffer
	if err := parsed.Execute(&out, data); err != nil {
		return nil, fmt.Errorf("%w: executing %s: %w", ErrRenderFailed, source, err)
	}
	return out.Bytes(), nil
}
