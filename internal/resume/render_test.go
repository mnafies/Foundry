package resume

import (
	"strings"
	"testing"
)

// The generated context document opens with the same title the renderers emit.
const generatedContext = `# Current Context

## Current Objective

Build the Foundry project runtime.

## Blockers

None.
`

func TestEmbedContextDropsOnlyTheRedundantHeading(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "expected level-1 heading is removed",
			in:   generatedContext,
			want: "## Current Objective\n\nBuild the Foundry project runtime.\n\n## Blockers\n\nNone.\n",
		},
		{
			name: "leading whitespace before the heading is tolerated",
			in:   "\n\n   \n" + generatedContext,
			want: "## Current Objective\n\nBuild the Foundry project runtime.\n\n## Blockers\n\nNone.\n",
		},
		{
			name: "closed ATX heading is removed",
			in:   "# Current Context #\n\n## Blockers\n\nNone.\n",
			want: "## Blockers\n\nNone.\n",
		},
		{
			name: "heading matching is case-insensitive",
			in:   "# CURRENT CONTEXT\n\nSprint work.\n",
			want: "Sprint work.\n",
		},
		{
			name: "document without the heading is untouched",
			in:   "## Current Objective\n\nShip the runtime.\n",
			want: "## Current Objective\n\nShip the runtime.\n",
		},
		{
			name: "differently titled level-1 heading is kept",
			in:   "# Sprint Notes\n\nShip the runtime.\n",
			want: "# Sprint Notes\n\nShip the runtime.\n",
		},
		{
			name: "level-2 heading with the same title is kept",
			in:   "## Current Context\n\nShip the runtime.\n",
			want: "## Current Context\n\nShip the runtime.\n",
		},
		{
			name: "heading later in the document is kept",
			in:   "Some preamble.\n\n# Current Context\n\nShip the runtime.\n",
			want: "Some preamble.\n\n# Current Context\n\nShip the runtime.\n",
		},
		{
			name: "hash without a space is not a heading",
			in:   "#Current Context\n\nShip the runtime.\n",
			want: "#Current Context\n\nShip the runtime.\n",
		},
		{
			name: "empty context stays empty",
			in:   "",
			want: "",
		},
		{
			name: "heading-only document collapses to nothing",
			in:   "# Current Context\n",
			want: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := embedContext(test.in); got != test.want {
				t.Errorf("embedContext()\n got: %q\nwant: %q", got, test.want)
			}
		})
	}
}

func TestMarkdownContextSectionIsNotDuplicated(t *testing.T) {
	out := renderMarkdown(Briefing{Context: generatedContext})

	if got := strings.Count(out, "# Current Context"); got != 1 {
		t.Errorf("output contains %d \"Current Context\" headings, want exactly 1:\n%s", got, out)
	}
	if !strings.Contains(out, "## Current Context\n\n## Current Objective") {
		t.Errorf("context body does not follow the section heading directly:\n%s", out)
	}
	// Everything below the dropped heading survives.
	for _, fragment := range []string{"## Current Objective", "Build the Foundry project runtime.", "## Blockers", "None."} {
		if !strings.Contains(out, fragment) {
			t.Errorf("markdown output lost context content %q", fragment)
		}
	}
}

func TestTerminalContextSectionIsNotDuplicated(t *testing.T) {
	out := renderTerminal(Briefing{Context: generatedContext})

	if got := strings.Count(out, "Current Context"); got != 1 {
		t.Errorf("output mentions \"Current Context\" %d times, want exactly 1:\n%s", got, out)
	}
	for _, fragment := range []string{"## Current Objective", "## Blockers", "None."} {
		if !strings.Contains(out, fragment) {
			t.Errorf("terminal output lost context content %q", fragment)
		}
	}
}

// The stored value is the operator's document; only the rendering adapts.
func TestBriefingContextValueIsUnchanged(t *testing.T) {
	briefing := Briefing{Context: generatedContext}

	if _, err := Render(briefing, FormatMarkdown); err != nil {
		t.Fatal(err)
	}
	if briefing.Context != generatedContext {
		t.Errorf("rendering mutated Briefing.Context:\n got: %q\nwant: %q", briefing.Context, generatedContext)
	}

	out, err := Render(briefing, FormatJSON)
	if err != nil {
		t.Fatal(err)
	}
	// JSON carries the original document, heading included.
	if !strings.Contains(out, `# Current Context\n\n## Current Objective`) {
		t.Errorf("JSON briefing does not carry the original context value:\n%s", out)
	}
}

func TestEmptyContextStillRendersAFallback(t *testing.T) {
	for _, out := range []string{
		renderMarkdown(Briefing{Context: "   \n"}),
		renderTerminal(Briefing{Context: ""}),
	} {
		if !strings.Contains(out, "No current context recorded.") {
			t.Errorf("missing the empty-context fallback:\n%s", out)
		}
	}
}
