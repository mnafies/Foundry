package constitution

import (
	"errors"
	"strings"
	"testing"
)

func TestDefaultCoversEveryRequiredSection(t *testing.T) {
	got := Default("Foundry")

	for _, heading := range []string{
		"# Project Constitution",
		"## Mission",
		"## Product Principles",
		"## Engineering Principles",
		"## Architecture Rules",
		"## Security Rules",
		"## Testing and Quality Gates",
		"## Git and Change Management",
		"## AI Engineer Operating Rules",
		"## Definition of Done",
	} {
		if !strings.Contains(got, heading) {
			t.Errorf("default constitution missing %q", heading)
		}
	}
	if !strings.Contains(got, "Foundry") {
		t.Error("default constitution does not name the project")
	}
}

// These rules are the point of the document; a refactor must not drop them.
func TestDefaultCarriesTheNonNegotiableRules(t *testing.T) {
	got := Default("demo")

	required := []string{
		"Understand the existing architecture before changing code",
		"Business logic must not live in CLI handlers",
		"Preserve backward compatibility",
		"Never commit secrets",
		"Validate untrusted input",
		"Tests must not depend on developer-specific tools",
		"Run formatting, tests and static analysis before declaring work complete",
		"Avoid destructive Git operations",
		"Never silently overwrite user work",
		"Document material architectural decisions",
		"Report limitations and skipped work honestly",
		"Do not mark work complete when validation fails",
	}
	for _, rule := range required {
		if !strings.Contains(got, rule) {
			t.Errorf("default constitution missing rule: %q", rule)
		}
	}
}

func TestValidateRejectsAnEmptyConstitution(t *testing.T) {
	for _, empty := range []string{"", "   ", "\n\t\n"} {
		if err := Validate(empty); !errors.Is(err, ErrEmpty) {
			t.Errorf("Validate(%q) = %v, want ErrEmpty", empty, err)
		}
	}
	if err := Validate("# Rules\n\n- Be careful.\n"); err != nil {
		t.Errorf("Validate(valid) = %v, want nil", err)
	}
}

func TestRulesExtractsBulletsAndHonoursTheLimit(t *testing.T) {
	document := `# Constitution

## Mission

- First rule
- Second rule

Some prose that is not a rule.

## Engineering

* Third rule
  - Fourth rule
-
`

	all := Rules(document, 0)
	want := []string{"First rule", "Second rule", "Third rule", "Fourth rule"}
	if len(all) != len(want) {
		t.Fatalf("Rules() = %v, want %v", all, want)
	}
	for i := range want {
		if all[i] != want[i] {
			t.Errorf("rule %d = %q, want %q", i, all[i], want[i])
		}
	}

	if limited := Rules(document, 2); len(limited) != 2 {
		t.Errorf("Rules(limit=2) returned %d rules", len(limited))
	}
	if none := Rules("no bullets here", 0); len(none) != 0 {
		t.Errorf("Rules(prose) = %v, want none", none)
	}
}
