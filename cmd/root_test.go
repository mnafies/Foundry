package cmd

import (
	"bytes"
	"strings"
	"testing"
)

// execute runs the CLI in-process and returns its combined output.
func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var buf bytes.Buffer
	root := NewRootCommand()
	root.SetOut(&buf)
	root.SetErr(&buf)
	root.SetArgs(args)

	err := root.Execute()
	return buf.String(), err
}

func TestVersionFlag(t *testing.T) {
	out, err := execute(t, "--version")
	if err != nil {
		t.Fatalf("--version error = %v", err)
	}
	if !strings.Contains(out, "Foundry v0.1.0-dev") {
		t.Errorf("--version output = %q", out)
	}
}

func TestVersionSubcommand(t *testing.T) {
	out, err := execute(t, "version")
	if err != nil {
		t.Fatalf("version error = %v", err)
	}
	if !strings.Contains(out, "Foundry v0.1.0-dev") {
		t.Errorf("version output = %q", out)
	}
}

func TestHelpDescribesFoundry(t *testing.T) {
	out, err := execute(t, "--help")
	if err != nil {
		t.Fatalf("--help error = %v", err)
	}
	for _, want := range []string{"AI Software Company Operating System", "doctor", "version"} {
		if !strings.Contains(out, want) {
			t.Errorf("--help output missing %q\n---\n%s", want, out)
		}
	}
}

// The doctor command inspects the real host here, so this asserts only what is
// true on every machine: it renders a report and never fails the process
// because a tool is absent. Detection itself is covered by internal/doctor.
func TestDoctorCommandRendersReportAndSucceeds(t *testing.T) {
	out, err := execute(t, "doctor")
	if err != nil {
		t.Fatalf("doctor error = %v, want nil for a normal run", err)
	}
	for _, want := range []string{"Foundry Doctor", "Environment", "AI Providers", "Passed", "Missing"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor output missing %q\n---\n%s", want, out)
		}
	}
	if strings.Contains(out, "doctor called") {
		t.Error("doctor still runs the Cobra placeholder implementation")
	}
}
