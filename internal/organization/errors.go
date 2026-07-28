package organization

import (
	"errors"

	"github.com/mnafies/foundry/internal/agent"
	"github.com/mnafies/foundry/internal/department"
	"github.com/mnafies/foundry/internal/role"
)

// Errors reported by the organization service. Every message tells the
// operator what to do next, not merely what went wrong.
var (
	ErrAlreadyInitialized  = errors.New("organization is already initialized")
	ErrInvalidOrganization = errors.New("invalid organization")
	ErrAgentNotFound       = errors.New("agent not found")
	ErrDuplicateSlug       = errors.New("duplicate agent slug")
	ErrProviderUnavailable = errors.New("provider is not available")
	ErrCapacityReached     = errors.New("maximum agent capacity reached")
	ErrManagerNotAllowed   = errors.New("manager relationship is not allowed")
	ErrActiveReports       = errors.New("agent has active direct reports")
	ErrUnsafePath          = errors.New("unsafe organization path")
	ErrValidationFailed    = errors.New("organization is invalid")
)

// Code returns the stable machine-readable code for an error, for JSON output.
// Unrecognised errors collapse to a generic code rather than leaking an
// implementation detail into a published schema.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNotInitialized):
		return "organization_not_initialized"
	case errors.Is(err, ErrAlreadyInitialized):
		return "organization_already_initialized"
	case errors.Is(err, role.ErrNotFound):
		return "role_not_found"
	case errors.Is(err, department.ErrNotFound):
		return "department_not_found"
	case errors.Is(err, ErrAgentNotFound):
		return "agent_not_found"
	case errors.Is(err, ErrDuplicateSlug):
		return "duplicate_agent_slug"
	case errors.Is(err, agent.ErrUnsupportedProvider):
		return "unsupported_provider"
	case errors.Is(err, ErrProviderUnavailable):
		return "provider_unavailable"
	case errors.Is(err, ErrCapacityReached):
		return "capacity_reached"
	case errors.Is(err, ErrManagerNotAllowed):
		return "manager_not_allowed"
	case errors.Is(err, agent.ErrReportingCycle):
		return "reporting_cycle"
	case errors.Is(err, ErrActiveReports):
		return "agent_has_active_reports"
	case errors.Is(err, agent.ErrInvalidTransition):
		return "invalid_lifecycle_transition"
	case errors.Is(err, ErrUnsafePath):
		return "unsafe_organization_path"
	case errors.Is(err, ErrValidationFailed):
		return "organization_invalid"
	case errors.Is(err, role.ErrInvalidCatalog),
		errors.Is(err, department.ErrInvalidDepartment),
		errors.Is(err, department.ErrCycle),
		errors.Is(err, agent.ErrInvalidAgent),
		errors.Is(err, ErrInvalidOrganization):
		return "invalid_organization_schema"
	default:
		return "organization_error"
	}
}
