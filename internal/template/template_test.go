package template

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

// data is a minimal stand-in for the generator specification.
type data struct {
	Project struct {
		Name string
		Slug string
	}
	Deployment struct {
		Type string
	}
}

func testData() data {
	var d data
	d.Project.Name = "SecureLens"
	d.Project.Slug = "securelens"
	d.Deployment.Type = "docker-compose"
	return d
}

// testFS builds a template filesystem with one stack manifest.
func testFS(manifest string, files map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{
		"projects/test/manifest.yaml": &fstest.MapFile{Data: []byte(manifest)},
	}
	for path, content := range files {
		fsys[path] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

const validManifest = `version: 1
name: test
files:
  - source: common/readme.tmpl
    destination: README.md
  - source: common/script.tmpl
    destination: scripts/run.sh
    executable: true
  - source: common/compose.tmpl
    destination: docker-compose.yml
    when:
      deployment: [docker-compose]
`

func validFS() fstest.MapFS {
	return testFS(validManifest, map[string]string{
		"common/readme.tmpl":  "# {{.Project.Name}}\n\nslug: {{.Project.Slug}}\n",
		"common/script.tmpl":  "#!/usr/bin/env sh\nset -eu\necho {{.Project.Slug}}\n",
		"common/compose.tmpl": "services:\n  api:\n    container_name: {{.Project.Slug}}\n",
	})
}

func TestRenderProducesFilledTemplates(t *testing.T) {
	engine := New(validFS())
	manifest, err := engine.Manifest("test")
	if err != nil {
		t.Fatalf("Manifest() error = %v", err)
	}

	rendered, err := engine.Render(manifest, "docker-compose", testData())
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	if len(rendered) != 3 {
		t.Fatalf("rendered %d files, want 3", len(rendered))
	}
	readme := fileNamed(t, rendered, "README.md")
	if !strings.Contains(string(readme.Content), "# SecureLens") {
		t.Errorf("README content = %q", readme.Content)
	}
	if len(Placeholders(readme.Content)) != 0 {
		t.Errorf("rendered README still holds placeholders: %v", Placeholders(readme.Content))
	}
}

func TestRenderPreservesExecutableMetadata(t *testing.T) {
	engine := New(validFS())
	manifest, _ := engine.Manifest("test")

	rendered, err := engine.Render(manifest, "docker-compose", testData())
	if err != nil {
		t.Fatal(err)
	}

	script := fileNamed(t, rendered, "scripts/run.sh")
	if !script.Executable || script.Mode != ExecutableMode {
		t.Errorf("script = %+v, want an executable mode", script)
	}
	readme := fileNamed(t, rendered, "README.md")
	if readme.Executable || readme.Mode != FileMode {
		t.Errorf("README = %+v, want a regular file mode", readme)
	}
}

func TestRenderAppliesConditions(t *testing.T) {
	engine := New(validFS())
	manifest, _ := engine.Manifest("test")

	rendered, err := engine.Render(manifest, "none", testData())
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range rendered {
		if file.Path == "docker-compose.yml" {
			t.Error("compose file was generated for deployment none")
		}
	}
	if len(rendered) != 2 {
		t.Errorf("rendered %d files, want 2 without the compose file", len(rendered))
	}
}

func TestRenderIsDeterministic(t *testing.T) {
	engine := New(validFS())
	manifest, _ := engine.Manifest("test")

	first, err := engine.Render(manifest, "docker-compose", testData())
	if err != nil {
		t.Fatal(err)
	}
	second, err := engine.Render(manifest, "docker-compose", testData())
	if err != nil {
		t.Fatal(err)
	}

	if len(first) != len(second) {
		t.Fatalf("run lengths differ: %d and %d", len(first), len(second))
	}
	for i := range first {
		if first[i].Path != second[i].Path {
			t.Errorf("file %d: order differs (%q vs %q)", i, first[i].Path, second[i].Path)
		}
		if string(first[i].Content) != string(second[i].Content) {
			t.Errorf("file %q: content differs between runs", first[i].Path)
		}
	}
}

func TestRenderReportsMissingValues(t *testing.T) {
	fsys := testFS(`version: 1
name: test
files:
  - source: common/readme.tmpl
    destination: README.md
`, map[string]string{"common/readme.tmpl": "{{.Absent}}\n"})

	engine := New(fsys)
	manifest, _ := engine.Manifest("test")

	// A map value with missingkey=error surfaces the typo instead of writing
	// "<no value>" into a generated project.
	_, err := engine.Render(manifest, "none", map[string]string{"Present": "yes"})

	if !errors.Is(err, ErrRenderFailed) {
		t.Errorf("Render() error = %v, want ErrRenderFailed", err)
	}
}

func TestRenderReportsAMissingSourceTemplate(t *testing.T) {
	fsys := testFS(`version: 1
name: test
files:
  - source: common/absent.tmpl
    destination: README.md
`, nil)

	_, err := New(fsys).Manifest("test")

	if !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("Manifest() error = %v, want ErrInvalidManifest", err)
	}
	if !strings.Contains(err.Error(), "absent.tmpl") {
		t.Errorf("error = %v, want it to name the missing template", err)
	}
}

func TestManifestRejectsUnsupportedVersion(t *testing.T) {
	fsys := testFS(`version: 99
name: test
files:
  - source: common/readme.tmpl
    destination: README.md
`, map[string]string{"common/readme.tmpl": "x"})

	_, err := New(fsys).Manifest("test")

	if !errors.Is(err, ErrUnsupportedManifestVersion) {
		t.Errorf("Manifest() error = %v, want ErrUnsupportedManifestVersion", err)
	}
}

func TestManifestRejectsDuplicateDestinations(t *testing.T) {
	fsys := testFS(`version: 1
name: test
files:
  - source: common/a.tmpl
    destination: README.md
  - source: common/b.tmpl
    destination: ./README.md
`, map[string]string{"common/a.tmpl": "a", "common/b.tmpl": "b"})

	_, err := New(fsys).Manifest("test")

	if !errors.Is(err, ErrInvalidManifest) {
		t.Fatalf("Manifest() error = %v, want ErrInvalidManifest", err)
	}
	if !strings.Contains(err.Error(), "README.md") {
		t.Errorf("error = %v, want it to name the collision", err)
	}
}

func TestManifestRejectsUnsafeDestinations(t *testing.T) {
	unsafe := []string{"../escape.md", "/etc/passwd", "docs/../../escape.md", "", `docs\file.md`}

	for _, destination := range unsafe {
		t.Run(destination, func(t *testing.T) {
			if _, err := SafeDestination(destination); !errors.Is(err, ErrInvalidManifest) {
				t.Errorf("SafeDestination(%q) error = %v, want ErrInvalidManifest", destination, err)
			}
		})
	}

	for _, destination := range []string{"README.md", "docs/adr/0001.md", "./Makefile"} {
		if _, err := SafeDestination(destination); err != nil {
			t.Errorf("SafeDestination(%q) = %v, want nil", destination, err)
		}
	}
}

// The embedded templates ship in the binary: they must load and validate
// without a filesystem, on any machine.
func TestEmbeddedManifestsAreValid(t *testing.T) {
	engine := Embedded()

	for _, stack := range []string{"go-api", "blank"} {
		t.Run(stack, func(t *testing.T) {
			manifest, err := engine.Manifest(stack)
			if err != nil {
				t.Fatalf("Manifest(%q) error = %v", stack, err)
			}
			if manifest.Name != stack {
				t.Errorf("manifest name = %q, want %q", manifest.Name, stack)
			}
			if len(manifest.Files) == 0 {
				t.Error("manifest declares no files")
			}
		})
	}
}

func TestPlaceholdersDetectUnrenderedTemplates(t *testing.T) {
	tests := map[string]bool{
		"# {{ .Project.Name }}":                  true,
		"{{.Project.Slug}}":                      true,
		"{{- if .Stack }}":                       true,
		"service: <PROJECT_NAME>":                true,
		"// TODO_GENERATOR: replace":             true,
		"# SecureLens":                           false,
		"// TODO: implement the scanner":         false,
		"a JSON object like {\"status\":\"ok\"}": false,
	}

	for content, wantFound := range tests {
		t.Run(content, func(t *testing.T) {
			found := Placeholders([]byte(content))
			if gotFound := len(found) > 0; gotFound != wantFound {
				t.Errorf("Placeholders(%q) = %v, want found=%v", content, found, wantFound)
			}
		})
	}
}

func fileNamed(t *testing.T, files []Rendered, path string) Rendered {
	t.Helper()
	for _, file := range files {
		if file.Path == path {
			return file
		}
	}
	t.Fatalf("no rendered file named %q", path)
	return Rendered{}
}
