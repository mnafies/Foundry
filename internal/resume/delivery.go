package resume

import (
	"fmt"
	"strings"

	"github.com/mnafies/foundry/internal/delivery"
	"github.com/mnafies/foundry/internal/runtime"
)

// MaxDeliveryItems caps how many deliveries a briefing lists in detail.
const MaxDeliveryItems = 5

// DeliveryItem is one delivery worth surfacing in a session's briefing.
type DeliveryItem struct {
	DeliveryID     string `json:"delivery_id"`
	RunID          string `json:"run_id"`
	TaskID         string `json:"task_id"`
	Status         string `json:"status"`
	RequiredAction string `json:"required_action,omitempty"`
}

// Delivery is the reviewed-delivery workflow a session should know about.
// It never carries full diffs or logs — only enough to point a session at
// "foundry delivery show <id>" for the rest.
type Delivery struct {
	Initialized bool           `json:"initialized"`
	Items       []DeliveryItem `json:"items,omitempty"`
}

// describeDelivery gathers the delivery briefing section. An absent
// delivery store degrades to Delivery{}, never an error: reviewed delivery
// is optional.
func describeDelivery(rt *runtime.Runtime) Delivery {
	service := delivery.NewService(rt.Layout.Root, delivery.Options{})
	initialized, err := service.Initialized()
	if err != nil || !initialized {
		return Delivery{}
	}

	deliveries, err := service.List(delivery.ListFilter{})
	if err != nil {
		return Delivery{Initialized: true}
	}

	out := Delivery{Initialized: true}
	for _, d := range deliveries {
		var action string
		switch d.Status {
		case delivery.StatusPrepared, delivery.StatusChangesRequested:
			action = fmt.Sprintf("Submit for review: foundry delivery submit %s --approve", d.ID)
		case delivery.StatusInReview, delivery.StatusSubmitted:
			action = fmt.Sprintf("Review and record a decision: foundry delivery approve %s --reviewer <agent-id-or-slug> --summary \"...\"", d.ID)
		case delivery.StatusApproved:
			action = fmt.Sprintf("Integrate reviewed work: foundry delivery integrate %s --approve", d.ID)
		case delivery.StatusIntegrated:
			action = fmt.Sprintf("Verify integration: foundry delivery verify %s", d.ID)
		case delivery.StatusVerified:
			action = fmt.Sprintf("Complete the task: foundry delivery complete %s --approve --accept --summary \"...\"", d.ID)
		case delivery.StatusCompleted:
			action = fmt.Sprintf("Clean up the run: foundry delivery cleanup %s --approve", d.ID)
		default:
			continue
		}
		if len(out.Items) >= MaxDeliveryItems {
			break
		}
		out.Items = append(out.Items, DeliveryItem{
			DeliveryID: d.ID, RunID: d.RunID, TaskID: d.TaskID, Status: string(d.Status), RequiredAction: action,
		})
	}
	return out
}

// deliveryMarkdown renders the Delivery section for the Markdown briefing.
func deliveryMarkdown(d Delivery) string {
	if !d.Initialized || len(d.Items) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("\n## Delivery\n\n")
	for _, item := range d.Items {
		fmt.Fprintf(&out, "- Delivery: %s\n- Status: %s\n- Run: %s\n- Task: %s\n\n### Required Action\n\n%s\n\n",
			item.DeliveryID, item.Status, item.RunID, item.TaskID, item.RequiredAction)
	}
	return out.String()
}

// writeDeliveryTerminal renders the Delivery section into the terminal
// briefing.
func writeDeliveryTerminal(out *strings.Builder, d Delivery) {
	if !d.Initialized || len(d.Items) == 0 {
		return
	}
	section(out, "Delivery")
	for _, item := range d.Items {
		fmt.Fprintf(out, "%s (task %s) is %s — %s\n", item.DeliveryID, item.TaskID, item.Status, item.RequiredAction)
	}
}
