package resume

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/status"
)

// Render turns a briefing into the requested format.
//
// All three renderings live here rather than in internal/ui because a briefing
// is an artifact: it may be written to a file and handed to another tool, so it
// must be deterministic and free of terminal styling in every format.
func Render(b Briefing, format Format) (string, error) {
	switch format {
	case FormatTerminal:
		return renderTerminal(b), nil
	case FormatMarkdown:
		return renderMarkdown(b), nil
	case FormatJSON:
		return renderJSON(b)
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedFormat, format)
	}
}

func renderJSON(b Briefing) (string, error) {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode briefing: %w", err)
	}
	return string(data) + "\n", nil
}

const rule = "--------------------------------"

func renderTerminal(b Briefing) string {
	var out strings.Builder

	out.WriteString("Foundry Resume Briefing\n")

	section(&out, "Project")
	fmt.Fprintf(&out, "%s\n", b.Project.Name)
	if b.Project.Description != "" {
		fmt.Fprintf(&out, "%s\n", b.Project.Description)
	}
	if b.Project.Repository != "" {
		fmt.Fprintf(&out, "%s\n", b.Project.Repository)
	}

	section(&out, "Current State")
	fmt.Fprintf(&out, "Lifecycle: %s\n", b.State.Lifecycle)
	fmt.Fprintf(&out, "Phase: %s\n", b.State.Phase)
	fmt.Fprintf(&out, "Milestone: %s\n", b.State.Milestone)
	fmt.Fprintf(&out, "Sprint: %d\n", b.State.Sprint)
	fmt.Fprintf(&out, "Goal: %s\n", b.State.Goal)

	section(&out, "Git")
	if !b.Git.Available {
		out.WriteString("Git is not available on this machine.\n")
	} else {
		fmt.Fprintf(&out, "Branch: %s\n", orNone(b.Git.Branch))
		fmt.Fprintf(&out, "Working Tree: %s\n", b.Git.WorkingTree())
		out.WriteString("Recent Commits:\n")
		if len(b.Git.Commits) == 0 {
			out.WriteString("- none\n")
		}
		for _, commit := range b.Git.Commits {
			fmt.Fprintf(&out, "- %s %s\n", commit.Hash, commit.Subject)
		}
	}

	bullets(&out, "Important Decisions", titles(b.Decisions))
	bullets(&out, "Known Facts", titles(b.Facts))
	bullets(&out, "Lessons", titles(b.Lessons))
	bullets(&out, "Operational Rules", b.Rules)

	section(&out, "AI Organization")
	out.WriteString(organizationLines(b.Organization))

	section(&out, "ORCH Integration")
	out.WriteString(orchLines(b.Orch))

	writeWorkTerminal(&out, b.Work)
	writeExecutionTerminal(&out, b.Execution)
	writeDeliveryTerminal(&out, b.Delivery)

	section(&out, contextSection)
	out.WriteString(orParagraph(embedContext(b.Context), "No current context recorded."))

	section(&out, "Available Runtime")
	for _, provider := range b.Runtime.Providers {
		fmt.Fprintf(&out, "%s: %s\n", provider.Name, availability(provider))
	}
	fmt.Fprintf(&out, "%s: %s\n", orNone(b.Runtime.Orchestrator.Name), availability(b.Runtime.Orchestrator))

	section(&out, "Recommended Next Action")
	fmt.Fprintf(&out, "%s\n", b.NextStep)

	return out.String()
}

func renderMarkdown(b Briefing) string {
	var out strings.Builder

	fmt.Fprintf(&out, "# Resume Briefing: %s\n\n", b.Project.Name)
	if b.Project.Description != "" {
		fmt.Fprintf(&out, "%s\n\n", b.Project.Description)
	}

	out.WriteString("## Project\n\n")
	fmt.Fprintf(&out, "- Name: %s\n", b.Project.Name)
	fmt.Fprintf(&out, "- ID: %s\n", b.Project.ID)
	if b.Project.Repository != "" {
		fmt.Fprintf(&out, "- Repository: %s\n", b.Project.Repository)
	}
	out.WriteString("\n## Current State\n\n")
	fmt.Fprintf(&out, "- Lifecycle: %s\n", b.State.Lifecycle)
	fmt.Fprintf(&out, "- Phase: %s\n", b.State.Phase)
	fmt.Fprintf(&out, "- Milestone: %s\n", b.State.Milestone)
	fmt.Fprintf(&out, "- Sprint: %d\n", b.State.Sprint)
	fmt.Fprintf(&out, "- Goal: %s\n", b.State.Goal)

	out.WriteString("\n## Git\n\n")
	if !b.Git.Available {
		out.WriteString("Git is not available on this machine.\n")
	} else {
		fmt.Fprintf(&out, "- Branch: %s\n", orNone(b.Git.Branch))
		fmt.Fprintf(&out, "- Working tree: %s\n", b.Git.WorkingTree())
		out.WriteString("- Recent commits:\n")
		for _, commit := range b.Git.Commits {
			fmt.Fprintf(&out, "  - %s %s\n", commit.Hash, commit.Subject)
		}
	}

	markdownItems(&out, "Important Decisions", b.Decisions)
	markdownItems(&out, "Known Facts", b.Facts)
	markdownItems(&out, "Lessons", b.Lessons)

	out.WriteString("\n## AI Organization\n\n")
	out.WriteString(organizationMarkdown(b.Organization))

	out.WriteString("\n## ORCH Integration\n\n")
	out.WriteString(orchMarkdown(b.Orch))

	out.WriteString(workMarkdown(b.Work))
	out.WriteString(executionMarkdown(b.Execution))
	out.WriteString(deliveryMarkdown(b.Delivery))

	out.WriteString("\n## Operational Rules\n\n")
	for _, operatingRule := range b.Rules {
		fmt.Fprintf(&out, "- %s\n", operatingRule)
	}

	fmt.Fprintf(&out, "\n## %s\n\n", contextSection)
	out.WriteString(orParagraph(embedContext(b.Context), "No current context recorded."))

	out.WriteString("\n## Available Runtime\n\n")
	for _, provider := range b.Runtime.Providers {
		fmt.Fprintf(&out, "- %s: %s\n", provider.Name, availability(provider))
	}
	fmt.Fprintf(&out, "- %s: %s\n", orNone(b.Runtime.Orchestrator.Name), availability(b.Runtime.Orchestrator))

	out.WriteString("\n## Recommended Next Action\n\n")
	fmt.Fprintf(&out, "%s\n", b.NextStep)

	return out.String()
}

// orchLines renders the execution backend for the terminal briefing.
func orchLines(o Orch) string {
	var out strings.Builder

	switch {
	case !o.Initialized:
		return "Not initialized. Run \"foundry orch init\".\n"
	case o.Detail != "":
		fmt.Fprintf(&out, "%s\n", o.Detail)
		return out.String()
	}

	fmt.Fprintf(&out, "Status: %s\n", o.Status)
	fmt.Fprintf(&out, "Installed ORCH version: %s\n", installedVersionLabel(o.InstalledVersion))
	if o.SyncedVersion != "" {
		fmt.Fprintf(&out, "Last synchronized ORCH version: %s\n", o.SyncedVersion)
	}
	fmt.Fprintf(&out, "Teams synchronized: %d\n", o.Teams)
	fmt.Fprintf(&out, "Agents synchronized: %d\n", o.Agents)
	fmt.Fprintf(&out, "Drift: %s\n", orNone(o.Drift))

	for _, mapping := range o.Mappings {
		fmt.Fprintf(&out, "- %s → %s → %s\n", mapping.Agent, mapping.Provider, mapping.Team)
	}
	return out.String()
}

// orchMarkdown renders the execution backend for the Markdown briefing.
func orchMarkdown(o Orch) string {
	var out strings.Builder

	switch {
	case !o.Initialized:
		return "Not initialized. Run `foundry orch init`.\n"
	case o.Detail != "":
		fmt.Fprintf(&out, "%s\n", o.Detail)
		return out.String()
	}

	fmt.Fprintf(&out, "- Status: %s\n", o.Status)
	fmt.Fprintf(&out, "- Installed ORCH version: %s\n", installedVersionLabel(o.InstalledVersion))
	if o.SyncedVersion != "" {
		fmt.Fprintf(&out, "- Last synchronized ORCH version: %s\n", o.SyncedVersion)
	}
	fmt.Fprintf(&out, "- Teams synchronized: %d\n", o.Teams)
	fmt.Fprintf(&out, "- Agents synchronized: %d\n", o.Agents)
	fmt.Fprintf(&out, "- Drift: %s\n", orNone(o.Drift))

	if len(o.Mappings) > 0 {
		out.WriteString("\n### Execution Mapping\n\n")
		for _, mapping := range o.Mappings {
			fmt.Fprintf(&out, "- %s → %s → %s\n", mapping.Agent, mapping.Provider, mapping.Team)
		}
	}
	return out.String()
}

// organizationLines renders the organization for the terminal briefing.
func organizationLines(org Organization) string {
	var out strings.Builder

	switch {
	case !org.Initialized:
		return "Not initialized. Run \"foundry org init\".\n"
	case org.Detail != "":
		// A briefing must not describe a team it could not read.
		fmt.Fprintf(&out, "%s\n", org.Detail)
		return out.String()
	}

	fmt.Fprintf(&out, "Organization: %s\n", org.Name)
	fmt.Fprintf(&out, "Active agents: %d\n", org.ActiveAgents)
	fmt.Fprintf(&out, "Review required: %s\n", yesNo(org.ReviewRequired))

	if len(org.Team) == 0 {
		out.WriteString("No engineers hired yet.\n")
		return out.String()
	}

	out.WriteString("Team:\n")
	for _, member := range org.Team {
		fmt.Fprintf(&out, "- %s — %s (%s)%s\n", member.Name, member.Provider, member.Role, reportsTo(member))
	}
	return out.String()
}

// organizationMarkdown renders the organization for the Markdown briefing.
func organizationMarkdown(org Organization) string {
	var out strings.Builder

	switch {
	case !org.Initialized:
		return "Not initialized. Run `foundry org init`.\n"
	case org.Detail != "":
		fmt.Fprintf(&out, "%s\n", org.Detail)
		return out.String()
	}

	fmt.Fprintf(&out, "- Organization: %s\n", org.Name)
	fmt.Fprintf(&out, "- Active agents: %d\n", org.ActiveAgents)
	fmt.Fprintf(&out, "- Review required: %s\n", yesNo(org.ReviewRequired))

	if len(org.Team) == 0 {
		out.WriteString("\nNo engineers hired yet. Run `foundry org hire <role>`.\n")
		return out.String()
	}

	out.WriteString("\n### Team\n\n")
	for _, member := range org.Team {
		fmt.Fprintf(&out, "- %s — %s (%s)%s\n", member.Name, member.Provider, member.Role, reportsTo(member))
	}
	return out.String()
}

// reportsTo renders a reporting line only when there is one worth stating.
func reportsTo(member TeamMember) string {
	if member.Manager == "" {
		return ""
	}
	return ", reporting to " + member.Manager
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func section(out *strings.Builder, title string) {
	fmt.Fprintf(out, "\n%s\n%s\n", title, rule)
}

func bullets(out *strings.Builder, title string, values []string) {
	section(out, title)
	if len(values) == 0 {
		out.WriteString("- none recorded\n")
		return
	}
	for _, value := range values {
		fmt.Fprintf(out, "- %s\n", value)
	}
}

func markdownItems(out *strings.Builder, title string, items []Item) {
	fmt.Fprintf(out, "\n## %s\n\n", title)
	if len(items) == 0 {
		out.WriteString("- none recorded\n")
		return
	}
	for _, item := range items {
		fmt.Fprintf(out, "- **%s** — %s\n", item.Title, singleLine(item.Content))
	}
}

func titles(items []Item) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Title)
	}
	return out
}

func availability(tool status.Tool) string {
	if tool.Available {
		return "available"
	}
	return "not installed"
}

func singleLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func orNone(value string) string {
	if strings.TrimSpace(value) == "" {
		return "unknown"
	}
	return value
}

// installedVersionLabel renders the currently-detected ORCH version, or an
// explicit "unavailable" — distinct from "unknown" — when detection was not
// attempted or did not succeed, so it never reads as if the synchronized
// version were repeated by omission.
func installedVersionLabel(value string) string {
	if value == "" {
		return "unavailable"
	}
	return value
}

// contextSection is the heading the renderers emit above the current context.
// The generated context document opens with the same title, so an embedded
// copy would otherwise repeat it.
const contextSection = "Current Context"

// managedOrganizationBlock delimits the section Foundry maintains inside the
// context document. The briefing renders the organization from live data in
// its own section, so the copy embedded in the context would be duplicate —
// and its HTML markers would be visible noise in terminal output.
const (
	managedBegin = "<!-- foundry:organization:begin -->"
	managedEnd   = "<!-- foundry:organization:end -->"
)

// stripManagedBlocks removes Foundry-managed sections from a context document
// before it is embedded in a briefing.
func stripManagedBlocks(text string) string {
	for {
		start := strings.Index(text, managedBegin)
		if start < 0 {
			return text
		}
		end := strings.Index(text[start:], managedEnd)
		if end < 0 {
			return text[:start]
		}
		text = text[:start] + text[start+end+len(managedEnd):]
	}
}

// embedContext prepares .foundry/context/current.md for inclusion under a
// heading the renderer has already written.
//
// It drops only a leading level-1 heading whose title matches the section
// heading; everything after it, including every other heading, is preserved
// byte for byte. The file on disk is untouched and stays a valid standalone
// document, and the JSON briefing still carries the original text.
func embedContext(text string) string {
	trimmed := strings.TrimLeft(stripManagedBlocks(text), " \t\r\n")

	line, rest, _ := strings.Cut(trimmed, "\n")
	if !isContextHeading(line) {
		return text
	}
	return strings.TrimLeft(rest, " \t\r\n")
}

// isContextHeading reports whether line is an ATX level-1 heading titled
// "Current Context". A level-2 heading, a differently titled heading, or a
// "#" without the required space is left alone.
func isContextHeading(line string) bool {
	title, found := strings.CutPrefix(strings.TrimSpace(line), "# ")
	if !found {
		return false
	}
	// Closed ATX headings ("# Current Context #") are valid Markdown too.
	title = strings.TrimSpace(strings.TrimRight(title, "#"))
	return strings.EqualFold(title, contextSection)
}

func orParagraph(text, fallback string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return fallback + "\n"
	}
	return trimmed + "\n"
}
