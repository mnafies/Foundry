package generator

import (
	"errors"

	"github.com/mnafies/foundry/internal/module"
	"github.com/mnafies/foundry/internal/template"
)

// Errors reported by the generator. Every one is actionable: the message says
// what is wrong and what to do about it, and the CLI surfaces a stable code
// for each in JSON mode.
var (
	ErrUnsupportedStack        = errors.New("unsupported stack")
	ErrUnsupportedDeployment   = errors.New("unsupported deployment")
	ErrUnsupportedProvider     = errors.New("unsupported provider")
	ErrUnsupportedOrchestrator = errors.New("unsupported orchestrator")
	ErrUnsupportedOption       = errors.New("unsupported option")
	ErrIncompatibleOptions     = errors.New("incompatible options")
	ErrUnsafeDestination       = errors.New("unsafe destination")
	ErrDestinationNotEmpty     = errors.New("destination is not empty")
	ErrGenerationFailed        = errors.New("generation failed")
	ErrValidationFailed        = errors.New("generated project failed validation")
	ErrGitFailed               = errors.New("git initialization failed")
	ErrRuntimeFailed           = errors.New("runtime initialization failed")
	ErrBackupFailed            = errors.New("backup failed")
	ErrToolMissing             = errors.New("required tool is missing")
)

// Code returns the stable machine-readable code for an error, for JSON output.
// Unrecognised errors collapse to "generation_failed" rather than leaking an
// implementation detail into a published schema.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrInvalidProjectName):
		return "invalid_project_name"
	case errors.Is(err, module.ErrInvalidModulePath):
		return "invalid_module_path"
	case errors.Is(err, template.ErrInvalidManifest):
		return "invalid_template_manifest"
	case errors.Is(err, template.ErrRenderFailed):
		return "template_render_failed"
	case errors.Is(err, ErrUnsupportedStack):
		return "unsupported_stack"
	case errors.Is(err, ErrUnsupportedDeployment):
		return "unsupported_deployment"
	case errors.Is(err, ErrUnsupportedProvider):
		return "unsupported_provider"
	case errors.Is(err, ErrUnsupportedOrchestrator):
		return "unsupported_orchestrator"
	case errors.Is(err, ErrUnsupportedOption):
		return "unsupported_option"
	case errors.Is(err, ErrIncompatibleOptions):
		return "incompatible_options"
	case errors.Is(err, ErrUnsafeDestination):
		return "unsafe_destination"
	case errors.Is(err, ErrDestinationNotEmpty):
		return "destination_not_empty"
	case errors.Is(err, ErrValidationFailed):
		return "validation_failed"
	case errors.Is(err, ErrGitFailed):
		return "git_failed"
	case errors.Is(err, ErrRuntimeFailed):
		return "runtime_failed"
	case errors.Is(err, ErrBackupFailed):
		return "backup_failed"
	case errors.Is(err, ErrToolMissing):
		return "tool_missing"
	default:
		return "generation_failed"
	}
}
