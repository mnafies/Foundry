package generator

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/id"
)

// DockerTestEnv opts a run in to the container integration test.
//
// The test builds a real image and runs a container, which takes minutes and
// needs a Docker daemon. Making that part of every "go test ./..." would tax
// every unrelated change, so it is opt-in — and skipped loudly rather than
// quietly passing when it does not run.
const DockerTestEnv = "FOUNDRY_DOCKER_TEST"

// TestGeneratedContainerBecomesHealthy proves the generated container reaches
// Docker status "healthy" and serves the health endpoint on the host.
//
// This is the test that would have caught the original defect: "docker compose
// config" passed while the container's health check depended on a tool the
// runtime image did not have to contain.
func TestGeneratedContainerBecomesHealthy(t *testing.T) {
	if os.Getenv(DockerTestEnv) != "1" {
		t.Skipf("container integration test not enabled; set %s=1 to run it", DockerTestEnv)
	}
	if !dockerRunning(t) {
		t.Skip("the Docker daemon is not available; container validation skipped, not passed")
	}

	workingDir := tempRoot(t)
	result, err := Generate(context.Background(), Options{
		Name:       "SecureLens",
		Module:     "example.com/securelens",
		WorkingDir: workingDir,
		Clock:      clock.Fixed(specTime),
		IDs:        id.Sequence(),
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	root := result.Project.Directory

	hostPort := freePort(t)
	compose := func(args ...string) (string, error) {
		return runCompose(t, root, hostPort, args...)
	}

	// Cleanup runs whatever happens: no container, network or image is left
	// behind by a failed test.
	t.Cleanup(func() {
		_, _ = compose("down", "--remove-orphans", "--volumes")
		_ = exec.Command("docker", "image", "rm", "-f", "securelens-api").Run()
	})

	if out, err := compose("build"); err != nil {
		t.Fatalf("docker compose build failed: %v\n%s", err, out)
	}
	if out, err := compose("up", "-d"); err != nil {
		t.Fatalf("docker compose up failed: %v\n%s", err, out)
	}

	status := awaitHealth(t, "securelens-api", 60*time.Second)
	if status != "healthy" {
		logs, _ := compose("logs", "--no-color", "api")
		t.Fatalf("container health = %q, want healthy\n%s", status, logs)
	}

	// The published port serves the documented payload.
	body := getHealth(t, hostPort)
	var payload struct {
		Status  string `json:"status"`
		Service string `json:"service"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("health payload is not JSON: %v (%s)", err, body)
	}
	if payload.Status != "ok" || payload.Service != "securelens" || payload.Version != "dev" {
		t.Errorf("payload = %+v, want the documented health contract", payload)
	}

	// The health check must be the service binary, not a tool that happens to
	// exist in the base image.
	inspect, err := exec.Command("docker", "inspect",
		"--format={{json .Config.Healthcheck}}", "securelens-api").Output()
	if err != nil {
		t.Fatalf("docker inspect failed: %v", err)
	}
	if !strings.Contains(string(inspect), "/usr/local/bin/securelens") {
		t.Errorf("container health check = %s, want the service binary", inspect)
	}
	for _, tool := range []string{"curl", "wget"} {
		if strings.Contains(string(inspect), tool) {
			t.Errorf("container health check depends on %q", tool)
		}
	}

	if out, err := compose("down", "--remove-orphans", "--volumes"); err != nil {
		t.Errorf("docker compose down failed: %v\n%s", err, out)
	}
}

func dockerRunning(t *testing.T) bool {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		return false
	}
	return exec.Command("docker", "info").Run() == nil
}

// runCompose invokes Docker Compose in the generated project, publishing on a
// port the test picked rather than a fixed one.
func runCompose(t *testing.T, root string, hostPort int, args ...string) (string, error) {
	t.Helper()

	cmd := exec.Command("docker", append([]string{"compose"}, args...)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "PORT="+strconv.Itoa(hostPort))

	out, err := cmd.CombinedOutput()
	return string(out), err
}

// awaitHealth polls the container's health status with a bounded deadline,
// never indefinitely.
func awaitHealth(t *testing.T, container string, timeout time.Duration) string {
	t.Helper()

	deadline := time.Now().Add(timeout)
	status := "none"

	for time.Now().Before(deadline) {
		out, err := exec.Command("docker", "inspect",
			"--format={{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}",
			container).Output()
		if err == nil {
			status = strings.TrimSpace(string(out))
			if status == "healthy" || status == "unhealthy" {
				return status
			}
		}
		time.Sleep(time.Second)
	}
	return status
}

func getHealth(t *testing.T, port int) []byte {
	t.Helper()

	client := &http.Client{Timeout: 5 * time.Second}
	url := "http://127.0.0.1:" + strconv.Itoa(port) + "/health"

	response, err := client.Get(url)
	if err != nil {
		t.Fatalf("GET %s failed: %v", url, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s returned HTTP %d, want 200", url, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	if err != nil {
		t.Fatalf("reading the health response: %v", err)
	}
	return body
}

// freePort asks the operating system for an unused port, so the test never
// collides with a service already running on the developer's machine.
func freePort(t *testing.T) int {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("finding a free port: %v", err)
	}
	defer listener.Close()

	return listener.Addr().(*net.TCPAddr).Port
}
