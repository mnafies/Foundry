package orgchart

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/organization"
)

var chartTime = time.Date(2026, 7, 28, 9, 0, 0, 0, time.UTC)

// snapshot builds an organization snapshot from a set of agents, without
// touching the filesystem.
func snapshot(agents ...agent.Agent) organization.Snapshot {
	return organization.Snapshot{
		Organization: organization.File{
			Organization: organization.Meta{Name: "SecureLens AI Engineering"},
			Leadership:   organization.Leadership{Founder: organization.FounderHuman},
		},
		Departments: department.Defaults(chartTime),
		Agents:      agents,
	}
}

func member(id, name, role, provider string) agent.Agent {
	a := agent.New(id, strings.ToLower(name), name, role, department.SlugEngineering,
		agent.Provider(provider), chartTime)
	return a
}

func TestEmptyOrganizationCharts(t *testing.T) {
	chart := Build(snapshot(), Options{})

	if chart.Count() != 0 || len(chart.Roots) != 0 {
		t.Errorf("empty organization produced %d nodes", chart.Count())
	}

	rendered := Render(chart)
	for _, want := range []string{"SecureLens AI Engineering", "Founder (Human)", "No engineers hired yet"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("output missing %q:\n%s", want, rendered)
		}
	}
}

func TestFlatOrganizationCharts(t *testing.T) {
	chart := Build(snapshot(
		member("agt_1", "Backend Engineer", "backend", "codex"),
		member("agt_2", "Security Reviewer", "reviewer", "claude"),
	), Options{})

	rendered := Render(chart)

	if len(chart.Roots) != 2 {
		t.Fatalf("roots = %d, want 2", len(chart.Roots))
	}
	for _, want := range []string{
		"Founder (Human)",
		"├── Backend Engineer (Codex)",
		"└── Security Reviewer (Claude Code)",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("output missing %q:\n%s", want, rendered)
		}
	}
}

func TestNestedHierarchyCharts(t *testing.T) {
	cto := member("agt_cto", "CTO", "cto", "claude")
	manager := member("agt_em", "Engineering Manager", "engineering-manager", "claude")
	manager.ReportsTo = cto.ID
	engineer := member("agt_be", "Backend Engineer", "backend", "codex")
	engineer.ReportsTo = manager.ID

	chart := Build(snapshot(cto, manager, engineer), Options{})
	rendered := Render(chart)

	if len(chart.Roots) != 1 || len(chart.Roots[0].Reports) != 1 {
		t.Fatalf("hierarchy is flat: %+v", chart.Roots)
	}
	if chart.Count() != 3 {
		t.Errorf("count = %d, want 3", chart.Count())
	}
	// The deepest agent is indented under two levels.
	if !strings.Contains(rendered, "    └── Backend Engineer (Codex)") &&
		!strings.Contains(rendered, "│   └── Backend Engineer (Codex)") {
		t.Errorf("nesting not rendered:\n%s", rendered)
	}
}

func TestChartIsDeterministic(t *testing.T) {
	agents := []agent.Agent{
		member("agt_z", "Zoe QA", "qa", "gemini"),
		member("agt_a", "Adam Backend", "backend", "codex"),
	}

	first := Render(Build(snapshot(agents...), Options{}))
	second := Render(Build(snapshot(agents[1], agents[0]), Options{}))

	if first != second {
		t.Errorf("chart depends on input order:\n%s\n---\n%s", first, second)
	}
}

func TestChartFiltersByStatus(t *testing.T) {
	active := member("agt_1", "Backend Engineer", "backend", "codex")
	inactive := member("agt_2", "Idle Engineer", "frontend", "codex")
	inactive.Status = agent.StatusInactive
	terminated := member("agt_3", "Former Engineer", "qa", "gemini")
	terminated.Status = agent.StatusTerminated

	base := snapshot(active, inactive, terminated)

	if got := Build(base, Options{}).Count(); got != 1 {
		t.Errorf("default chart holds %d agents, want only the active one", got)
	}
	if got := Build(base, Options{IncludeInactive: true}).Count(); got != 2 {
		t.Errorf("--include-inactive gave %d agents, want 2", got)
	}
	if got := Build(base, Options{IncludeInactive: true, IncludeTerminated: true}).Count(); got != 3 {
		t.Errorf("--include-terminated gave %d agents, want 3", got)
	}

	rendered := Render(Build(base, Options{IncludeInactive: true}))
	if !strings.Contains(rendered, "[inactive]") {
		t.Errorf("inactive status not shown:\n%s", rendered)
	}
}

func TestChartShowsDepartments(t *testing.T) {
	chart := Build(snapshot(member("agt_1", "Backend Engineer", "backend", "codex")), Options{ShowDepartments: true})

	if !strings.Contains(Render(chart), "Engineering") {
		t.Errorf("department not shown:\n%s", Render(chart))
	}
	if chart.Roots[0].Department != "Engineering" {
		t.Errorf("node department = %q", chart.Roots[0].Department)
	}
}

// An agent whose manager is filtered out is shown as unassigned rather than
// silently dropped.
func TestOrphansAreRepresented(t *testing.T) {
	manager := member("agt_mgr", "Engineering Manager", "engineering-manager", "claude")
	manager.Status = agent.StatusTerminated
	report := member("agt_rep", "Backend Engineer", "backend", "codex")
	report.ReportsTo = manager.ID

	chart := Build(snapshot(manager, report), Options{})

	if len(chart.Orphans) != 1 || !chart.Orphans[0].Orphaned {
		t.Fatalf("orphans = %+v", chart.Orphans)
	}
	if !strings.Contains(Render(chart), "Unassigned") {
		t.Errorf("orphan section missing:\n%s", Render(chart))
	}
}

// A cyclic hierarchy must be reported, never rendered — otherwise the chart
// would recurse forever.
func TestCycleIsReportedNotRendered(t *testing.T) {
	first := member("agt_a", "A", "backend", "codex")
	second := member("agt_b", "B", "backend", "codex")
	first.ReportsTo = second.ID
	second.ReportsTo = first.ID

	done := make(chan string, 1)
	go func() { done <- Render(Build(snapshot(first, second), Options{})) }()

	select {
	case rendered := <-done:
		if !strings.Contains(rendered, "cycle detected") {
			t.Errorf("cycle not reported:\n%s", rendered)
		}
		if !strings.Contains(rendered, "foundry org validate") {
			t.Errorf("no corrective action suggested:\n%s", rendered)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("rendering a cyclic hierarchy hung")
	}
}

func TestChartJSONIsValid(t *testing.T) {
	cto := member("agt_cto", "CTO", "cto", "claude")
	engineer := member("agt_be", "Backend Engineer", "backend", "codex")
	engineer.ReportsTo = cto.ID

	data, err := json.Marshal(Build(snapshot(cto, engineer), Options{}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded Chart
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(decoded.Roots) != 1 || len(decoded.Roots[0].Reports) != 1 {
		t.Errorf("decoded tree = %+v", decoded.Roots)
	}
	for _, decoration := range []string{"├", "└", "\033["} {
		if strings.Contains(string(data), decoration) {
			t.Errorf("JSON contains decoration %q", decoration)
		}
	}
}
