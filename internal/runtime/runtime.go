package runtime

import (
	"errors"
	"fmt"

	"github.com/mnafies/foundry/internal/clock"
	"github.com/mnafies/foundry/internal/constitution"
	"github.com/mnafies/foundry/internal/id"
	"github.com/mnafies/foundry/internal/memory"
	"github.com/mnafies/foundry/internal/project"
	"github.com/mnafies/foundry/internal/state"
	"github.com/mnafies/foundry/internal/storage"
)

// Errors describing the state of a project's runtime.
var (
	// ErrNotInitialized reports a repository with no .foundry directory.
	ErrNotInitialized = errors.New("foundry runtime is not initialized")

	// ErrAlreadyInitialized reports an existing runtime where a caller
	// demanded a fresh one.
	ErrAlreadyInitialized = errors.New("foundry runtime is already initialized")
)

// Runtime is a fully loaded, validated project runtime. Consumers such as
// status and resume take one of these and never touch the filesystem
// themselves.
type Runtime struct {
	Layout       Layout
	Paths        Resolved
	Config       Config
	Project      project.Metadata
	State        state.State
	Constitution string
	Context      string
	Memory       *memory.Store
}

// LoadOptions injects the dependencies a loaded runtime needs to write.
type LoadOptions struct {
	Clock clock.Clock
	IDs   id.Generator
}

// Initialized reports whether a runtime directory exists at root.
func Initialized(root string) (bool, error) {
	return storage.Exists(NewLayout(root).Dir)
}

// Open loads and validates the runtime rooted at root.
//
// It fails on the first document it cannot trust: a caller that wants a
// per-resource breakdown should use Validate instead.
func Open(root string, opts LoadOptions) (*Runtime, error) {
	layout := NewLayout(root)

	initialized, err := Initialized(root)
	if err != nil {
		return nil, err
	}
	if !initialized {
		return nil, fmt.Errorf("%w: run \"foundry runtime init\" in %s", ErrNotInitialized, root)
	}

	rt := &Runtime{Layout: layout}

	if err := storage.ReadYAML(layout.ConfigPath(), &rt.Config); err != nil {
		return nil, err
	}
	if err := Validate(rt.Config, layout); err != nil {
		return nil, err
	}
	if rt.Paths, err = layout.Resolve(rt.Config); err != nil {
		return nil, err
	}

	if err := storage.ReadYAML(rt.Paths.Project, &rt.Project); err != nil {
		return nil, err
	}
	if err := project.Validate(rt.Project); err != nil {
		return nil, err
	}

	if err := storage.ReadYAML(rt.Paths.State, &rt.State); err != nil {
		return nil, err
	}
	if err := state.Validate(rt.State); err != nil {
		return nil, err
	}

	if rt.Constitution, err = storage.ReadText(rt.Paths.Constitution); err != nil {
		return nil, err
	}
	if err := constitution.Validate(rt.Constitution); err != nil {
		return nil, err
	}

	// Context is a convenience document: an empty or missing one degrades the
	// briefing but must not stop Foundry from working.
	if text, err := storage.ReadText(rt.Paths.Context); err == nil {
		rt.Context = text
	}

	rt.Memory = memory.NewStore(rt.Paths.Memory, opts.Clock, opts.IDs)

	// Reading every category here turns a malformed memory file into a clear
	// failure at load time rather than a surprise mid-command.
	if _, err := rt.Memory.LoadAll(); err != nil {
		return nil, err
	}
	return rt, nil
}

// OpenFromWD loads the runtime of the repository containing the working
// directory.
func OpenFromWD(opts LoadOptions) (*Runtime, error) {
	root, err := project.DiscoverFromWD()
	if err != nil {
		return nil, err
	}
	return Open(root, opts)
}
