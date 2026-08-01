package status

import (
	"github.com/mnafies/foundry/internal/delivery"
	"github.com/mnafies/foundry/internal/runtime"
)

// Delivery summarises the project's reviewed-delivery workflow.
//
// Like Execution, Work, Organization and Orch, this is an optional runtime
// extension: a project with no deliveries yet is reported as such, which
// is a state, not a fault. A corrupt delivery store is a fault, and
// degrades readiness rather than being silently ignored — but its mere
// absence never does.
type Delivery struct {
	Initialized bool `json:"initialized"`
	Healthy     bool `json:"healthy"`

	Total            int `json:"total"`
	Prepared         int `json:"prepared"`
	InReview         int `json:"in_review"`
	Approved         int `json:"approved"`
	Integrated       int `json:"integrated"`
	Verified         int `json:"verified"`
	Completed        int `json:"completed"`
	Cleaned          int `json:"cleaned"`
	ChangesRequested int `json:"changes_requested"`

	LatestDeliveryID string `json:"latest_delivery_id,omitempty"`
	LatestStatus     string `json:"latest_status,omitempty"`

	Detail string `json:"detail,omitempty"`
}

// describeDelivery summarises deliveries for status.
func describeDelivery(rt *runtime.Runtime) Delivery {
	if rt == nil {
		return Delivery{}
	}

	service := delivery.NewService(rt.Layout.Root, delivery.Options{})
	initialized, err := service.Initialized()
	if err != nil {
		return Delivery{Detail: err.Error()}
	}
	if !initialized {
		return Delivery{}
	}

	deliveries, err := service.List(delivery.ListFilter{})
	if err != nil {
		return Delivery{Initialized: true, Detail: err.Error()}
	}

	d := Delivery{Initialized: true, Healthy: true, Total: len(deliveries)}
	for _, one := range deliveries {
		switch one.Status {
		case delivery.StatusPrepared:
			d.Prepared++
		case delivery.StatusSubmitted, delivery.StatusInReview:
			d.InReview++
		case delivery.StatusChangesRequested:
			d.ChangesRequested++
		case delivery.StatusApproved:
			d.Approved++
		case delivery.StatusIntegrating, delivery.StatusIntegrated:
			d.Integrated++
		case delivery.StatusVerifying, delivery.StatusVerified:
			d.Verified++
		case delivery.StatusCompletionPending, delivery.StatusCompleted:
			d.Completed++
		case delivery.StatusCleanupPending, delivery.StatusCleaned:
			d.Cleaned++
		}
	}
	if len(deliveries) > 0 {
		latest := deliveries[0]
		for _, one := range deliveries[1:] {
			if one.CreatedAt.After(latest.CreatedAt) {
				latest = one
			}
		}
		d.LatestDeliveryID = latest.ID
		d.LatestStatus = string(latest.Status)
	}
	return d
}

// deliveryIssues reports a delivery store that exists but cannot be read.
// Absence is never an issue: reviewed delivery is optional.
func deliveryIssues(d Delivery) []string {
	if d.Initialized && !d.Healthy {
		detail := d.Detail
		if detail == "" {
			detail = "delivery store is invalid"
		}
		return []string{"delivery: " + detail}
	}
	return nil
}
