package run

import "testing"

func TestDetectInteractionRequiredFindsTheRealSecureLensOutput(t *testing.T) {
	stdout := "Not logged in · Please run /login\nI need permission to write to PRODUCT.md — please approve the Write tool call so I can update it.\n"
	signal := detectInteractionRequired("claude", stdout, "")
	if !signal.Detected {
		t.Fatal("expected the real observed Claude output to be detected as an interaction request")
	}
	if signal.Reason == "" {
		t.Error("Reason is empty")
	}
}

func TestDetectInteractionRequiredIgnoresUnrelatedPermissionWording(t *testing.T) {
	cases := []string{
		"Updated file permissions to 644 on scripts/deploy.sh",
		"Fixed a bug where permissions were not checked before deletion",
		"All tests passed with default permissions configuration",
		"Refactored the PermissionsController class",
	}
	for _, stdout := range cases {
		signal := detectInteractionRequired("claude", stdout, "")
		if signal.Detected {
			t.Errorf("false positive on unrelated permission wording: %q -> %+v", stdout, signal)
		}
	}
}

func TestDetectInteractionRequiredUnknownProviderNeverFlagged(t *testing.T) {
	// A provider with no registered classifier must never be flagged,
	// however suspicious its output looks — a missed signal is caught by
	// the no-changes check regardless; a false one is disruptive.
	signal := detectInteractionRequired("codex", "I need permission to write this file", "")
	if signal.Detected {
		t.Error("an unregistered provider's output must never be classified")
	}
}

func TestDetectInteractionRequiredEmptyOutputNotFlagged(t *testing.T) {
	signal := detectInteractionRequired("claude", "", "")
	if signal.Detected {
		t.Error("empty output must never be classified as an interaction request")
	}
}

func TestDetectInteractionRequiredIsCaseInsensitive(t *testing.T) {
	signal := detectInteractionRequired("claude", "PLEASE APPROVE this change before I continue.", "")
	if !signal.Detected {
		t.Error("classifier should match case-insensitively")
	}
}

func TestDetectInteractionRequiredChecksStderrToo(t *testing.T) {
	signal := detectInteractionRequired("claude", "", "permission denied while writing config.json")
	if !signal.Detected {
		t.Error("classifier should also inspect stderr")
	}
}
