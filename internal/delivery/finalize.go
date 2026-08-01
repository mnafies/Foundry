package delivery

import "context"

// FinalizeOptions describes which remaining, eligible delivery steps to
// perform. Every state-changing gate still requires its own explicit
// flag — finalize never infers approval, never bypasses review, and never
// accepts criteria without Accept.
type FinalizeOptions struct {
	ApproveIntegration bool
	ApproveCompletion  bool
	ApproveCleanup     bool
	Accept             bool
	CompletedBy        string
	Summary            string
	DeleteBranch       bool
	RecordTest         string
	RecordCheck        string
}

// FinalizeStep reports what finalize did (or chose not to do) for one
// stage of the pipeline.
type FinalizeStep struct {
	Name   string `json:"name"`
	Status string `json:"status"` // done, already, skipped, failed
	Detail string `json:"detail,omitempty"`
}

// FinalizeResult reports every step finalize considered.
type FinalizeResult struct {
	Delivery Delivery       `json:"delivery"`
	Steps    []FinalizeStep `json:"steps"`
	Warnings []string       `json:"warnings"`
}

// Finalize coordinates only the eligible remaining steps of a delivery's
// pipeline — integrate, verify, complete, cleanup — stopping immediately on
// the first failed gate. Each state-changing step still requires its own
// explicit flag; an absent flag is reported as skipped, never inferred.
func (s *Service) Finalize(ctx context.Context, ref string, opts FinalizeOptions) (FinalizeResult, error) {
	d, err := s.repo.Find(ref)
	if err != nil {
		return FinalizeResult{}, err
	}
	result := FinalizeResult{Warnings: []string{}}

	if d.Status == StatusApproved {
		if !opts.ApproveIntegration {
			result.Steps = append(result.Steps, FinalizeStep{Name: "integrate", Status: "skipped", Detail: "pass --approve-integration"})
			result.Delivery = d
			return result, nil
		}
		integrated, err := s.Integrate(ctx, d.ID, IntegrateOptions{Approve: true})
		if err != nil {
			result.Steps = append(result.Steps, FinalizeStep{Name: "integrate", Status: "failed", Detail: err.Error()})
			result.Delivery = d
			return result, err
		}
		result.Warnings = append(result.Warnings, integrated.Warnings...)
		status := "done"
		if len(integrated.Warnings) > 0 {
			status = "already"
		}
		result.Steps = append(result.Steps, FinalizeStep{Name: "integrate", Status: status})
		d = integrated.Delivery
	}

	if d.Status == StatusIntegrated {
		verified, err := s.Verify(ctx, d.ID, VerifyOptions{RecordTest: opts.RecordTest, RecordCheck: opts.RecordCheck})
		if err != nil {
			result.Steps = append(result.Steps, FinalizeStep{Name: "verify", Status: "failed", Detail: err.Error()})
			result.Delivery = d
			return result, err
		}
		result.Warnings = append(result.Warnings, verified.Warnings...)
		status := "done"
		if len(verified.Warnings) > 0 {
			status = "already"
		}
		result.Steps = append(result.Steps, FinalizeStep{Name: "verify", Status: status})
		d = verified.Delivery
	}

	if d.Status == StatusVerified {
		if !opts.ApproveCompletion || !opts.Accept {
			result.Steps = append(result.Steps, FinalizeStep{Name: "complete", Status: "skipped", Detail: "pass --approve-completion --accept"})
			result.Delivery = d
			return result, nil
		}
		completed, err := s.Complete(ctx, d.ID, CompleteOptions{
			Approve: true, Accept: true, CompletedBy: opts.CompletedBy, Summary: opts.Summary,
		})
		if err != nil {
			result.Steps = append(result.Steps, FinalizeStep{Name: "complete", Status: "failed", Detail: err.Error()})
			result.Delivery = d
			return result, err
		}
		result.Warnings = append(result.Warnings, completed.Warnings...)
		status := "done"
		if len(completed.Warnings) > 0 {
			status = "already"
		}
		result.Steps = append(result.Steps, FinalizeStep{Name: "complete", Status: status})
		d = completed.Delivery
	}

	if d.Status == StatusCompleted {
		if !opts.ApproveCleanup {
			result.Steps = append(result.Steps, FinalizeStep{Name: "cleanup", Status: "skipped", Detail: "pass --approve-cleanup"})
			result.Delivery = d
			return result, nil
		}
		cleaned, err := s.Cleanup(ctx, d.ID, CleanupOptions{Approve: true, DeleteBranch: opts.DeleteBranch})
		if err != nil {
			result.Steps = append(result.Steps, FinalizeStep{Name: "cleanup", Status: "failed", Detail: err.Error()})
			result.Delivery = d
			return result, err
		}
		result.Warnings = append(result.Warnings, cleaned.Warnings...)
		status := "done"
		if len(cleaned.Warnings) > 0 {
			status = "already"
		}
		result.Steps = append(result.Steps, FinalizeStep{Name: "cleanup", Status: status})
		d = cleaned.Delivery
	}

	result.Delivery = d
	return result, nil
}
