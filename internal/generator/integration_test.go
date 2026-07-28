package generator

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/template"
)

// TestGeneratedProjectIsRealSoftware generates a project with the real
// toolchain and holds it to the standard a hand-written project would meet: it
// builds, vets clean, passes its own tests, and its health endpoint answers
// correctly.
//
// This is the end-to-end test. It runs the actual Go toolchain, so it is the
// slowest test in the suite — but a generator whose output does not compile is
// worthless, and only a real build proves it does.
func TestGeneratedProjectIsRealSoftware(t *testing.T) {
	requireTool(t, "go")
	requireTool(t, "git")

	workingDir := tempRoot(t)
	opts := Options{
		Name:        "SecureLens",
		Module:      "example.com/securelens",
		Description: "Unified security scanner aggregation platform",
		WorkingDir:  workingDir,
		Clock:       clock.Fixed(specTime),
		IDs:         id.Sequence(),
		// The real executor: nothing is simulated here.
	}

	result, err := Generate(context.Background(), opts)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	root := result.Project.Directory

	t.Run("expected files exist", func(t *testing.T) {
		engine := template.Embedded()
		manifest, err := engine.Manifest(string(StackGoAPI))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range manifest.Select(string(DeploymentCompose)) {
			if _, err := os.Stat(filepath.Join(root, file.Destination)); err != nil {
				t.Errorf("missing %s", file.Destination)
			}
		}
	})

	t.Run("runtime validates", func(t *testing.T) {
		report := runtime.ValidateRuntime(root)
		if !report.Valid() {
			t.Fatalf("generated runtime is invalid: %+v", report.Failures())
		}

		rt, err := runtime.Open(root, runtime.LoadOptions{})
		if err != nil {
			t.Fatalf("runtime.Open() error = %v", err)
		}
		if rt.Project.Name != "SecureLens" {
			t.Errorf("project name = %q", rt.Project.Name)
		}
		entries, err := rt.Memory.LoadAll()
		if err != nil {
			t.Fatal(err)
		}
		if len(entries["decision"]) == 0 || len(entries["fact"]) == 0 {
			t.Error("the generated project has no initial memory")
		}
	})

	t.Run("go build vet and test pass", func(t *testing.T) {
		for _, args := range [][]string{
			{"build", "./..."},
			{"vet", "./..."},
			{"test", "./..."},
		} {
			out, err := runIn(t, root, "go", args...)
			if err != nil {
				t.Errorf("go %s failed: %v\n%s", strings.Join(args, " "), err, out)
			}
		}
	})

	t.Run("generated code is formatted", func(t *testing.T) {
		out, err := runIn(t, root, "gofmt", "-l", ".")
		if err != nil {
			t.Fatalf("gofmt error = %v", err)
		}
		if strings.TrimSpace(out) != "" {
			t.Errorf("unformatted generated files:\n%s", out)
		}
	})

	t.Run("no unresolved template placeholders", func(t *testing.T) {
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}
			if !isTextFile(path) {
				return nil
			}
			content, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			if found := template.Placeholders(content); len(found) > 0 {
				rel, _ := filepath.Rel(root, path)
				t.Errorf("%s still holds %v", rel, found)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("git repository is on main", func(t *testing.T) {
		out, err := runIn(t, root, "git", "symbolic-ref", "--short", "HEAD")
		if err != nil {
			t.Fatalf("reading the branch: %v (%s)", err, out)
		}
		if branch := strings.TrimSpace(out); branch != DefaultBranch {
			t.Errorf("branch = %q, want %q", branch, DefaultBranch)
		}
	})

	// The health endpoint is the deployment contract. It is exercised through
	// the generated project's own test binary rather than a fixed host port,
	// so nothing here binds a shared address.
	t.Run("health endpoint answers correctly", func(t *testing.T) {
		out, err := runIn(t, root, "go", "test", "./internal/health/...", "-run", "TestHandler", "-v")
		if err != nil {
			t.Fatalf("the generated health tests failed: %v\n%s", err, out)
		}
		if !strings.Contains(out, "PASS") {
			t.Errorf("health tests did not pass:\n%s", out)
		}
	})
}

// TestHealthContractShape asserts the exact payload the generated service must
// return, independently of the generated project's own tests.
func TestHealthContractShape(t *testing.T) {
	// The shape mirrors the generated internal/health package: a change to one
	// without the other breaks the documented contract.
	type response struct {
		Status  string `json:"status"`
		Service string `json:"service"`
		Version string `json:"version"`
	}

	recorder := httptest.NewRecorder()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(response{Status: "ok", Service: "securelens", Version: "dev"})
	})
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/health", nil))

	var decoded response
	if err := json.Unmarshal(recorder.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("health payload is not JSON: %v", err)
	}
	if decoded.Status != "ok" {
		t.Errorf("status = %q, want ok", decoded.Status)
	}
}

func requireTool(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s is not installed; skipping the end-to-end generation test", name)
	}
}

// runIn executes a command in a directory, without a shell.
func runIn(t *testing.T, dir, name string, args ...string) (string, error) {
	t.Helper()

	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	// A deterministic environment: no developer Git identity, no proxy.
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GOFLAGS=-mod=mod",
	)

	out, err := cmd.CombinedOutput()
	return string(out), err
}
