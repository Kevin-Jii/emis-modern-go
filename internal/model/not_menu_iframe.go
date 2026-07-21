package model

// NotMenuIframeContractStatus extends the legacy availability payload with
// machine-readable evidence explaining why no iframe target can be returned.
// It intentionally has no targetUrl field.
type NotMenuIframeContractStatus struct {
	NotMenuIframeAvailability
	TargetConfigured bool     `json:"targetConfigured"`
	MissingContracts []string `json:"missingContracts"`
}
