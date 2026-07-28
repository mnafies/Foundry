package agent

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var agentTime = time.Date(2026, 7, 28, 9, 0, 0, 0, time.UTC)

func testAgent(id, slug string) Agent {
	a := New(id, slug, "Backend Engineer", "backend", "engineering", ProviderCodex, agentTime)
	a.Responsibilities = []string{"Implement backend features"}
	a.Capabilities = []string{"coding"}
	return a
}

func TestProviderSemantics(t *testing.T) {
	// "auto" is an instruction, never a stored value.
	if ProviderAuto.Concrete() {
		t.Error("auto is treated as a concrete provider")
	}
	for _, p := range []Provider{ProviderClaude, ProviderCodex, ProviderGemini, ProviderShell} {
		if !p.Concrete() {
			t.Errorf("%q is not concrete", p)
		}
	}
	// Only AI providers are detected on the host.
	if ProviderShell.AI() || !ProviderClaude.AI() {
		t.Error("AI() misclassifies providers")
	}
	if ProviderClaude.Binary() != "claude" || ProviderShell.Binary() != "" {
		t.Error("Binary() does not match the doctor's detection names")
	}
	if AdapterFor(ProviderGemini) != AdapterGemini || AdapterFor(ProviderShell) != AdapterShell {
		t.Error("AdapterFor() mapping is wrong")
	}
}

func TestParseProviderAndStatus(t *testing.T) {
	for _, value := range []string{"claude", "CODEX", " gemini ", "shell", "auto"} {
		if _, err := ParseProvider(value); err != nil {
			t.Errorf("ParseProvider(%q) = %v", value, err)
		}
	}
	if _, err := ParseProvider("hal9000"); !errors.Is(err, ErrUnsupportedProvider) {
		t.Errorf("error = %v, want ErrUnsupportedProvider", err)
	}

	for _, value := range []string{"active", "INACTIVE", "suspended", "terminated"} {
		if _, err := ParseStatus(value); err != nil {
			t.Errorf("ParseStatus(%q) = %v", value, err)
		}
	}
	if _, err := ParseStatus("retired"); err == nil {
		t.Error("an unknown status was accepted")
	}
}

func TestLifecycleTransitions(t *testing.T) {
	if err := CanTransition(StatusActive, StatusSuspended); err != nil {
		t.Errorf("active → suspended = %v, want nil", err)
	}
	if err := CanTransition(StatusInactive, StatusActive); err != nil {
		t.Errorf("inactive → active = %v, want nil", err)
	}
	// Termination is terminal.
	if err := CanTransition(StatusTerminated, StatusActive); !errors.Is(err, ErrInvalidTransition) {
		t.Errorf("terminated → active = %v, want ErrInvalidTransition", err)
	}
	if err := CanTransition(StatusTerminated, StatusTerminated); err != nil {
		t.Errorf("a no-op transition was refused: %v", err)
	}
}

func TestSlugifyAndValidSlug(t *testing.T) {
	cases := map[string]string{
		"Backend Engineer":              "backend-engineer",
		"Application Security Engineer": "application-security-engineer",
		"QA Engineer 2":                 "qa-engineer-2",
		"  Trimmed  ":                   "trimmed",
	}
	for name, want := range cases {
		if got := Slugify(name); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", name, got, want)
		}
	}

	for _, valid := range []string{"backend-engineer", "qa2", "a"} {
		if !ValidSlug(valid) {
			t.Errorf("ValidSlug(%q) = false", valid)
		}
	}
	// Slugs become file names, so anything path-like is refused.
	for _, invalid := range []string{"", "-leading", "trailing-", "Upper", "with space", "../escape", "sla/sh", strings.Repeat("x", MaxSlugLen+1)} {
		if ValidSlug(invalid) {
			t.Errorf("ValidSlug(%q) = true", invalid)
		}
	}
}

func TestMergeAndRemove(t *testing.T) {
	merged := Merge([]string{"coding", "testing"}, []string{"Testing", " fuzzing ", "", "coding"})

	if strings.Join(merged, ",") != "coding,testing,fuzzing" {
		t.Errorf("Merge() = %v, want role defaults first with duplicates collapsed", merged)
	}
	if got := Remove(merged, []string{"TESTING"}); strings.Join(got, ",") != "coding,fuzzing" {
		t.Errorf("Remove() = %v", got)
	}
}

func TestValidateRejectsBrokenAgents(t *testing.T) {
	valid := testAgent("agt_1", "backend-engineer")
	if err := Validate(valid); err != nil {
		t.Fatalf("Validate(valid) = %v", err)
	}

	tests := map[string]func(Agent) Agent{
		"unsupported schema": func(a Agent) Agent { a.Version = 99; return a },
		"missing id":         func(a Agent) Agent { a.ID = ""; return a },
		"missing name":       func(a Agent) Agent { a.Name = " "; return a },
		"bad slug":           func(a Agent) Agent { a.Slug = "../escape"; return a },
		"auto provider":      func(a Agent) Agent { a.Provider = ProviderAuto; return a },
		"unknown status":     func(a Agent) Agent { a.Status = "retired"; return a },
		"self reporting":     func(a Agent) Agent { a.ReportsTo = a.ID; return a },
		"missing timestamps": func(a Agent) Agent { a.CreatedAt = time.Time{}; return a },
		"reversed times":     func(a Agent) Agent { a.UpdatedAt = a.CreatedAt.Add(-time.Hour); return a },
		"control character":  func(a Agent) Agent { a.Mission = "bad\x00mission"; return a },
		"oversize name":      func(a Agent) Agent { a.Name = strings.Repeat("x", MaxNameLen+1); return a },
		"oversize mission":   func(a Agent) Agent { a.Mission = strings.Repeat("x", MaxMissionLen+1); return a },
		"too many capabilities": func(a Agent) Agent {
			a.Capabilities = make([]string, MaxCapabilities+1)
			for i := range a.Capabilities {
				a.Capabilities[i] = "c"
			}
			return a
		},
		"oversize responsibility": func(a Agent) Agent {
			a.Responsibilities = []string{strings.Repeat("x", MaxResponsibilityLen+1)}
			return a
		},
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			if err := Validate(mutate(testAgent("agt_1", "backend-engineer"))); err == nil {
				t.Errorf("Validate(%s) = nil, want an error", name)
			}
		})
	}
}

func TestRosterAnswersHierarchyQuestions(t *testing.T) {
	cto := testAgent("agt_cto", "cto")
	cto.Role = "cto"
	manager := testAgent("agt_mgr", "manager")
	manager.ReportsTo = cto.ID
	engineer := testAgent("agt_eng", "engineer")
	engineer.ReportsTo = manager.ID
	gone := testAgent("agt_gone", "gone")
	gone.ReportsTo = manager.ID
	gone.Status = StatusTerminated

	roster := NewRoster([]Agent{cto, manager, engineer, gone})

	if roster.ActiveCount() != 3 {
		t.Errorf("ActiveCount() = %d, want 3", roster.ActiveCount())
	}
	if got := roster.DirectReports(manager.ID); len(got) != 2 {
		t.Errorf("DirectReports() = %d, want 2 including the terminated one", len(got))
	}
	if got := roster.ActiveReports(manager.ID); len(got) != 1 {
		t.Errorf("ActiveReports() = %d, want 1", len(got))
	}
	if found, ok := roster.Find("engineer"); !ok || found.ID != engineer.ID {
		t.Error("Find() does not resolve slugs")
	}
	if _, ok := roster.Find("agt_nobody"); ok {
		t.Error("Find() resolved an unknown reference")
	}

	// A terminated agent frees its slug.
	if roster.SlugTaken("gone", "") {
		t.Error("a terminated agent still holds its slug")
	}
	if !roster.SlugTaken("engineer", "") {
		t.Error("an employed agent's slug is not held")
	}
}

func TestCycleDetection(t *testing.T) {
	first := testAgent("agt_a", "a")
	second := testAgent("agt_b", "b")
	second.ReportsTo = first.ID

	roster := NewRoster([]Agent{first, second})

	if roster.DetectCycle() != "" {
		t.Error("a sound hierarchy reported a cycle")
	}
	if !roster.WouldCycle(first.ID, second.ID) {
		t.Error("closing the loop was not detected")
	}
	if roster.WouldCycle(first.ID, first.ID) != true {
		t.Error("self-reporting was not detected")
	}
	if roster.WouldCycle(first.ID, "") {
		t.Error("reporting to the founder was treated as a cycle")
	}

	// A cycle already on disk is detected rather than followed.
	first.ReportsTo = second.ID
	broken := NewRoster([]Agent{first, second})
	if cycle := broken.DetectCycle(); cycle == "" {
		t.Error("an existing cycle was not detected")
	} else if !strings.Contains(cycle, "→") {
		t.Errorf("cycle = %q, want a readable path", cycle)
	}
}

func TestSortIsDeterministic(t *testing.T) {
	active := testAgent("agt_2", "b")
	inactive := testAgent("agt_3", "c")
	inactive.Status = StatusInactive
	terminated := testAgent("agt_4", "d")
	terminated.Status = StatusTerminated

	agents := []Agent{terminated, inactive, active}
	Sort(agents)

	if agents[0].Status != StatusActive || agents[2].Status != StatusTerminated {
		t.Errorf("order = %v, want active first and terminated last", statuses(agents))
	}
}

func statuses(agents []Agent) []Status {
	out := make([]Status, 0, len(agents))
	for _, a := range agents {
		out = append(out, a.Status)
	}
	return out
}
