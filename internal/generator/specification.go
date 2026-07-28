package generator

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/mnafies/foundry/internal/module"
	"github.com/mnafies/foundry/internal/schema"
)

// Stack selects what kind of project is generated.
type Stack string

// Supported stacks.
const (
	StackGoAPI Stack = "go-api"
	StackBlank Stack = "blank"
)

// Deployment selects how the project is packaged to run.
type Deployment string

// Supported deployments.
const (
	DeploymentCompose Deployment = "docker-compose"
	DeploymentNone    Deployment = "none"
)

// Provider selects the AI engineer the generated runtime prefers.
type Provider string

// Supported providers.
const (
	ProviderAuto   Provider = "auto"
	ProviderClaude Provider = "claude"
	ProviderCodex  Provider = "codex"
	ProviderGemini Provider = "gemini"
	ProviderNone   Provider = "none"
)

// Orchestrator selects the multi-agent orchestrator.
type Orchestrator string

// Supported orchestrators.
const (
	OrchestratorORCH Orchestrator = "orch"
	OrchestratorNone Orchestrator = "none"
)

// Defaults applied when a flag is omitted.
const (
	DefaultStack        = StackGoAPI
	DefaultDeployment   = DeploymentCompose
	DefaultProvider     = ProviderAuto
	DefaultOrchestrator = OrchestratorORCH

	// DefaultBranch is the branch generated repositories start on, regardless
	// of the developer's global Git configuration.
	DefaultBranch = "main"

	// DefaultDescription is used when the operator supplies none.
	DefaultDescription = "A software project operated by Foundry."
)

// Generated application defaults. They are defined here, centrally, because
// the Dockerfile, Compose file, config package and documentation must all
// agree on them.
const (
	// GoVersion is the Go version written into generated go.mod files, CI and
	// container images. It is deliberately conservative rather than whatever
	// the generating machine happens to have installed: an official
	// golang:<version> image must exist for it.
	GoVersion = "1.24"

	// DefaultPort is the port the generated API listens on.
	DefaultPort = 8080
)

// Stacks, Deployments, Providers and Orchestrators enumerate the supported
// values centrally, so the CLI help, validation and documentation cannot drift.
func Stacks() []Stack { return []Stack{StackGoAPI, StackBlank} }
func Deployments() []Deployment {
	return []Deployment{DeploymentCompose, DeploymentNone}
}
func Providers() []Provider {
	return []Provider{ProviderAuto, ProviderClaude, ProviderCodex, ProviderGemini, ProviderNone}
}
func Orchestrators() []Orchestrator {
	return []Orchestrator{OrchestratorORCH, OrchestratorNone}
}

// Specification is the complete, typed description of a project to generate.
//
// Everything the templates and phases need lives here. Nothing downstream of
// BuildSpecification reads a Cobra flag.
type Specification struct {
	SchemaVersion int            `json:"schema_version"`
	Project       ProjectSpec    `json:"project"`
	Stack         StackSpec      `json:"stack"`
	Deployment    DeploymentSpec `json:"deployment"`
	Runtime       RuntimeSpec    `json:"runtime"`
	Git           GitSpec        `json:"git"`
}

// ProjectSpec identifies the project being generated.
type ProjectSpec struct {
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Package     string    `json:"package"`
	EnvPrefix   string    `json:"environment_prefix"`
	Description string    `json:"description"`
	Directory   string    `json:"directory"`
	Module      string    `json:"module"`
	CreatedAt   time.Time `json:"created_at"`
}

// StackSpec describes the code that will be generated.
type StackSpec struct {
	Type            Stack  `json:"type"`
	Language        string `json:"language"`
	LanguageVersion string `json:"language_version"`
	Framework       string `json:"framework"`
}

// DeploymentSpec describes how the project runs.
type DeploymentSpec struct {
	Type          Deployment `json:"type"`
	ServiceName   string     `json:"service_name"`
	ContainerName string     `json:"container_name"`
	InternalPort  int        `json:"internal_port"`
	ExternalPort  int        `json:"external_port"`
}

// RuntimeSpec describes the Foundry runtime written into the project.
type RuntimeSpec struct {
	Provider     Provider     `json:"provider"`
	Orchestrator Orchestrator `json:"orchestrator"`

	// Organization reports whether the project is generated with an AI
	// organization. It is on by default: a project that manages AI engineers
	// should start with somewhere to put them.
	Organization bool `json:"organization"`

	// Orch reports whether the ORCH execution backend is wired in. Off by
	// default: generation must not require an orchestrator.
	Orch bool `json:"orch"`

	// OrchAllowUnavailable records a degraded integration rather than failing
	// when ORCH is absent.
	OrchAllowUnavailable bool `json:"orch_allow_unavailable"`
}

// GitSpec describes repository initialization.
type GitSpec struct {
	Enabled       bool   `json:"enabled"`
	DefaultBranch string `json:"default_branch"`
}

// BuildSpecification turns command options into a validated specification.
//
// This is the only place defaults are applied and the only place option values
// are parsed, so a specification is trustworthy everywhere downstream.
func BuildSpecification(opts Options) (Specification, error) {
	names, err := ParseName(opts.Name)
	if err != nil {
		return Specification{}, err
	}

	stack, err := parseStack(opts.Stack)
	if err != nil {
		return Specification{}, err
	}
	deployment, err := parseDeployment(opts.Deployment)
	if err != nil {
		return Specification{}, err
	}
	provider, err := parseProvider(opts.Provider)
	if err != nil {
		return Specification{}, err
	}
	orchestrator, err := parseOrchestrator(opts.Orchestrator)
	if err != nil {
		return Specification{}, err
	}
	if err := checkCompatibility(stack, deployment); err != nil {
		return Specification{}, err
	}
	// An ORCH integration has nothing to synchronise without an organization.
	if opts.WithOrch && opts.NoOrganization {
		return Specification{}, fmt.Errorf(
			"%w: --with-orch needs an organization to synchronize; drop --no-organization",
			ErrIncompatibleOptions)
	}

	// Git is required: the Foundry runtime anchors a project to a repository,
	// and a project without one would fail its own "runtime validate".
	if opts.NoGit {
		return Specification{}, fmt.Errorf(
			"%w: --no-git is reserved for a future release; the Foundry runtime requires a Git repository",
			ErrUnsupportedOption)
	}

	modulePath, err := resolveModule(opts.Module, stack, names)
	if err != nil {
		return Specification{}, err
	}

	destination, err := resolveDestination(opts, names)
	if err != nil {
		return Specification{}, err
	}

	description := strings.TrimSpace(opts.Description)
	if description == "" {
		description = DefaultDescription
	}

	return Specification{
		SchemaVersion: schema.Version,
		Project: ProjectSpec{
			Name:        names.Display,
			Slug:        names.Slug,
			Package:     names.Package,
			EnvPrefix:   names.EnvPrefix,
			Description: description,
			Directory:   destination,
			Module:      modulePath,
			CreatedAt:   opts.clock().Now().UTC(),
		},
		Stack:      stackSpec(stack),
		Deployment: deploymentSpec(deployment, names),
		Runtime: RuntimeSpec{
			Provider:             provider,
			Orchestrator:         orchestrator,
			Organization:         !opts.NoOrganization,
			Orch:                 opts.WithOrch,
			OrchAllowUnavailable: opts.OrchAllowUnavailable,
		},
		Git: GitSpec{Enabled: true, DefaultBranch: DefaultBranch},
	}, nil
}

func stackSpec(stack Stack) StackSpec {
	if stack == StackGoAPI {
		return StackSpec{
			Type:            StackGoAPI,
			Language:        "go",
			LanguageVersion: GoVersion,
			Framework:       "net/http",
		}
	}
	return StackSpec{Type: StackBlank}
}

func deploymentSpec(deployment Deployment, names Names) DeploymentSpec {
	spec := DeploymentSpec{Type: deployment}
	if deployment == DeploymentCompose {
		spec.ServiceName = "api"
		spec.ContainerName = names.Docker + "-api"
		spec.InternalPort = DefaultPort
		spec.ExternalPort = DefaultPort
	}
	return spec
}

// resolveModule derives a module path when none was supplied. The blank stack
// generates no Go code, so it carries no module at all.
func resolveModule(supplied string, stack Stack, names Names) (string, error) {
	supplied = strings.TrimSpace(supplied)

	if supplied == "" {
		if stack != StackGoAPI {
			return "", nil
		}
		return module.Derive(names.Slug), nil
	}
	if err := module.Validate(supplied); err != nil {
		return "", err
	}
	return supplied, nil
}

// resolveDestination turns --directory, or the project name, into an absolute
// path. The path is only computed here; its safety is checked separately, by
// the generator, against the real filesystem.
func resolveDestination(opts Options, names Names) (string, error) {
	directory := strings.TrimSpace(opts.Directory)
	if directory == "" {
		directory = names.Directory
	}

	if filepath.IsAbs(directory) {
		return filepath.Clean(directory), nil
	}

	base := opts.WorkingDir
	if base == "" {
		return "", fmt.Errorf("%w: no working directory to resolve %q against", ErrUnsafeDestination, directory)
	}
	return filepath.Clean(filepath.Join(base, directory)), nil
}

// checkCompatibility rejects option combinations that would produce an
// incoherent project.
func checkCompatibility(stack Stack, deployment Deployment) error {
	if stack == StackBlank && deployment == DeploymentCompose {
		return fmt.Errorf(
			"%w: the blank stack generates no application to containerise; use --deployment none",
			ErrIncompatibleOptions)
	}
	return nil
}

func parseStack(value string) (Stack, error) {
	if value == "" {
		return DefaultStack, nil
	}
	for _, stack := range Stacks() {
		if Stack(value) == stack {
			return stack, nil
		}
	}
	return "", fmt.Errorf("%w: %q (want %s)", ErrUnsupportedStack, value, join(Stacks()))
}

func parseDeployment(value string) (Deployment, error) {
	if value == "" {
		return DefaultDeployment, nil
	}
	for _, deployment := range Deployments() {
		if Deployment(value) == deployment {
			return deployment, nil
		}
	}
	return "", fmt.Errorf("%w: %q (want %s)", ErrUnsupportedDeployment, value, join(Deployments()))
}

func parseProvider(value string) (Provider, error) {
	if value == "" {
		return DefaultProvider, nil
	}
	for _, provider := range Providers() {
		if Provider(value) == provider {
			return provider, nil
		}
	}
	return "", fmt.Errorf("%w: %q (want %s)", ErrUnsupportedProvider, value, join(Providers()))
}

func parseOrchestrator(value string) (Orchestrator, error) {
	if value == "" {
		return DefaultOrchestrator, nil
	}
	for _, orchestrator := range Orchestrators() {
		if Orchestrator(value) == orchestrator {
			return orchestrator, nil
		}
	}
	return "", fmt.Errorf("%w: %q (want %s)", ErrUnsupportedOrchestrator, value, join(Orchestrators()))
}

// join renders a set of supported values for an error message.
func join[T ~string](values []T) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, string(value))
	}
	return strings.Join(parts, ", ")
}
