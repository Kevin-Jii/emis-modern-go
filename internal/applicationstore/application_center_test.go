// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：application_center_test.go
// 功能说明：验证应用中心的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package applicationstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestApplicationCenterMigrationIsProjectScopedAndSeedsExistingApplications 验证应用中心数据库迁移应用的预期行为、异常边界和回归约束。
func TestApplicationCenterMigrationIsProjectScopedAndSeedsExistingApplications(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "049_project_business_applications.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS project_business_applications",
		"CREATE TABLE IF NOT EXISTS project_business_application_menus",
		"UNIQUE KEY uk_project_business_app_key (project_id, application_key)",
		"UNIQUE KEY uk_project_business_menu_path (project_id, path)",
		"'nursing-management'", "'doctor-workstation'", "'nurse-workstation'",
		"'document-center'", "'system-settings'", "'application-center-config'",
		"APPLICATION_CENTER_CONFIG",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("application center migration is missing %q", required)
		}
	}
	for _, forbidden := range []string{".vue' AS component_key", "src/", "views/"} {
		if strings.Contains(sqlText, forbidden) {
			t.Fatalf("application center migration must persist symbolic component keys, found %q", forbidden)
		}
	}
}

// TestNursingPatientContextNavigationMigrationKeepsRoutesButHidesMenus 验证护理患者上下文数据库迁移路由菜单的预期行为、异常边界和回归约束。
func TestNursingPatientContextNavigationMigrationKeepsRoutesButHidesMenus(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "055_nursing_patient_context_navigation.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"navigation_visible", "patient_context_required",
		"'nursing-system-assessment'", "'nursing-drug-registration'",
		"'/menu_manage_nursing_nursing_sys_assessment'",
		"'/menu_manage_nursing_nursing_drug_registration'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("nursing navigation migration is missing %q", required)
		}
	}
	if strings.Contains(sqlText, "SET menu.enabled = 0") {
		t.Fatal("patient nursing routes must remain enabled for context navigation")
	}
}

// TestApplicationMenuDirectoryAndButtonMigration 验证应用菜单数据库迁移的预期行为、异常边界和回归约束。
func TestApplicationMenuDirectoryAndButtonMigration(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "063_application_menu_directories_and_buttons.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"parent_menu_id", "node_type", "permission_mask",
		"project_business_application_menu_buttons",
		"uk_project_business_menu_button_code",
		"'DIRECTORY'", "'nurse-workstation'", "'nursing-management'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("application menu directory migration is missing %q", required)
		}
	}
}

// TestApplicationMenuReorderIsTransactionalAndUpdatesParentGroup 验证应用菜单更新的预期行为、异常边界和回归约束。
func TestApplicationMenuReorderIsTransactionalAndUpdatesParentGroup(t *testing.T) {
	var sourceBuilder strings.Builder
	for _, name := range []string{"application_center.go", "application_crud.go", "application_menus.go"} {
		part, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		sourceBuilder.Write(part)
	}
	content := []byte(sourceBuilder.String())
	source := string(content)
	start := strings.Index(source, "func (s *Store) ReorderBusinessApplicationMenus")
	if start < 0 {
		t.Fatal("application menu reorder store method is missing")
	}
	end := strings.Index(source[start:], "func (s *Store) DeleteBusinessApplicationMenu")
	if end < 0 {
		t.Fatal("application menu reorder store method boundary is missing")
	}
	section := source[start : start+end]
	for _, required := range []string{
		"BeginTx", "FOR UPDATE", "parent_menu_id=?", "group_name=?",
		"order_num=?", "version=version+1", "tx.Commit",
	} {
		if !strings.Contains(section, required) {
			t.Fatalf("application menu reorder must include %q", required)
		}
	}
}
