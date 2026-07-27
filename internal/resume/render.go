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

	section(&out, "Current Context")
	out.WriteString(orParagraph(b.Context, "No current context recorded."))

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

	out.WriteString("\n## Operational Rules\n\n")
	for _, operatingRule := range b.Rules {
		fmt.Fprintf(&out, "- %s\n", operatingRule)
	}

	out.WriteString("\n## Current Context\n\n")
	out.WriteString(orParagraph(b.Context, "No current context recorded."))

	out.WriteString("\n## Available Runtime\n\n")
	for _, provider := range b.Runtime.Providers {
		fmt.Fprintf(&out, "- %s: %s\n", provider.Name, availability(provider))
	}
	fmt.Fprintf(&out, "- %s: %s\n", orNone(b.Runtime.Orchestrator.Name), availability(b.Runtime.Orchestrator))

	out.WriteString("\n## Recommended Next Action\n\n")
	fmt.Fprintf(&out, "%s\n", b.NextStep)

	return out.String()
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

func orParagraph(text, fallback string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return fallback + "\n"
	}
	return trimmed + "\n"
}
