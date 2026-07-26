package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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

func TestApplicationMenuReorderIsTransactionalAndUpdatesParentGroup(t *testing.T) {
	content, err := os.ReadFile("application_center.go")
	if err != nil {
		t.Fatal(err)
	}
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
