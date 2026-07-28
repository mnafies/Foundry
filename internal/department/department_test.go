package department

import (
	"errors"
	"testing"
	"time"
)

var deptTime = time.Date(2026, 7, 28, 9, 0, 0, 0, time.UTC)

func TestDefaultHierarchyIsValid(t *testing.T) {
	file := Defaults(deptTime)

	if err := Validate(file); err != nil {
		t.Fatalf("the default hierarchy does not validate: %v", err)
	}
	if len(file.Departments) != 8 {
		t.Errorf("%d departments, want 8", len(file.Departments))
	}

	// The documented shape: Executive at the top, the shipping disciplines
	// under Engineering.
	executive, ok := file.BySlug(SlugExecutive)
	if !ok || executive.ParentID != "" {
		t.Fatalf("Executive = %+v, want a root department", executive)
	}
	for _, slug := range []string{SlugSecurity, SlugQA, SlugDevOps} {
		child, ok := file.BySlug(slug)
		if !ok {
			t.Fatalf("missing department %q", slug)
		}
		if child.ParentID != ID(SlugEngineering) {
			t.Errorf("%s reports to %q, want Engineering", slug, child.ParentID)
		}
	}
	for _, slug := range []string{SlugProduct, SlugArchitecture, SlugEngineering, SlugDocumentation} {
		child, _ := file.BySlug(slug)
		if child.ParentID != ID(SlugExecutive) {
			t.Errorf("%s reports to %q, want Executive", slug, child.ParentID)
		}
	}
}

func TestIDsAndSlugsAreUnique(t *testing.T) {
	file := Defaults(deptTime)

	ids := make(map[string]bool)
	slugs := make(map[string]bool)
	for _, d := range file.Departments {
		if ids[d.ID] {
			t.Errorf("duplicate id %q", d.ID)
		}
		if slugs[d.Slug] {
			t.Errorf("duplicate slug %q", d.Slug)
		}
		ids[d.ID] = true
		slugs[d.Slug] = true

		if d.Mission == "" || d.Name == "" {
			t.Errorf("%s is missing a name or mission", d.ID)
		}
		if !d.CreatedAt.Equal(deptTime) {
			t.Errorf("%s timestamp = %v, want the injected clock value", d.ID, d.CreatedAt)
		}
	}
}

func TestValidateDetectsBrokenHierarchies(t *testing.T) {
	tests := map[string]func(File) File{
		"unsupported version": func(f File) File { f.Version = 99; return f },
		"no departments":      func(f File) File { f.Departments = nil; return f },
		"duplicate id": func(f File) File {
			f.Departments = append(f.Departments, f.Departments[0])
			return f
		},
		"unknown parent": func(f File) File {
			f.Departments[1].ParentID = "dep_atlantis"
			return f
		},
		"self parent": func(f File) File {
			f.Departments[0].ParentID = f.Departments[0].ID
			return f
		},
		"missing timestamps": func(f File) File {
			f.Departments[0].CreatedAt = time.Time{}
			return f
		},
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			candidate := Defaults(deptTime)
			candidate.Departments = append([]Department(nil), candidate.Departments...)

			if err := Validate(mutate(candidate)); err == nil {
				t.Errorf("Validate(%s) = nil, want an error", name)
			}
		})
	}
}

// A cycle between two departments must be detected, not walked.
func TestValidateDetectsCycles(t *testing.T) {
	file := Defaults(deptTime)
	engineering := ID(SlugEngineering)
	executive := ID(SlugExecutive)

	for i, d := range file.Departments {
		if d.ID == executive {
			file.Departments[i].ParentID = engineering
		}
	}

	err := Validate(file)

	if !errors.Is(err, ErrCycle) {
		t.Errorf("error = %v, want ErrCycle", err)
	}
}

func TestNameFallsBackToSlug(t *testing.T) {
	file := Defaults(deptTime)

	if got := file.Name(SlugQA); got != "Quality Assurance" {
		t.Errorf("Name(%q) = %q", SlugQA, got)
	}
	if got := file.Name("unknown"); got != "unknown" {
		t.Errorf("Name(unknown) = %q, want the slug back", got)
	}
}
