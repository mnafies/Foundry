package cmd

import (
	"github.com/mnafies/foundry/internal/delivery"
)

type deliveryEnvelope struct {
	Version  int      `json:"version"`
	Status   string   `json:"status"`
	Warnings []string `json:"warnings"`
}

func deliveryEnv(warnings []string) deliveryEnvelope {
	return deliveryEnvelope{Version: deliveryResultVersion, Status: "success", Warnings: nonNil(warnings)}
}

func deliveryJSON(d delivery.Delivery) any {
	return struct {
		Version  int               `json:"version"`
		Status   string            `json:"status"`
		Delivery delivery.Delivery `json:"delivery"`
	}{deliveryResultVersion, "success", d}
}

func deliveryPrepareJSON(result delivery.PrepareResult) any {
	return struct {
		deliveryEnvelope
		Delivery delivery.Delivery `json:"delivery"`
	}{deliveryEnv(result.Warnings), result.Delivery}
}

func deliveryListJSON(deliveries []delivery.Delivery) any {
	return struct {
		Version    int                 `json:"version"`
		Status     string              `json:"status"`
		Deliveries []delivery.Delivery `json:"deliveries"`
		Total      int                 `json:"total"`
	}{deliveryResultVersion, "success", deliveries, len(deliveries)}
}

func deliveryValidateJSON(reports []delivery.ValidationReport, valid bool) any {
	return struct {
		Version int                         `json:"version"`
		Status  string                      `json:"status"`
		Valid   bool                        `json:"valid"`
		Reports []delivery.ValidationReport `json:"reports"`
	}{deliveryResultVersion, "success", valid, reports}
}

func deliverySubmitJSON(result delivery.SubmitResult) any {
	return struct {
		deliveryEnvelope
		Delivery delivery.Delivery `json:"delivery"`
	}{deliveryEnv(result.Warnings), result.Delivery}
}

func deliveryApproveJSON(result delivery.ApproveResult) any {
	return struct {
		deliveryEnvelope
		Delivery delivery.Delivery `json:"delivery"`
	}{deliveryEnv(result.Warnings), result.Delivery}
}

func deliveryRejectJSON(result delivery.RejectResult) any {
	return struct {
		deliveryEnvelope
		Delivery delivery.Delivery `json:"delivery"`
	}{deliveryEnv(result.Warnings), result.Delivery}
}

func deliveryIntegrateJSON(result delivery.IntegrateResult) any {
	return struct {
		deliveryEnvelope
		Delivery delivery.Delivery `json:"delivery"`
	}{deliveryEnv(result.Warnings), result.Delivery}
}

func deliveryVerifyJSON(result delivery.VerifyResult) any {
	return struct {
		deliveryEnvelope
		Delivery delivery.Delivery `json:"delivery"`
	}{deliveryEnv(result.Warnings), result.Delivery}
}

func deliveryCompleteJSON(result delivery.CompleteResult) any {
	return struct {
		deliveryEnvelope
		Delivery delivery.Delivery `json:"delivery"`
	}{deliveryEnv(result.Warnings), result.Delivery}
}

func deliveryCleanupJSON(result delivery.CleanupResult) any {
	return struct {
		deliveryEnvelope
		Delivery delivery.Delivery `json:"delivery"`
	}{deliveryEnv(result.Warnings), result.Delivery}
}

func deliveryFinalizeJSON(result delivery.FinalizeResult) any {
	return struct {
		deliveryEnvelope
		Delivery delivery.Delivery       `json:"delivery"`
		Steps    []delivery.FinalizeStep `json:"steps"`
	}{deliveryEnv(result.Warnings), result.Delivery, result.Steps}
}

func deliveryAbortJSON(result delivery.AbortResult) any {
	return struct {
		deliveryEnvelope
		Delivery delivery.Delivery `json:"delivery"`
	}{deliveryEnv(result.Warnings), result.Delivery}
}
