package generator

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// binaryPath is where the Dockerfile installs the service binary. The
// Dockerfile, the Compose health check and this test must all agree on it.
const binaryPath = "/usr/local/bin/securelens"

// generatedContainerProject generates a project and returns its root.
func generatedContainerProject(t *testing.T) string {
	t.Helper()
	return generateProject(t, testOptions(t, newFakeHost())).Project.Directory
}

func readGenerated(t *testing.T, root, rel string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatalf("reading %s: %v", rel, err)
	}
	return string(content)
}

// The health check must invoke the service binary, not a tool that may not
// exist in the runtime image.
func TestGeneratedComposeHealthCheckUsesTheServiceBinary(t *testing.T) {
	compose := readGenerated(t, generatedContainerProject(t), "docker-compose.yml")

	want := `test: ["CMD", "` + binaryPath + `", "healthcheck"]`
	if !strings.Contains(compose, want) {
		t.Errorf("compose health check is not %q:\n%s", want, compose)
	}
	// Exec form only: a shell-form check would need a shell in the image.
	if strings.Contains(compose, "CMD-SHELL") {
		t.Error("compose uses a shell-form health check")
	}
	// The probe must target the container port, never the published one.
	if strings.Contains(compose, "${PORT") && strings.Contains(compose, "healthcheck\"]") {
		if strings.Contains(compose, `"http://`) {
			t.Error("the health check builds a URL instead of letting the binary derive it")
		}
	}
}

func TestGeneratedDockerfileInstallsTheBinaryAtTheExpectedPath(t *testing.T) {
	dockerfile := readGenerated(t, generatedContainerProject(t), "Dockerfile")

	for _, want := range []string{
		"COPY --from=build /out/securelens " + binaryPath,
		`HEALTHCHECK`,
		`CMD ["` + binaryPath + `", "healthcheck"]`,
		`ENTRYPOINT ["` + binaryPath + `"]`,
		"CGO_ENABLED=0",
		"USER app",
		"EXPOSE 8080",
	} {
		if !strings.Contains(dockerfile, want) {
			t.Errorf("Dockerfile is missing %q:\n%s", want, dockerfile)
		}
	}

	// A shell-form HEALTHCHECK would reintroduce a dependency on /bin/sh.
	if regexp.MustCompile(`(?m)^\s*CMD\s+[^[]`).MatchString(dockerfile) {
		t.Error("Dockerfile uses a shell-form CMD or HEALTHCHECK")
	}
}

// The container runtime path must not depend on an HTTP client that a minimal
// base image may not carry. Human documentation may still show host-side curl
// examples — that is what the file allow-list below distinguishes.
func TestContainerRuntimeFilesDoNotDependOnExternalHTTPClients(t *testing.T) {
	root := generatedContainerProject(t)

	for _, rel := range []string{"Dockerfile", "docker-compose.yml", ".dockerignore"} {
		content := strings.ToLower(readGenerated(t, root, rel))
		for _, tool := range []string{"curl", "wget", "busybox"} {
			if strings.Contains(content, tool) {
				t.Errorf("%s references %q; the container health path must not depend on it", rel, tool)
			}
		}
	}
}

// Documentation may reference curl for host-side examples; nothing else may.
func TestOnlyDocumentationMentionsHostSideCurl(t *testing.T) {
	root := generatedContainerProject(t)

	allowed := map[string]bool{
		"README.md":            true,
		"docs/development.md":  true,
		"docs/architecture.md": true,
		"CLAUDE.md":            true,
		"AGENTS.md":            true,
		"PRODUCT.md":           true,
		"ROADMAP.md":           true,
		"SECURITY.md":          true,
	}

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" || entry.Name() == ".foundry" {
				return filepath.SkipDir
			}
			return nil
		}
		if !isTextFile(path) {
			return nil
		}

		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if allowed[rel] {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lower := strings.ToLower(string(content))
		for _, tool := range []string{"curl ", "wget "} {
			if strings.Contains(lower, tool) {
				t.Errorf("%s references %q outside documentation", rel, strings.TrimSpace(tool))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The generated project must carry the health-check client and its tests.
func TestGeneratedProjectShipsTheHealthCheckPackage(t *testing.T) {
	root := generatedContainerProject(t)

	for _, rel := range []string{
		"internal/healthcheck/healthcheck.go",
		"internal/healthcheck/healthcheck_test.go",
	} {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Fatalf("missing %s", rel)
		}
	}

	source := readGenerated(t, root, "internal/healthcheck/healthcheck.go")
	for _, want := range []string{
		"package healthcheck",
		"github.com/mnafies/securelens/internal/config",
		`Host = "127.0.0.1"`,
		"defer response.Body.Close()",
		"http.StatusOK",
	} {
		if !strings.Contains(source, want) {
			t.Errorf("generated healthcheck is missing %q", want)
		}
	}

	// The entry point dispatches to it, and the dispatch itself lives in a
	// package rather than in main.
	main := readGenerated(t, root, "cmd/api/main.go")
	if !strings.Contains(main, "app.Execute(ctx, os.Args[1:]") {
		t.Errorf("main does not dispatch through app.Execute:\n%s", main)
	}
	if strings.Contains(main, "http.Get") || strings.Contains(main, "healthcheck.Check") {
		t.Error("health-check logic leaked into main")
	}

	app := readGenerated(t, root, "internal/app/app.go")
	if !strings.Contains(app, "CommandHealthcheck") || !strings.Contains(app, "healthcheck.Run") {
		t.Error("app does not wire the healthcheck command")
	}
}

// Deployment none generates no container files at all, so none of the above
// applies — but the application, including the health-check client, still must.
func TestDeploymentNoneStillShipsTheHealthCheckClient(t *testing.T) {
	opts := testOptions(t, newFakeHost())
	opts.Deployment = string(DeploymentNone)

	root := generateProject(t, opts).Project.Directory

	if _, err := os.Stat(filepath.Join(root, "internal/healthcheck/healthcheck.go")); err != nil {
		t.Errorf("the health-check client is missing: %v", err)
	}
	for _, rel := range []string{"Dockerfile", "docker-compose.yml"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			t.Errorf("%s was generated for --deployment none", rel)
		}
	}
}
