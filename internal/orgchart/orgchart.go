// Package orgchart turns a flat roster into the reporting tree an operator
// reads, and renders it.
//
// Building and rendering are separate: the tree is a typed value that JSON
// output serialises directly, and the terminal renderer only draws it.
package orgchart

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/organization"
)

// Options select what appears in a chart.
type Options struct {
	IncludeInactive   bool
	IncludeTerminated bool
	ShowDepartments   bool
}

// Node is one agent in the reporting tree.
type Node struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	Role       string `json:"role"`
	Department string `json:"department"`
	Provider   string `json:"provider"`
	Status     string `json:"status"`
	Orphaned   bool   `json:"orphaned,omitempty"`
	Reports    []Node `json:"reports,omitempty"`
}

// Chart is a whole organization chart.
type Chart struct {
	Organization string `json:"organization"`
	Founder      string `json:"founder"`

	// Roots are the agents reporting to the founder directly.
	Roots []Node `json:"roots"`

	// Orphans are agents whose manager is missing or filtered out. They are
	// shown rather than hidden: an agent nobody manages is a fact about the
	// organization, not a rendering problem.
	Orphans []Node `json:"orphans,omitempty"`

	// Cycle is set when the hierarchy is broken. A chart is never rendered
	// from a cyclic hierarchy: it would recurse forever.
	Cycle string `json:"cycle,omitempty"`
}

// Build assembles the chart from a snapshot.
func Build(snapshot organization.Snapshot, opts Options) Chart {
	chart := Chart{
		Organization: snapshot.Organization.Organization.Name,
		Founder:      snapshot.Organization.Leadership.Founder,
	}

	roster := snapshot.Roster()
	if cycle := roster.DetectCycle(); cycle != "" {
		// Report the fault instead of attempting to draw it.
		chart.Cycle = cycle
		return chart
	}

	included := make(map[string]agent.Agent)
	for _, a := range snapshot.Agents {
		if visible(a, opts) {
			included[a.ID] = a
		}
	}

	children := make(map[string][]agent.Agent, len(included))
	var roots, orphans []agent.Agent

	for _, a := range included {
		switch {
		case a.ReportsTo == "":
			roots = append(roots, a)
		case included[a.ReportsTo].ID != "":
			children[a.ReportsTo] = append(children[a.ReportsTo], a)
		default:
			// The manager exists but is filtered out, or does not exist at all.
			orphans = append(orphans, a)
		}
	}

	agent.Sort(roots)
	agent.Sort(orphans)

	// Depth is bounded by the roster size; the cycle check above guarantees it
	// terminates, and this is a second belt on the same trousers.
	var build func(a agent.Agent, depth int) Node
	build = func(a agent.Agent, depth int) Node {
		node := newNode(a, snapshot.Departments, opts)
		if depth > len(snapshot.Agents) {
			return node
		}

		reports := children[a.ID]
		agent.Sort(reports)
		for _, report := range reports {
			node.Reports = append(node.Reports, build(report, depth+1))
		}
		return node
	}

	for _, root := range roots {
		chart.Roots = append(chart.Roots, build(root, 0))
	}
	for _, orphan := range orphans {
		node := build(orphan, 0)
		node.Orphaned = true
		chart.Orphans = append(chart.Orphans, node)
	}
	return chart
}

func visible(a agent.Agent, opts Options) bool {
	switch a.Status {
	case agent.StatusActive:
		return true
	case agent.StatusTerminated:
		return opts.IncludeTerminated
	default:
		return opts.IncludeInactive
	}
}

func newNode(a agent.Agent, departments department.File, opts Options) Node {
	node := Node{
		ID:       a.ID,
		Name:     a.Name,
		Slug:     a.Slug,
		Role:     a.Role,
		Provider: string(a.Provider),
		Status:   string(a.Status),
	}
	if opts.ShowDepartments {
		node.Department = departments.Name(a.Department)
	}
	return node
}

// Count reports how many agents the chart contains.
func (c Chart) Count() int {
	var n int
	var walk func(nodes []Node)
	walk = func(nodes []Node) {
		for _, node := range nodes {
			n++
			walk(node.Reports)
		}
	}
	walk(c.Roots)
	walk(c.Orphans)
	return n
}

// Render draws the chart as an indented tree.
//
// Output is deterministic: the same organization always renders identically,
// which is what makes it safe to paste into a review or a briefing.
func Render(chart Chart) string {
	var out strings.Builder

	fmt.Fprintf(&out, "%s\n\n", chart.Organization)
	if chart.Cycle != "" {
		fmt.Fprintf(&out, "Reporting hierarchy is broken: cycle detected: %s\n", chart.Cycle)
		out.WriteString("Run \"foundry org validate\" and fix the reporting lines before charting.\n")
		return out.String()
	}

	fmt.Fprintf(&out, "Founder (%s)\n", title(chart.Founder))
	renderNodes(&out, chart.Roots, "")

	if len(chart.Orphans) > 0 {
		out.WriteString("\nUnassigned (manager missing or filtered out)\n")
		renderNodes(&out, chart.Orphans, "")
	}
	if chart.Count() == 0 {
		out.WriteString("\nNo engineers hired yet. Run \"foundry org hire <role>\".\n")
	}
	return out.String()
}

func renderNodes(out *strings.Builder, nodes []Node, prefix string) {
	for i, node := range nodes {
		last := i == len(nodes)-1

		branch, continuation := "├── ", "│   "
		if last {
			branch, continuation = "└── ", "    "
		}

		fmt.Fprintf(out, "%s%s%s\n", prefix, branch, label(node))
		renderNodes(out, node.Reports, prefix+continuation)
	}
}

func label(node Node) string {
	label := fmt.Sprintf("%s (%s)", node.Name, providerLabel(node.Provider))
	if node.Department != "" {
		label += " — " + node.Department
	}
	if node.Status != string(agent.StatusActive) {
		label += " [" + node.Status + "]"
	}
	return label
}

func providerLabel(provider string) string {
	return agent.Provider(provider).Display()
}

func title(value string) string {
	if value == "" {
		return "Human"
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

// Flatten returns every node in display order, for callers that want a list
// rather than a tree.
func Flatten(chart Chart) []Node {
	var flat []Node

	var walk func(nodes []Node)
	walk = func(nodes []Node) {
		for _, node := range nodes {
			flat = append(flat, node)
			walk(node.Reports)
		}
	}
	walk(chart.Roots)
	walk(chart.Orphans)

	sort.SliceStable(flat, func(i, j int) bool { return flat[i].Name < flat[j].Name })
	return flat
}
