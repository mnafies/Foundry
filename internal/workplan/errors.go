package workplan

import "errors"

// Errors reported by the workplan package.
var (
	ErrNotFound            = errors.New("execution plan not found")
	ErrConflict            = errors.New("execution plan conflict")
	ErrUnsupportedStrategy = errors.New("unsupported planning strategy")
	ErrInvalidPlan         = errors.New("invalid execution plan")
	ErrUnsupportedFormat   = errors.New("unsupported export format")
	ErrExists              = errors.New("export target already exists")
)

// Code returns the stable machine-readable code for an error, for JSON
// output.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNotFound):
		return "plan_not_found"
	case errors.Is(err, ErrConflict):
		return "plan_conflict"
	case errors.Is(err, ErrUnsupportedStrategy):
		return "unsupported_strategy"
	case errors.Is(err, ErrInvalidPlan):
		return "invalid_plan"
	case errors.Is(err, ErrUnsupportedFormat):
		return "unsupported_format"
	case errors.Is(err, ErrExists):
		return "export_target_exists"
	default:
		return "plan_error"
	}
}
