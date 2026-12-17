// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：quality_indicators.go
// 功能说明：负责质控指标相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package qualitystore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

var ErrQualityIndicatorReportNotConfigured = errors.New("quality indicator report is not configured")

// QualityIndicatorReport 执行质控指标报表，并保持调用方约定的输入、输出和错误边界。
func (s *Store) QualityIndicatorReport(ctx context.Context, projectID int64, reportCode string) (model.QualityIndicatorReport, error) {
	if s == nil || s.db == nil {
		return model.QualityIndicatorReport{}, errors.New("quality indicator database is unavailable")
	}
	if projectID <= 0 {
		return model.QualityIndicatorReport{}, errors.New("project is required")
	}
	reportCode = strings.ToUpper(strings.TrimSpace(reportCode))
	var report model.QualityIndicatorReport
	var tableEnabled, exportEnabled, paginationEnabled int
	err := s.db.QueryRowContext(ctx, `SELECT
		report_id, project_id, report_code, report_name, chart_type,
		table_enabled, export_enabled, pagination_enabled, status, version,
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM quality_indicator_reports
		WHERE project_id=? AND report_code=? AND status='ACTIVE'`, projectID, reportCode).Scan(
		&report.ID, &report.ProjectID, &report.Code, &report.Name, &report.ChartType,
		&tableEnabled, &exportEnabled, &paginationEnabled, &report.Status, &report.Version,
		&report.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.QualityIndicatorReport{}, ErrQualityIndicatorReportNotConfigured
	}
	if err != nil {
		return model.QualityIndicatorReport{}, fmt.Errorf("load quality indicator report: %w", err)
	}
	report.TableEnabled = tableEnabled == 1
	report.ExportEnabled = exportEnabled == 1
	report.PaginationEnabled = paginationEnabled == 1

	rows, err := s.db.QueryContext(ctx, `SELECT
		indicator_id, project_id, report_id, indicator_code, indicator_name,
		description, source_table, event_field, numerator_rule, denominator_rule,
		metric_type, unit, threshold_minutes, configuration_status,
		unconfigured_reason, display_order, version,
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM quality_indicator_rules
		WHERE project_id=? AND report_id=?
		ORDER BY display_order, indicator_id`, projectID, report.ID)
	if err != nil {
		return model.QualityIndicatorReport{}, fmt.Errorf("load quality indicator rules: %w", err)
	}
	defer rows.Close()
	report.Indicators = make([]model.QualityIndicatorRule, 0)
	for rows.Next() {
		var rule model.QualityIndicatorRule
		var threshold sql.NullInt64
		if err := rows.Scan(
			&rule.ID, &rule.ProjectID, &rule.ReportID, &rule.Code, &rule.Name,
			&rule.Description, &rule.SourceTable, &rule.EventField,
			&rule.NumeratorRule, &rule.DenominatorRule, &rule.MetricType,
			&rule.Unit, &threshold, &rule.ConfigurationStatus,
			&rule.UnconfiguredReason, &rule.DisplayOrder, &rule.Version,
			&rule.UpdatedAt,
		); err != nil {
			return model.QualityIndicatorReport{}, fmt.Errorf("scan quality indicator rule: %w", err)
		}
		if threshold.Valid {
			value := int(threshold.Int64)
			rule.ThresholdMinutes = &value
		}
		rule = normalizedQualityIndicatorRule(rule)
		report.Indicators = append(report.Indicators, rule)
	}
	if err := rows.Err(); err != nil {
		return model.QualityIndicatorReport{}, fmt.Errorf("iterate quality indicator rules: %w", err)
	}
	return report, nil
}

// EvaluateQualityIndicators 评估质控指标，并保持调用方约定的输入、输出和错误边界。
func (s *Store) EvaluateQualityIndicators(
	ctx context.Context,
	projectID int64,
	user model.User,
	report model.QualityIndicatorReport,
	dateRange model.QualityIndicatorDateRange,
) ([]model.QualityIndicatorEvaluation, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("quality indicator database is unavailable")
	}
	if report.ProjectID != projectID || projectID <= 0 {
		return nil, errors.New("quality indicator report project mismatch")
	}
	evaluations := make([]model.QualityIndicatorEvaluation, 0, len(report.Indicators))
	for _, configuredRule := range report.Indicators {
		rule := normalizedQualityIndicatorRule(configuredRule)
		evaluation := model.QualityIndicatorEvaluation{
			Rule:   rule,
			Status: rule.EvaluationStatus,
			Points: make([]model.QualityIndicatorPoint, 0),
		}
		if rule.EvaluationStatus != model.QualityConfigurationConfigured {
			evaluation.Reason = rule.RuntimeStatusReason
			if evaluation.Reason == "" {
				evaluation.Reason = rule.UnconfiguredReason
			}
			evaluations = append(evaluations, evaluation)
			continue
		}
		points, err := s.evaluatePatientQualityRule(ctx, projectID, user, rule, dateRange)
		if err != nil {
			return nil, fmt.Errorf("evaluate quality indicator %s: %w", rule.Code, err)
		}
		evaluation.Points = points
		for _, point := range points {
			evaluation.Numerator += point.Numerator
			evaluation.Denominator += point.Denominator
		}
		evaluation.Value = qualityIndicatorValue(rule.MetricType, evaluation.Numerator, evaluation.Denominator)
		evaluations = append(evaluations, evaluation)
	}
	return evaluations, nil
}

// evaluatePatientQualityRule 评估患者质控规则，并保持调用方约定的输入、输出和错误边界。
func (s *Store) evaluatePatientQualityRule(
	ctx context.Context,
	projectID int64,
	user model.User,
	rule model.QualityIndicatorRule,
	dateRange model.QualityIndicatorDateRange,
) ([]model.QualityIndicatorPoint, error) {
	eventColumn, ok := qualityPatientEventColumns[strings.ToUpper(rule.EventField)]
	if !ok {
		return nil, fmt.Errorf("unsupported event field %q", rule.EventField)
	}
	denominator, err := qualityPatientPredicate(rule.DenominatorRule, eventColumn, rule.ThresholdMinutes)
	if err != nil {
		return nil, err
	}
	numerator, err := qualityPatientPredicate(rule.NumeratorRule, eventColumn, rule.ThresholdMinutes)
	if err != nil {
		return nil, err
	}
	where := []string{"project_id=?"}
	args := []any{projectID}
	if scope, scopeArgs := storehelper.PatientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	where = append(where, eventColumn+" >= ?", eventColumn+" <= ?", eventColumn+" <> ''")
	args = append(args, dateRange.BeginDate, dateRange.EndDate+" 23:59:59")
	query := `SELECT LEFT(` + eventColumn + `, 10),
		SUM(CASE WHEN (` + denominator + `) THEN 1 ELSE 0 END),
		SUM(CASE WHEN (` + denominator + `) AND (` + numerator + `) THEN 1 ELSE 0 END)
		FROM patients
		WHERE ` + strings.Join(where, " AND ") + `
		GROUP BY LEFT(` + eventColumn + `, 10)
		ORDER BY LEFT(` + eventColumn + `, 10)`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := make([]model.QualityIndicatorPoint, 0)
	for rows.Next() {
		var point model.QualityIndicatorPoint
		if err := rows.Scan(&point.Date, &point.Denominator, &point.Numerator); err != nil {
			return nil, err
		}
		point.Value = qualityIndicatorValue(rule.MetricType, point.Numerator, point.Denominator)
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return points, nil
}

var qualityPatientEventColumns = map[string]string{
	"EMG_DAT":  "emg_dat",
	"RQ_DATE":  "rq_date",
	"RG_DATE":  "rg_date",
	"JZSJ":     "jzsj",
	"SQL_DAT":  "sql_dat",
	"HZQX_DAT": "hzqx_dat",
	"DOC_DAT":  "doc_dat",
	"RCSJ":     "rcsj",
}

// qualityPatientPredicate 执行质控患者查询条件，并保持调用方约定的输入、输出和错误边界。
func qualityPatientPredicate(ruleCode, eventColumn string, thresholdMinutes *int) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(ruleCode)) {
	case "HAS_EVENT_TIME":
		return eventColumn + " <> ''", nil
	case "HAS_EMG_DAT":
		return "emg_dat <> ''", nil
	case "HAS_JZSJ":
		return "jzsj <> ''", nil
	case "HAS_SQL_DAT":
		return "sql_dat <> ''", nil
	case "HAS_HZQX_DAT":
		return "hzqx_dat <> ''", nil
	case "HAS_DISPOSITION":
		return "cst_dsp_cod <> ''", nil
	case "HAS_OBSERVATION_PLACEMENT":
		return "(lq_bed_nam <> '' OR fss_bed_nam <> '' OR lg_bed_nam <> '' OR frlg_bed_nam <> '' OR cy_bed <> '')", nil
	case "IS_GREEN_CHANNEL":
		return "grn_chl = '1'", nil
	case "IS_TWICE_TRIAGE":
		return "twice_triage = '1'", nil
	case "HAS_VISIT_WITHIN_THRESHOLD":
		if eventColumn != "emg_dat" || thresholdMinutes == nil || *thresholdMinutes <= 0 || *thresholdMinutes > 1440 {
			return "", errors.New("visit threshold rule requires EMG_DAT and threshold_minutes between 1 and 1440")
		}
		threshold := strconv.Itoa(*thresholdMinutes)
		return "jzsj <> '' AND TIMESTAMPDIFF(MINUTE, STR_TO_DATE(NULLIF(emg_dat, ''), '%Y-%m-%d %H:%i:%s'), STR_TO_DATE(NULLIF(jzsj, ''), '%Y-%m-%d %H:%i:%s')) BETWEEN 0 AND " + threshold, nil
	default:
		return "", fmt.Errorf("unsupported patient rule %q", ruleCode)
	}
}

// normalizedQualityIndicatorRule 执行质控指标规则，并保持调用方约定的输入、输出和错误边界。
func normalizedQualityIndicatorRule(rule model.QualityIndicatorRule) model.QualityIndicatorRule {
	rule.SourceTable = strings.ToUpper(strings.TrimSpace(rule.SourceTable))
	rule.EventField = strings.ToUpper(strings.TrimSpace(rule.EventField))
	rule.NumeratorRule = strings.ToUpper(strings.TrimSpace(rule.NumeratorRule))
	rule.DenominatorRule = strings.ToUpper(strings.TrimSpace(rule.DenominatorRule))
	rule.MetricType = strings.ToUpper(strings.TrimSpace(rule.MetricType))
	rule.ConfigurationStatus = strings.ToUpper(strings.TrimSpace(rule.ConfigurationStatus))
	rule.EvaluationStatus = rule.ConfigurationStatus
	if rule.ConfigurationStatus != model.QualityConfigurationConfigured {
		return rule
	}
	if rule.SourceTable != "PATIENTS" {
		rule.EvaluationStatus = model.QualityConfigurationUnconfigured
		rule.RuntimeStatusReason = "当前版本未映射该真实数据源：" + rule.SourceTable
		return rule
	}
	if rule.MetricType != model.QualityMetricCount && rule.MetricType != model.QualityMetricRate {
		rule.EvaluationStatus = model.QualityConfigurationUnconfigured
		rule.RuntimeStatusReason = "当前版本不支持该指标计算类型：" + rule.MetricType
		return rule
	}
	eventColumn, ok := qualityPatientEventColumns[rule.EventField]
	if !ok {
		rule.EvaluationStatus = model.QualityConfigurationUnconfigured
		rule.RuntimeStatusReason = "当前版本未映射事件时间字段：" + rule.EventField
		return rule
	}
	if _, err := qualityPatientPredicate(rule.DenominatorRule, eventColumn, rule.ThresholdMinutes); err != nil {
		rule.EvaluationStatus = model.QualityConfigurationUnconfigured
		rule.RuntimeStatusReason = "分母规则不可计算：" + err.Error()
		return rule
	}
	if _, err := qualityPatientPredicate(rule.NumeratorRule, eventColumn, rule.ThresholdMinutes); err != nil {
		rule.EvaluationStatus = model.QualityConfigurationUnconfigured
		rule.RuntimeStatusReason = "分子规则不可计算：" + err.Error()
		return rule
	}
	return rule
}

// qualityIndicatorValue 执行质控指标，并保持调用方约定的输入、输出和错误边界。
func qualityIndicatorValue(metricType string, numerator, denominator int64) *float64 {
	var value float64
	switch strings.ToUpper(metricType) {
	case model.QualityMetricCount:
		value = float64(numerator)
	case model.QualityMetricRate:
		if denominator == 0 {
			return nil
		}
		value = math.Round((float64(numerator)/float64(denominator))*10000) / 100
	default:
		return nil
	}
	return &value
}
