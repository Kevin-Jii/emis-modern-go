package model

const (
	QualityIndicatorModuleCode = "MENU_QUOTA_QUALITY"
	QualityIndicatorReportCode = "QUALITY_INDICATOR"

	QualityConfigurationConfigured   = "CONFIGURED"
	QualityConfigurationUnconfigured = "UNCONFIGURED"
	QualityConfigurationDisabled     = "DISABLED"

	QualityMetricCount = "COUNT"
	QualityMetricRate  = "RATE"
)

// QualityIndicatorReport is the project-owned display configuration consumed
// by the migrated dynamic report page.
type QualityIndicatorReport struct {
	ID                int64                  `json:"reportId"`
	ProjectID         int64                  `json:"projectId"`
	Code              string                 `json:"reportCode"`
	Name              string                 `json:"reportName"`
	ChartType         string                 `json:"chartType"`
	TableEnabled      bool                   `json:"tableEnabled"`
	ExportEnabled     bool                   `json:"exportEnabled"`
	PaginationEnabled bool                   `json:"paginationEnabled"`
	Status            string                 `json:"status"`
	Version           int64                  `json:"version"`
	UpdatedAt         string                 `json:"updatedAt"`
	Indicators        []QualityIndicatorRule `json:"indicators"`
}

// QualityIndicatorRule stores symbolic, auditable calculation rules. The
// store resolves these codes through a fixed whitelist and never executes SQL
// persisted in configuration rows.
type QualityIndicatorRule struct {
	ID                  int64  `json:"indicatorId"`
	ProjectID           int64  `json:"projectId"`
	ReportID            int64  `json:"reportId"`
	Code                string `json:"indicatorCode"`
	Name                string `json:"indicatorName"`
	Description         string `json:"description"`
	SourceTable         string `json:"sourceTable"`
	EventField          string `json:"eventField"`
	NumeratorRule       string `json:"numeratorRule"`
	DenominatorRule     string `json:"denominatorRule"`
	MetricType          string `json:"metricType"`
	Unit                string `json:"unit"`
	ThresholdMinutes    *int   `json:"thresholdMinutes,omitempty"`
	ConfigurationStatus string `json:"configurationStatus"`
	EvaluationStatus    string `json:"evaluationStatus"`
	UnconfiguredReason  string `json:"unconfiguredReason,omitempty"`
	RuntimeStatusReason string `json:"runtimeStatusReason,omitempty"`
	DisplayOrder        int    `json:"displayOrder"`
	Version             int64  `json:"version"`
	UpdatedAt           string `json:"updatedAt"`
}

type QualityIndicatorDateRange struct {
	BeginDate string `json:"beginDate"`
	EndDate   string `json:"endDate"`
}

type QualityIndicatorPoint struct {
	Date        string   `json:"date"`
	Numerator   int64    `json:"numerator"`
	Denominator int64    `json:"denominator"`
	Value       *float64 `json:"value"`
}

type QualityIndicatorEvaluation struct {
	Rule        QualityIndicatorRule    `json:"rule"`
	Status      string                  `json:"status"`
	Reason      string                  `json:"reason,omitempty"`
	Numerator   int64                   `json:"numerator"`
	Denominator int64                   `json:"denominator"`
	Value       *float64                `json:"value"`
	Points      []QualityIndicatorPoint `json:"points"`
}
