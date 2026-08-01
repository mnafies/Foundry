package delivery

import "github.com/mnafies/foundry/internal/schema"

// Config is .foundry/deliveries/config.yaml.
type Config struct {
	Version int `yaml:"version" json:"version"`

	Approval     ApprovalConfig     `yaml:"approval" json:"approval"`
	Review       ReviewConfig       `yaml:"review" json:"review"`
	Integration  IntegrationConfig  `yaml:"integration" json:"integration"`
	Verification VerificationConfig `yaml:"verification" json:"verification"`
	Completion   CompletionConfig   `yaml:"completion" json:"completion"`
	Cleanup      CleanupConfig      `yaml:"cleanup" json:"cleanup"`
}

// ApprovalConfig gates every state-changing delivery command behind an
// explicit flag. All default true: nothing here runs unattended.
type ApprovalConfig struct {
	RequireSubmitApproval      bool `yaml:"require_submit_approval" json:"require_submit_approval"`
	RequireReviewApproval      bool `yaml:"require_review_approval" json:"require_review_approval"`
	RequireIntegrationApproval bool `yaml:"require_integration_approval" json:"require_integration_approval"`
	RequireCompletionApproval  bool `yaml:"require_completion_approval" json:"require_completion_approval"`
	RequireCleanupApproval     bool `yaml:"require_cleanup_approval" json:"require_cleanup_approval"`
}

// ReviewConfig controls how a delivery's review requirement is resolved.
type ReviewConfig struct {
	RequireTaskReviewPolicy bool `yaml:"require_task_review_policy" json:"require_task_review_policy"`
	RequireAssignedReviewer bool `yaml:"require_assigned_reviewer" json:"require_assigned_reviewer"`
	AllowHumanReviewer      bool `yaml:"allow_human_reviewer" json:"allow_human_reviewer"`
	RequireSummary          bool `yaml:"require_summary" json:"require_summary"`
}

// IntegrationConfig bounds how delivery integrate is allowed to merge.
// auto_push and auto_delete_branch exist as explicit, permanently-false-
// by-default fields for the same reason internal/run's git config does:
// flipping one is a deliberate, visible edit to a project's own
// config.yaml, never a silently-changed default.
type IntegrationConfig struct {
	Strategy                  string `yaml:"strategy" json:"strategy"` // "no_ff" or "ff_only"
	RequireCleanBaseWorktree  bool   `yaml:"require_clean_base_worktree" json:"require_clean_base_worktree"`
	RequireRunBranchMerged    bool   `yaml:"require_run_branch_merged" json:"require_run_branch_merged"`
	AllowFastForward          bool   `yaml:"allow_fast_forward" json:"allow_fast_forward"`
	AutoPush                  bool   `yaml:"auto_push" json:"auto_push"`
	AutoDeleteBranch          bool   `yaml:"auto_delete_branch" json:"auto_delete_branch"`
	RejectForceMerge          bool   `yaml:"reject_force_merge" json:"reject_force_merge"`
	RejectUnresolvedConflicts bool   `yaml:"reject_unresolved_conflicts" json:"reject_unresolved_conflicts"`
}

// VerificationConfig controls what delivery verify requires by default.
type VerificationConfig struct {
	RequireDiffCheck        bool `yaml:"require_diff_check" json:"require_diff_check"`
	RequireRecordedTests    bool `yaml:"require_recorded_tests" json:"require_recorded_tests"`
	RequireFreshRunEvidence bool `yaml:"require_fresh_run_evidence" json:"require_fresh_run_evidence"`
	AllowCustomCommands     bool `yaml:"allow_custom_commands" json:"allow_custom_commands"`
}

// CompletionConfig controls what delivery complete requires by default.
type CompletionConfig struct {
	RequireReviewApproved         bool `yaml:"require_review_approved" json:"require_review_approved"`
	RequireIntegrationVerified    bool `yaml:"require_integration_verified" json:"require_integration_verified"`
	RequireAcceptanceConfirmation bool `yaml:"require_acceptance_confirmation" json:"require_acceptance_confirmation"`
	RequireCompletionSummary      bool `yaml:"require_completion_summary" json:"require_completion_summary"`
}

// CleanupConfig controls delivery cleanup defaults.
type CleanupConfig struct {
	RemoveWorktree   bool `yaml:"remove_worktree" json:"remove_worktree"`
	DeleteBranch     bool `yaml:"delete_branch" json:"delete_branch"`
	PreserveMetadata bool `yaml:"preserve_metadata" json:"preserve_metadata"`
	PreserveLogs     bool `yaml:"preserve_logs" json:"preserve_logs"`
	PreserveEvidence bool `yaml:"preserve_evidence" json:"preserve_evidence"`
}

// DefaultConfig is the configuration a freshly initialized project starts
// with.
func DefaultConfig() Config {
	return Config{
		Version: schema.Version,
		Approval: ApprovalConfig{
			RequireSubmitApproval:      true,
			RequireReviewApproval:      true,
			RequireIntegrationApproval: true,
			RequireCompletionApproval:  true,
			RequireCleanupApproval:     true,
		},
		Review: ReviewConfig{
			RequireTaskReviewPolicy: true,
			RequireAssignedReviewer: true,
			AllowHumanReviewer:      true,
			RequireSummary:          true,
		},
		Integration: IntegrationConfig{
			Strategy:                  "no_ff",
			RequireCleanBaseWorktree:  true,
			RequireRunBranchMerged:    false,
			AllowFastForward:          false,
			AutoPush:                  false,
			AutoDeleteBranch:          false,
			RejectForceMerge:          true,
			RejectUnresolvedConflicts: true,
		},
		Verification: VerificationConfig{
			RequireDiffCheck:        true,
			RequireRecordedTests:    true,
			RequireFreshRunEvidence: true,
			AllowCustomCommands:     false,
		},
		Completion: CompletionConfig{
			RequireReviewApproved:         true,
			RequireIntegrationVerified:    true,
			RequireAcceptanceConfirmation: true,
			RequireCompletionSummary:      true,
		},
		Cleanup: CleanupConfig{
			RemoveWorktree:   true,
			DeleteBranch:     false,
			PreserveMetadata: true,
			PreserveLogs:     true,
			PreserveEvidence: true,
		},
	}
}
