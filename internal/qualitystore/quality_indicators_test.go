// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：quality_indicators_test.go
// 功能说明：验证质控指标的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package qualitystore

import (
	"emis-unified-go/internal/model"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestQualityIndicatorMigrationPersistsProjectRulesAndVersions 验证质控指标数据库迁移规则版本的预期行为、异常边界和回归约束。
func TestQualityIndicatorMigrationPersistsProjectRulesAndVersions(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "045_quality_indicators.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS quality_indicator_reports",
		"CREATE TABLE IF NOT EXISTS quality_indicator_rules",
		"project_id BIGINT NOT NULL",
		"version BIGINT NOT NULL DEFAULT 1",
		"configuration_status VARCHAR(20) NOT NULL DEFAULT 'UNCONFIGURED'",
		"UNIQUE KEY uk_quality_report_project_code (project_id, report_code)",
		"UNIQUE KEY uk_quality_rule_project_code (project_id, report_id, indicator_code)",
		"'EMERGENCY_TRIAGE_COUNT'",
		"'PATIENTS' AS source_table",
		"'EMG_DAT' AS event_field",
		"'HAS_EMG_DAT' AS numerator_rule",
		"'HAS_EMG_DAT' AS denominator_rule",
		"'CONFIGURED' AS configuration_status",
		"'UNCONFIGURED'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("quality indicator migration is missing %q", required)
		}
	}
	for _, forbidden := range []string{"RAND(", "RANDOM(", "FLOOR(RAND"} {
		if strings.Contains(strings.ToUpper(sqlText), forbidden) {
			t.Fatalf("quality indicator migration must not synthesize clinical metrics with %q", forbidden)
		}
	}
}

// TestQualityIndicatorRuleWhitelistRejectsPersistedSQL 验证质控指标规则SQL的预期行为、异常边界和回归约束。
func TestQualityIndicatorRuleWhitelistRejectsPersistedSQL(t *testing.T) {
	expression, err := qualityPatientPredicate("1=1; DROP TABLE patients", "emg_dat", nil)
	if err == nil || expression != "" {
		t.Fatalf("persisted text must not be treated as SQL: expression=%q err=%v", expression, err)
	}
	expression, err = qualityPatientPredicate("HAS_EMG_DAT", "emg_dat", nil)
	if err != nil || expression != "emg_dat <> ''" {
		t.Fatalf("known symbolic rule was not resolved: expression=%q err=%v", expression, err)
	}
}

// TestQualityIndicatorUnknownOrIncompleteRulesBecomeUnconfigured 验证质控指标规则的预期行为、异常边界和回归约束。
func TestQualityIndicatorUnknownOrIncompleteRulesBecomeUnconfigured(t *testing.T) {
	rule := normalizedQualityIndicatorRule(model.QualityIndicatorRule{
		SourceTable: "PATIENTS", EventField: "EMG_DAT",
		NumeratorRule: "HAS_VISIT_WITHIN_THRESHOLD", DenominatorRule: "HAS_EMG_DAT",
		MetricType: model.QualityMetricRate, ConfigurationStatus: model.QualityConfigurationConfigured,
	})
	if rule.ConfigurationStatus != model.QualityConfigurationConfigured {
		t.Fatal("persisted status must remain available for audit")
	}
	if rule.EvaluationStatus != model.QualityConfigurationUnconfigured || !strings.Contains(rule.RuntimeStatusReason, "分子规则不可计算") {
		t.Fatalf("incomplete threshold rule must be visibly unconfigured: %+v", rule)
	}

	configured := normalizedQualityIndicatorRule(model.QualityIndicatorRule{
		SourceTable: "PATIENTS", EventField: "EMG_DAT",
		NumeratorRule: "HAS_EMG_DAT", DenominatorRule: "HAS_EMG_DAT",
		MetricType: model.QualityMetricCount, ConfigurationStatus: model.QualityConfigurationConfigured,
	})
	if configured.EvaluationStatus != model.QualityConfigurationConfigured || configured.RuntimeStatusReason != "" {
		t.Fatalf("known patient count rule should remain configured: %+v", configured)
	}
}

// TestQualityIndicatorValueUsesAuditableNumeratorAndDenominator 验证质控指标的预期行为、异常边界和回归约束。
func TestQualityIndicatorValueUsesAuditableNumeratorAndDenominator(t *testing.T) {
	count := qualityIndicatorValue(model.QualityMetricCount, 7, 7)
	if count == nil || *count != 7 {
		t.Fatalf("unexpected count value: %v", count)
	}
	rate := qualityIndicatorValue(model.QualityMetricRate, 1, 3)
	if rate == nil || *rate != 33.33 {
		t.Fatalf("unexpected rounded rate: %v", rate)
	}
	if value := qualityIndicatorValue(model.QualityMetricRate, 0, 0); value != nil {
		t.Fatalf("zero denominator must remain uncomputed, got %v", *value)
	}
}

// TestQualityIndicatorStoreSourceIncludesProjectAndDataScope 验证质控指标存储数据范围的预期行为、异常边界和回归约束。
func TestQualityIndicatorStoreSourceIncludesProjectAndDataScope(t *testing.T) {
	content, err := os.ReadFile("quality_indicators.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, required := range []string{"project_id=?", "storehelper.PatientScope(user, projectID)", "FROM patients"} {
		if !strings.Contains(text, required) {
			t.Fatalf("quality query must preserve project and delegated data scope: missing %q", required)
		}
	}
}
