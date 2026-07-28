package run

import "github.com/mnafies/foundry/internal/task"

// RepositoryChangesRequired and RepositoryChangesOptional are the two
// values Expectations.RepositoryChanges takes.
const (
	RepositoryChangesRequired = "required"
	RepositoryChangesOptional = "optional"
)

// defaultExpectations derives what a run is expected to produce from its
// task's type — never from its name or slug, so this generalizes past
// whatever project first exercised it. Types that normally modify the
// repository (features, fixes, docs, tests, infra, releases) default to
// requiring a change; types that are legitimately read-only (research,
// review) default to allowing none.
func defaultExpectations(t task.Type) Expectations {
	changes := RepositoryChangesRequired
	switch t {
	case task.TypeResearch, task.TypeReview:
		changes = RepositoryChangesOptional
	}
	return Expectations{
		RepositoryChanges:      changes,
		AcceptanceVerification: "human",
	}
}
