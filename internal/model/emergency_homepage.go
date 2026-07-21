package model

const EmergencyHomepageModule = "emergency_homepage"

// EmergencyChartRow preserves the field names consumed by the legacy and
// Vue 3 emergency dashboard clients.
type EmergencyChartRow struct {
	Name  string `json:"name,omitempty"`
	Code  string `json:"code,omitempty"`
	Count int64  `json:"jzsl"`
}

// EmergencyStatisticUnavailable describes source contracts that must exist
// before an operational statistic can be calculated without guessing.
type EmergencyStatisticUnavailable struct {
	Statistic         string   `json:"statistic"`
	RequiredContracts []string `json:"requiredContracts"`
	AvailableSources  []string `json:"availableSources"`
}
