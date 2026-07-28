package resume

import (
	"strings"
	"testing"
)

// TestOrchLinesShowsInstalledAndSyncedVersionsSeparately reproduces the
// SecureLens ORCH-version regression at the rendering layer: an integration
// synchronized against 1.0.31, with 1.0.32 now installed, must show both
// values under distinct, explicit labels — never one overwriting the other.
func TestOrchLinesShowsInstalledAndSyncedVersionsSeparately(t *testing.T) {
	o := Orch{
		Initialized:      true,
		Status:           "synchronized",
		InstalledVersion: "1.0.32",
		SyncedVersion:    "1.0.31",
		Teams:            3,
		Agents:           4,
		Drift:            "in_sync",
	}

	rendered := orchLines(o)
	if !strings.Contains(rendered, "Installed ORCH version: 1.0.32") {
		t.Errorf("output missing the installed version line:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Last synchronized ORCH version: 1.0.31") {
		t.Errorf("output missing the last-synchronized version line:\n%s", rendered)
	}
}

// TestOrchMarkdownShowsInstalledAndSyncedVersionsSeparately is the Markdown
// equivalent of the above.
func TestOrchMarkdownShowsInstalledAndSyncedVersionsSeparately(t *testing.T) {
	o := Orch{
		Initialized:      true,
		Status:           "synchronized",
		InstalledVersion: "1.0.32",
		SyncedVersion:    "1.0.31",
	}

	rendered := orchMarkdown(o)
	if !strings.Contains(rendered, "Installed ORCH version: 1.0.32") {
		t.Errorf("output missing the installed version line:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Last synchronized ORCH version: 1.0.31") {
		t.Errorf("output missing the last-synchronized version line:\n%s", rendered)
	}
}

// TestOrchLinesReportsUnavailableInstalledVersionExplicitly confirms that
// when installed-version detection was not attempted or did not succeed,
// the briefing says so explicitly rather than showing an empty value that
// could be misread as "same as synchronized".
func TestOrchLinesReportsUnavailableInstalledVersionExplicitly(t *testing.T) {
	o := Orch{
		Initialized:   true,
		Status:        "synchronized",
		SyncedVersion: "1.0.31",
		// InstalledVersion deliberately left empty.
	}

	rendered := orchLines(o)
	if !strings.Contains(rendered, "Installed ORCH version: unavailable") {
		t.Errorf("output does not explicitly report unavailable installed-version detection:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Last synchronized ORCH version: 1.0.31") {
		t.Errorf("output missing the last-synchronized version line:\n%s", rendered)
	}
}

// TestOrchLinesWithoutInitializationRemainsCompatible confirms an
// uninitialized integration still renders its original, pre-existing
// message — this fix must not change behaviour for a project with no ORCH
// integration at all.
func TestOrchLinesWithoutInitializationRemainsCompatible(t *testing.T) {
	rendered := orchLines(Orch{})
	if !strings.Contains(rendered, "Not initialized") {
		t.Errorf("output = %q, want the not-initialized message unchanged", rendered)
	}
}
