package workplan

import (
	"fmt"
	"strings"
)

// AgentNames maps an agent ID to a display label such as "Backend Engineer".
// The workplan package never reads the organization itself for rendering; the
// caller resolves names once and passes them in, since only it knows whether
// an organization exists at all.
type AgentNames map[string]string

const rule = "--------------------------------"

// RenderTerminal renders a plan for "foundry plan create" / "foundry plan
// show".
func RenderTerminal(p Plan, goalTitle string, names AgentNames) string {
	var out strings.Builder

	out.WriteString("Foundry Execution Plan\n")

	section(&out, "Goal")
	fmt.Fprintf(&out, "%s\n", goalTitle)

	for _, wave := range p.Waves {
		section(&out, fmt.Sprintf("Wave %d", wave.Number))
		for _, t := range wave.Tasks {
			label := "Unassigned"
			if len(t.AssignedAgents) > 0 {
				labels := make([]string, 0, len(t.AssignedAgents))
				for _, a := range t.AssignedAgents {
					if name, ok := names[a]; ok {
						labels = append(labels, name)
					} else {
						labels = append(labels, a)
					}
				}
				label = strings.Join(labels, ", ")
			}
			fmt.Fprintf(&out, "%s\n  %s\n", label, t.Title)
		}
	}

	section(&out, "Summary")
	fmt.Fprintf(&out, "%d Tasks\n", p.Summary.TotalTasks)
	fmt.Fprintf(&out, "%d Waves\n", len(p.Waves))
	fmt.Fprintf(&out, "%d Assigned\n", p.Summary.Assigned+countAssignedInWaves(p))
	fmt.Fprintf(&out, "%d Unassigned\n", p.Summary.Unassigned)
	fmt.Fprintf(&out, "%d Conflicts\n", len(p.Conflicts))

	if len(p.Conflicts) > 0 {
		section(&out, "Conflicts")
		for _, c := range p.Conflicts {
			fmt.Fprintf(&out, "- %s\n", c)
		}
	}
	if len(p.Warnings) > 0 {
		section(&out, "Warnings")
		for _, w := range p.Warnings {
			fmt.Fprintf(&out, "- %s\n", w)
		}
	}

	out.WriteString("\n")
	if p.Ready() {
		out.WriteString("Plan Ready\n")
	} else {
		out.WriteString("Plan Invalid\n")
	}
	return out.String()
}

func countAssignedInWaves(p Plan) int {
	var n int
	for _, wave := range p.Waves {
		for _, t := range wave.Tasks {
			if len(t.AssignedAgents) > 0 {
				n++
			}
		}
	}
	return n
}

// RenderMarkdown renders a plan as a human execution briefing.
func RenderMarkdown(p Plan, goalTitle string, names AgentNames) string {
	var out strings.Builder

	fmt.Fprintf(&out, "# %s\n\n", p.Name)
	fmt.Fprintf(&out, "**Goal:** %s\n\n**Strategy:** %s\n\n**Status:** %s\n\n", goalTitle, p.Strategy, p.Status)

	for _, wave := range p.Waves {
		fmt.Fprintf(&out, "## Wave %d\n\n", wave.Number)
		for _, t := range wave.Tasks {
			label := "Unassigned"
			if len(t.AssignedAgents) > 0 {
				labels := make([]string, 0, len(t.AssignedAgents))
				for _, a := range t.AssignedAgents {
					if name, ok := names[a]; ok {
						labels = append(labels, name)
					} else {
						labels = append(labels, a)
					}
				}
				label = strings.Join(labels, ", ")
			}
			fmt.Fprintf(&out, "- **%s** — %s\n", t.Title, label)
		}
		out.WriteString("\n")
	}

	out.WriteString("## Summary\n\n")
	fmt.Fprintf(&out, "- Tasks: %d\n", p.Summary.TotalTasks)
	fmt.Fprintf(&out, "- Waves: %d\n", len(p.Waves))
	fmt.Fprintf(&out, "- Unassigned: %d\n", p.Summary.Unassigned)
	fmt.Fprintf(&out, "- Conflicts: %d\n", len(p.Conflicts))

	if len(p.Conflicts) > 0 {
		out.WriteString("\n## Conflicts\n\n")
		for _, c := range p.Conflicts {
			fmt.Fprintf(&out, "- %s\n", c)
		}
	}
	if len(p.Warnings) > 0 {
		out.WriteString("\n## Warnings\n\n")
		for _, w := range p.Warnings {
			fmt.Fprintf(&out, "- %s\n", w)
		}
	}
	return out.String()
}

func section(out *strings.Builder, title string) {
	fmt.Fprintf(out, "\n%s\n%s\n", title, rule)
}
