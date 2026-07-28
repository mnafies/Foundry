// Package run implements controlled provider execution: preparing an
// isolated Git worktree and prompt for a task, running an AI provider CLI
// inside it under explicit human approval, and capturing the result as
// evidence — without ever merging, pushing, deploying, or marking a task
// complete on its own.
package run

import (
	"time"

	"github.com/mnafies/foundry/internal/schema"
)

// Config is .foundry/runs/config.yaml.
type Config struct {
	Version int `yaml:"version" json:"version"`

	Approval  ApprovalConfig  `yaml:"approval" json:"approval"`
	Git       GitConfig       `yaml:"git" json:"git"`
	Execution ExecutionConfig `yaml:"execution" json:"execution"`
	Context   ContextConfig   `yaml:"context" json:"context"`
	Evidence  EvidenceConfig  `yaml:"evidence" json:"evidence"`
}

// ApprovalConfig controls which lifecycle transitions require an explicit
// operator gate. All three default true: nothing here runs unattended.
type ApprovalConfig struct {
	RequireStartApproval   bool `yaml:"require_start_approval" json:"require_start_approval"`
	RequireResumeApproval  bool `yaml:"require_resume_approval" json:"require_resume_approval"`
	RequireCleanupApproval bool `yaml:"require_cleanup_approval" json:"require_cleanup_approval"`
}

// GitConfig controls worktree and branch behaviour. auto_commit, auto_push
// and auto_merge exist as explicit, permanently-false-by-default fields
// specifically so a future release cannot enable them by silently changing a
// default — flipping one is a deliberate, visible edit to a project's own
// config.yaml.
type GitConfig struct {
	RequireCleanMainWorktree bool   `yaml:"require_clean_main_worktree" json:"require_clean_main_worktree"`
	BranchPrefix             string `yaml:"branch_prefix" json:"branch_prefix"`
	WorktreeRoot             string `yaml:"worktree_root" json:"worktree_root"`
	AllowExistingBranch      bool   `yaml:"allow_existing_branch" json:"allow_existing_branch"`
	AutoCommit               bool   `yaml:"auto_commit" json:"auto_commit"`
	AutoPush                 bool   `yaml:"auto_push" json:"auto_push"`
	AutoMerge                bool   `yaml:"auto_merge" json:"auto_merge"`
}

// ExecutionConfig bounds what a provider subprocess can do and see.
type ExecutionConfig struct {
	DefaultTimeout        time.Duration `yaml:"default_timeout" json:"default_timeout"`
	StopGracePeriod       time.Duration `yaml:"stop_grace_period" json:"stop_grace_period"`
	MaximumConcurrentRuns int           `yaml:"maximum_concurrent_runs" json:"maximum_concurrent_runs"`
	AllowNetwork          bool          `yaml:"allow_network" json:"allow_network"`
	AllowShellProvider    bool          `yaml:"allow_shell_provider" json:"allow_shell_provider"`

	// CaptureEnvironmentAllowlist does NOT restrict what a provider
	// subprocess receives — the subprocess always inherits this process's
	// full environment (os.Environ()), exactly as it would if an operator
	// ran the provider CLI directly in their own shell, so a provider's own
	// authentication (an API key, a config file path, a credential helper)
	// keeps working without Foundry having to know its name.
	//
	// This list instead names which environment variable KEYS (never
	// values) may be recorded as metadata in a run's evidence — e.g. to
	// note that PATH or GOPATH were set, without ever writing what they were
	// set to. It must only ever contain safe, non-secret variable names;
	// never add a credential or token variable here; doing so would still
	// leak nothing today (only key names are ever persisted), but the
	// intent of this field is metadata, not secrets, and it must stay that
	// way for whatever reads it next.
	CaptureEnvironmentAllowlist []string `yaml:"capture_environment_allowlist" json:"capture_environment_allowlist"`

	MaximumLogBytes int64 `yaml:"maximum_log_bytes" json:"maximum_log_bytes"`
}

// ContextConfig controls what run prepare gathers into context.md.
type ContextConfig struct {
	IncludeConstitution     bool `yaml:"include_constitution" json:"include_constitution"`
	IncludeMemory           bool `yaml:"include_memory" json:"include_memory"`
	IncludeResume           bool `yaml:"include_resume" json:"include_resume"`
	IncludeTaskDependencies bool `yaml:"include_task_dependencies" json:"include_task_dependencies"`
	IncludePlan             bool `yaml:"include_plan" json:"include_plan"`
	IncludeGitDiff          bool `yaml:"include_git_diff" json:"include_git_diff"`
}

// EvidenceConfig controls what run evidence captures automatically.
type EvidenceConfig struct {
	CaptureGitStatus    bool `yaml:"capture_git_status" json:"capture_git_status"`
	CaptureGitDiffStat  bool `yaml:"capture_git_diff_stat" json:"capture_git_diff_stat"`
	CaptureTestCommands bool `yaml:"capture_test_commands" json:"capture_test_commands"`
	CaptureChangedFiles bool `yaml:"capture_changed_files" json:"capture_changed_files"`
}

// DefaultConfig is the configuration a freshly initialized project starts
// with.
func DefaultConfig() Config {
	return Config{
		Version: schema.Version,
		Approval: ApprovalConfig{
			RequireStartApproval:   true,
			RequireResumeApproval:  true,
			RequireCleanupApproval: true,
		},
		Git: GitConfig{
			RequireCleanMainWorktree: true,
			BranchPrefix:             "foundry/run",
			WorktreeRoot:             ".foundry/runs/worktrees",
			AllowExistingBranch:      false,
			AutoCommit:               false,
			AutoPush:                 false,
			AutoMerge:                false,
		},
		Execution: ExecutionConfig{
			DefaultTimeout:              30 * time.Minute,
			StopGracePeriod:             10 * time.Second,
			MaximumConcurrentRuns:       2,
			AllowNetwork:                true,
			AllowShellProvider:          false,
			CaptureEnvironmentAllowlist: []string{"PATH", "HOME", "GOPATH", "GOMODCACHE"},
			MaximumLogBytes:             10_000_000,
		},
		Context: ContextConfig{
			IncludeConstitution:     true,
			IncludeMemory:           true,
			IncludeResume:           true,
			IncludeTaskDependencies: true,
			IncludePlan:             true,
			IncludeGitDiff:          false,
		},
		Evidence: EvidenceConfig{
			CaptureGitStatus:    true,
			CaptureGitDiffStat:  true,
			CaptureTestCommands: true,
			CaptureChangedFiles: true,
		},
	}
}
