// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：quality_indicators.go
// 功能说明：定义质控指标相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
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

// QualityIndicatorReport 定义质控指标报表使用的数据结构。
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

// QualityIndicatorRule 定义质控指标规则使用的数据结构。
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
