package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPreTriageFormParameterMigrationKeepsConfigurationReal 校验表单规则表具备项目隔离且不写入模拟规则。
func TestPreTriageFormParameterMigrationKeepsConfigurationReal(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "053_pre_triage_form_parameters.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS pre_triage_form_parameters",
		"project_id BIGINT NOT NULL",
		"is_required TINYINT(1)",
		"is_show TINYINT(1)",
		"is_alert TINYINT(1)",
		"UNIQUE KEY uk_pre_triage_form_parameter",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("pre-triage form parameter migration is missing %q", required)
		}
	}
	if strings.Contains(strings.ToUpper(sqlText), "INSERT INTO PRE_TRIAGE_FORM_PARAMETERS") {
		t.Fatal("pre-triage form parameter migration must not seed simulated business rules")
	}
}
