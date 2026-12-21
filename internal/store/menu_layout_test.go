package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

func TestPrepareMenuPermissionLayout(t *testing.T) {
	base := model.Menu{ProjectID: 7, Name: "急诊首页", ModuleCode: "emergency_homepage", MenuType: "C"}
	menu := base
	if err := prepareMenuPermission(&menu); err != nil || menu.Layout != model.MenuLayoutStandard {
		t.Fatalf("empty layout must default standard: err=%v menu=%#v", err, menu)
	}
	menu = base
	menu.Layout = "Bigscreen"
	if err := prepareMenuPermission(&menu); err != nil || menu.Layout != model.MenuLayoutBigscreen {
		t.Fatalf("bigscreen layout must normalize: err=%v menu=%#v", err, menu)
	}
	menu = base
	menu.Layout = "wide"
	if err := prepareMenuPermission(&menu); err == nil {
		t.Fatal("invalid layout must be rejected")
	}
}

func TestMenuLayoutMigration101(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "101_menu_layout.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"ALTER TABLE project_menus",
		"ALTER TABLE project_business_application_menus",
		"ADD COLUMN layout VARCHAR(16) NOT NULL DEFAULT 'standard'",
		"layout = 'bigscreen'",
		"path = 'home/dashboard'",
		"menu_key = 'emergency-homepage-dashboard'",
		"layout = 'fullscreen'",
		"path = 'pre-triage/register'",
		"menu_key = 'pre-triage-registration'",
		"-- +goose Down",
		"DROP COLUMN layout",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("migration 101 missing %q", required)
		}
	}
	// 未跑迁移降级：读 standard 字面量、显式非 standard 写报错。
	source, err := os.ReadFile("menus.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		`ColumnExistsNamed(ctx, s.db, "project_menus", "layout")`,
		"layout requires migration 101",
	} {
		if !strings.Contains(string(source), required) {
			t.Fatalf("menus.go missing degradation marker %q", required)
		}
	}
}
