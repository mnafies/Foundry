package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mnafies/foundry/internal/doctor"
)

func sampleReport() doctor.Report {
	return doctor.Report{
		Sections: []doctor.Section{
			{
				Category: doctor.CategoryEnvironment,
				Results: []doctor.Result{
					{Name: "Git", Version: "git version 2.47.1", Found: true},
					{Name: "ORCH", Found: true},
				},
			},
			{
				Category: doctor.CategoryProviders,
				Results: []doctor.Result{
					{Name: "Claude Code", Version: "2.0.14", Found: true},
					{Name: "Gemini"},
				},
			},
		},
	}
}

func render(report doctor.Report) string {
	var buf bytes.Buffer
	NewPrinter(&buf).Doctor(report)
	return buf.String()
}

func TestDoctorOutputContainsEveryRequiredElement(t *testing.T) {
	out := render(sampleReport())

	want := []string{
		"Foundry Doctor",        // title
		"Environment",           // environment section
		"AI Providers",          // provider section
		"Git",                   // one row per checker
		"git version 2.47.1",    // version when available
		"unknown",               // installed but silent
		"Gemini",                //
		"missing",               // missing indicator
		symbolOK, symbolMissing, // visual indicators
		"3 Passed", "1 Missing", // counts
		"Environment Ready", // readiness
	}

	for _, fragment := range want {
		if !strings.Contains(out, fragment) {
			t.Errorf("output missing %q\n---\n%s", fragment, out)
		}
	}
}

func TestDoctorOutputReportsBlockers(t *testing.T) {
	report := sampleReport()
	report.Blockers = []string{"Go is required but was not found"}

	out := render(report)

	if !strings.Contains(out, "Environment Not Ready") {
		t.Errorf("output missing the not-ready status\n---\n%s", out)
	}
	if !strings.Contains(out, "Go is required but was not found") {
		t.Errorf("output missing the blocker explanation\n---\n%s", out)
	}
}

// Writing to a non-terminal must produce plain text an operator can pipe.
func TestNonTerminalOutputHasNoAnsiCodes(t *testing.T) {
	if strings.Contains(render(sampleReport()), "\033[") {
		t.Error("output contains ANSI escapes when writing to a buffer")
	}
}
