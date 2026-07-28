package cmd

import (
	"strings"
	"testing"
)

func TestRunCommandHierarchyIsWired(t *testing.T) {
	out, err := execute(t, "run", "--help")
	if err != nil {
		t.Fatalf("run --help error = %v", err)
	}
	for _, sub := range []string{
		"prepare", "start", "status", "list", "show", "logs",
		"stop", "resume", "evidence", "validate", "cleanup",
	} {
		if !strings.Contains(out, sub) {
			t.Errorf("run --help missing subcommand %q:\n%s", sub, out)
		}
	}
}

func TestRunLogsAcceptsStderrShorthand(t *testing.T) {
	out, err := execute(t, "run", "logs", "--help")
	if err != nil {
		t.Fatalf("run logs --help error = %v", err)
	}
	if !strings.Contains(out, "--stderr") {
		t.Errorf("run logs --help missing --stderr shorthand:\n%s", out)
	}
	if !strings.Contains(out, "--stream") {
		t.Errorf("run logs --help missing --stream (must still be supported):\n%s", out)
	}
}
