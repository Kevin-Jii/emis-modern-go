package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAestheticApplicationMigrationRegistersProjectScopedContracts(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "084_aesthetic_application.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)

	for _, required := range []string{
		"project.enabled = 1",
		"'aesthetic-web'",
		"'/aesthetic/dashboard'",
		"INSERT IGNORE INTO project_business_application_menus",
		"NOT EXISTS",
		"role_menu_permissions.permission_mask | VALUES(permission_mask)",
		"127",
		"'ALL' AS data_scope",
		"'客户运营'", "'预约管理'", "'医疗管理'", "'交易与财务'", "'经营分析'", "'系统设置'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("aesthetic application migration is missing %q", required)
		}
	}

	modules := []string{
		"AESTHETIC_CUSTOMER", "AESTHETIC_CATALOG", "AESTHETIC_APPOINTMENT",
		"AESTHETIC_CONSULTATION", "AESTHETIC_TREATMENT", "AESTHETIC_ORDER",
		"AESTHETIC_CASHIER", "AESTHETIC_FOLLOWUP", "AESTHETIC_REPORT",
		"AESTHETIC_IMPORT",
	}
	for _, module := range modules {
		if !strings.Contains(sqlText, "'"+module+"'") {
			t.Fatalf("aesthetic application migration is missing module %s", module)
		}
	}

	for _, roleKey := range []string{
		"aesthetic_clinic_manager", "aesthetic_consultant", "aesthetic_cashier",
		"aesthetic_practitioner", "aesthetic_followup_specialist",
	} {
		if !strings.Contains(sqlText, "'"+roleKey+"'") {
			t.Fatalf("aesthetic application migration is missing role template %s", roleKey)
		}
	}

	if strings.Contains(strings.ToUpper(sqlText), "FOREIGN KEY") {
		t.Fatal("aesthetic registration migration must not create cross-service foreign keys")
	}
}

func TestAestheticApplicationReconciliationRemovesCrossProjectSeeds(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "085_reconcile_aesthetic_project_scope.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)

	for _, required := range []string{
		"-- +goose Up",
		"CREATE TEMPORARY TABLE aesthetic_project_target",
		"project.system_id = 'aesthetic-web'",
		"project.base_url",
		"project.system_id <> 'aesthetic-web'",
		"DELETE button",
		"DELETE application",
		"DELETE menu",
		"DELETE permission",
		"DELETE role",
		"INSERT IGNORE INTO campus_projects",
		"'aesthetic_clinic_manager'",
		"'AESTHETIC_CUSTOMER'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("aesthetic scope reconciliation is missing %q", required)
		}
	}

	if strings.Contains(sqlText, "WHERE project.enabled = 1") {
		t.Fatal("aesthetic scope reconciliation must not retain every enabled project")
	}
}
