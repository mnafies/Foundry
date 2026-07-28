package role

import (
	"strings"
	"testing"
	"time"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/schema"
)

var catalogTime = time.Date(2026, 7, 28, 9, 0, 0, 0, time.UTC)

func TestBuiltInCatalogIsValid(t *testing.T) {
	catalog := BuiltIn()
	departments := department.Defaults(catalogTime)

	if err := Validate(catalog, departments); err != nil {
		t.Fatalf("the built-in catalog does not validate: %v", err)
	}
	if catalog.Version != schema.Version {
		t.Errorf("version = %d, want %d", catalog.Version, schema.Version)
	}

	// Every role required by the product is present.
	for _, key := range []string{
		KeyCTO, KeyArchitect, KeyEngineeringManager, KeyBackend, KeyFrontend, KeyConnector,
		KeyScanner, KeySecurity, KeyQA, KeyDevOps, KeyProduct, KeyReviewer, KeyDocumentation,
	} {
		if _, ok := catalog.Find(key); !ok {
			t.Errorf("the catalog is missing the %q role", key)
		}
	}
	if len(catalog.Roles) != 13 {
		t.Errorf("catalog holds %d roles, want 13", len(catalog.Roles))
	}
}

func TestBuiltInRolesAreWellFormed(t *testing.T) {
	departments := department.Defaults(catalogTime)
	keys := make(map[string]bool)

	for _, r := range BuiltIn().Roles {
		t.Run(r.Key, func(t *testing.T) {
			if keys[r.Key] {
				t.Fatalf("duplicate role key %q", r.Key)
			}
			keys[r.Key] = true

			if _, ok := departments.BySlug(r.Department); !ok {
				t.Errorf("department %q does not exist", r.Department)
			}
			if len(r.Responsibilities) == 0 {
				t.Error("no responsibilities defined")
			}
			if len(r.Capabilities) == 0 {
				t.Error("no capabilities defined")
			}
			if _, err := agent.ParseProvider(string(r.RecommendedProvider)); err != nil {
				t.Errorf("recommended provider %q is not supported", r.RecommendedProvider)
			}
			if r.RecommendedProvider == agent.ProviderAuto {
				t.Error("a role recommendation must be a concrete provider")
			}
			if r.Status != StatusActive {
				t.Errorf("status = %q", r.Status)
			}
		})
	}

	// Every allowed manager is itself a role, and manages agents.
	catalog := BuiltIn()
	for _, r := range catalog.Roles {
		for _, manager := range r.AllowedManagers {
			position, ok := catalog.Find(manager)
			if !ok {
				t.Errorf("%s allows unknown manager role %q", r.Key, manager)
				continue
			}
			if !position.ManagesAgents {
				t.Errorf("%s may be managed by %s, which does not manage agents", r.Key, manager)
			}
		}
	}
}

// The CTO answers to the founder, not to another agent.
func TestCTOHasNoAllowedManagers(t *testing.T) {
	cto, ok := BuiltIn().Find(KeyCTO)
	if !ok {
		t.Fatal("no CTO role")
	}
	if len(cto.AllowedManagers) != 0 {
		t.Errorf("the CTO may report to %v; it should answer to the founder", cto.AllowedManagers)
	}
	if !cto.ManagesAgents || !cto.ReviewRole {
		t.Error("the CTO neither manages nor reviews")
	}
}

func TestGetReportsAvailableRoles(t *testing.T) {
	_, err := BuiltIn().Get("wizard")

	if err == nil {
		t.Fatal("an unknown role was accepted")
	}
	if !strings.Contains(err.Error(), "backend") {
		t.Errorf("error = %v, want it to list the available roles", err)
	}
}

func TestValidateRejectsBrokenCatalogs(t *testing.T) {
	departments := department.Defaults(catalogTime)
	valid := BuiltIn()

	tests := map[string]func(Catalog) Catalog{
		"unsupported version": func(c Catalog) Catalog { c.Version = 99; return c },
		"no roles":            func(c Catalog) Catalog { c.Roles = nil; return c },
		"duplicate key": func(c Catalog) Catalog {
			c.Roles = append(c.Roles, c.Roles[0])
			return c
		},
		"unknown department": func(c Catalog) Catalog {
			c.Roles[0].Department = "atlantis"
			return c
		},
		"no responsibilities": func(c Catalog) Catalog {
			c.Roles[0].Responsibilities = nil
			return c
		},
		"unknown manager role": func(c Catalog) Catalog {
			c.Roles[0].AllowedManagers = []string{"emperor"}
			return c
		},
		"bad provider": func(c Catalog) Catalog {
			c.Roles[0].RecommendedProvider = "hal9000"
			return c
		},
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			// Copy so each case starts from a valid catalog.
			candidate := Catalog{Version: valid.Version, Roles: append([]Role(nil), valid.Roles...)}
			if err := Validate(mutate(candidate), departments); err == nil {
				t.Errorf("Validate(%s) = nil, want an error", name)
			}
		})
	}
}

func TestAllowsManager(t *testing.T) {
	backend, _ := BuiltIn().Find(KeyBackend)

	if !backend.AllowsManager(KeyCTO) || !backend.AllowsManager(KeyEngineeringManager) {
		t.Error("a backend engineer should be manageable by leadership")
	}
	if backend.AllowsManager(KeyQA) {
		t.Error("a backend engineer should not report to QA")
	}
}
