package run

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubprocessInheritsParentEnvironment(t *testing.T) {
	t.Setenv("FOUNDRY_TEST_HARMLESS_VAR", "harmless-value-123")

	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	if !containsEnv(fake.LastSpec.Env, "FOUNDRY_TEST_HARMLESS_VAR", "harmless-value-123") {
		t.Errorf("subprocess env = %v, want it to include FOUNDRY_TEST_HARMLESS_VAR", fake.LastSpec.Env)
	}
}

func TestCaptureAllowlistDoesNotRestrictSubprocessEnvironment(t *testing.T) {
	// A variable that is NOT on the (default, small) capture allowlist must
	// still reach the subprocess: the allowlist only bounds evidence
	// metadata, never what the process itself receives.
	t.Setenv("FOUNDRY_TEST_NOT_ALLOWLISTED", "still-present")

	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	cfg, err := svc.Repository().Ensure()
	if err != nil {
		t.Fatal(err)
	}
	if containsString(cfg.Execution.CaptureEnvironmentAllowlist, "FOUNDRY_TEST_NOT_ALLOWLISTED") {
		t.Fatal("test setup error: variable unexpectedly already allowlisted")
	}

	if _, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	if !containsEnv(fake.LastSpec.Env, "FOUNDRY_TEST_NOT_ALLOWLISTED", "still-present") {
		t.Errorf("subprocess env = %v, want it to include the non-allowlisted variable too", fake.LastSpec.Env)
	}
}

func TestSecretEnvironmentValuesAreNeverPersisted(t *testing.T) {
	const secret = "sk-super-secret-token-value-should-never-appear-anywhere"
	t.Setenv("FOUNDRY_TEST_SECRET", secret)

	root := testProject(t)
	fake := newFakeShellRunner()
	fake.Stdout = "provider output, nothing secret\n"
	fake.Stderr = "provider stderr\n"
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	started, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	// The subprocess must still have received it (this is not a claim that
	// the secret was withheld from the provider — only that Foundry's own
	// records never capture it).
	if !containsEnv(fake.LastSpec.Env, "FOUNDRY_TEST_SECRET", secret) {
		t.Fatal("test setup error: fake did not receive the secret env var")
	}

	if _, err := svc.Evidence(context.Background(), prepared.ID, EvidenceOptions{}); err != nil {
		t.Fatalf("Evidence() error = %v", err)
	}

	dir, err := svc.Repository().RunDir(prepared.ID)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{RunFile, ResultFile, EvidenceFile, EventsFile, StdoutFile, StderrFile} {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatal(err)
		}
		if strings.Contains(string(data), secret) {
			t.Errorf("%s contains the secret env value — it must never be persisted", name)
		}
	}

	_ = started
}

func containsEnv(env []string, key, value string) bool {
	want := key + "=" + value
	for _, e := range env {
		if e == want {
			return true
		}
	}
	return false
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
