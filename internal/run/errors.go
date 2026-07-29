package run

import "errors"

// Errors reported by the run service.
var (
	ErrNotInitialized            = errors.New("run store not initialized")
	ErrNotFound                  = errors.New("run not found")
	ErrTaskNotExecutable         = errors.New("task not executable")
	ErrDependenciesIncomplete    = errors.New("task dependencies incomplete")
	ErrTaskHasActiveRun          = errors.New("task already has active run")
	ErrApprovalRequired          = errors.New("run approval required")
	ErrStale                     = errors.New("run stale")
	ErrProviderUnavailable       = errors.New("provider unavailable")
	ErrNonInteractiveUnsupported = errors.New("provider non-interactive mode unsupported")
	ErrWorktreeCreationFailed    = errors.New("worktree creation failed")
	ErrUnsafeWorktreePath        = errors.New("unsafe worktree path")
	ErrAlreadyActive             = errors.New("run already active")
	ErrNotActive                 = errors.New("run not active")
	ErrCannotResume              = errors.New("run cannot resume")
	ErrCleanupUnsafe             = errors.New("run cleanup unsafe")
	ErrUnmergedBranch            = errors.New("unmerged run branch")
	ErrExecutionTimeout          = errors.New("execution timeout")
	ErrExecutionStopped          = errors.New("execution stopped")
	ErrProcessStateUnknown       = errors.New("process state unknown")
	ErrInvalidRun                = errors.New("run store invalid")
	ErrInvalidTransition         = errors.New("invalid run lifecycle transition")
	ErrConcurrencyLimit          = errors.New("maximum concurrent runs reached")
	ErrLocked                    = errors.New("run operation is locked")
	ErrUnsafePermissionMode      = errors.New("provider cannot guarantee bounded non-interactive permissions")
)

// Code returns the stable machine-readable code for an error, for JSON
// output.
func Code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrNotInitialized):
		return "run_store_not_initialized"
	case errors.Is(err, ErrNotFound):
		return "run_not_found"
	case errors.Is(err, ErrTaskNotExecutable):
		return "task_not_executable"
	case errors.Is(err, ErrDependenciesIncomplete):
		return "dependencies_incomplete"
	case errors.Is(err, ErrTaskHasActiveRun):
		return "task_has_active_run"
	case errors.Is(err, ErrApprovalRequired):
		return "approval_required"
	case errors.Is(err, ErrStale):
		return "run_stale"
	case errors.Is(err, ErrProviderUnavailable):
		return "provider_unavailable"
	case errors.Is(err, ErrNonInteractiveUnsupported):
		return "non_interactive_unsupported"
	case errors.Is(err, ErrWorktreeCreationFailed):
		return "worktree_creation_failed"
	case errors.Is(err, ErrUnsafeWorktreePath):
		return "unsafe_worktree_path"
	case errors.Is(err, ErrAlreadyActive):
		return "run_already_active"
	case errors.Is(err, ErrNotActive):
		return "run_not_active"
	case errors.Is(err, ErrCannotResume):
		return "run_cannot_resume"
	case errors.Is(err, ErrCleanupUnsafe):
		return "run_cleanup_unsafe"
	case errors.Is(err, ErrUnmergedBranch):
		return "unmerged_run_branch"
	case errors.Is(err, ErrExecutionTimeout):
		return "execution_timeout"
	case errors.Is(err, ErrExecutionStopped):
		return "execution_stopped"
	case errors.Is(err, ErrProcessStateUnknown):
		return "process_state_unknown"
	case errors.Is(err, ErrInvalidRun):
		return "run_store_invalid"
	case errors.Is(err, ErrInvalidTransition):
		return "invalid_run_transition"
	case errors.Is(err, ErrConcurrencyLimit):
		return "concurrency_limit_reached"
	case errors.Is(err, ErrLocked):
		return "run_locked"
	case errors.Is(err, ErrUnsafePermissionMode):
		return "unsafe_permission_mode"
	default:
		return "run_error"
	}
}
