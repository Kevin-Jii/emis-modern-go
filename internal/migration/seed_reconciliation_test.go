package migration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 清库重建种子路径回归：项目/admin 角色必须在 001 前置种入，
// 否则空库跑 003 起的菜单/应用种子时按 system_id 匹配不到项目、
// 静默插入 0 行；102 对账补种负责存量库自愈。
func TestSeedReconciliationPath(t *testing.T) {
	t.Parallel()
	read := func(rel ...string) string {
		t.Helper()
		content, err := os.ReadFile(filepath.Join(rel...))
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	init := read("..", "..", "migrations", "001_init.sql")
	for _, systemID := range []string{"'2001705'", "'manager'", "'first-aid-web'", "'dynamic-form-web'"} {
		if !strings.Contains(init, systemID) {
			t.Errorf("001 missing project seed %s", systemID)
		}
	}
	projectsAt := strings.Index(init, "INSERT INTO projects")
	bindAt := strings.Index(init, "INSERT IGNORE INTO campus_projects")
	if projectsAt < 0 || bindAt < 0 || projectsAt > bindAt {
		t.Errorf("001 project seed must precede campus_projects bind: projects=%d bind=%d", projectsAt, bindAt)
	}
	if !strings.Contains(init, "'平台管理员', 'admin', 1, 1, 'ALL'") {
		t.Error("001 missing admin role seed")
	}
	// 001 历史兼容清理会删 campus:% 权限行，汇总码不得提前种入。
	if strings.Contains(init, "campus:summary:read") {
		t.Error("001 must not seed campus:summary:read (legacy cleanup deletes campus:%)")
	}

	store := read("..", "store", "store.go")
	for _, want := range []string{
		"ON DUPLICATE KEY UPDATE code=VALUES(code)",
		"'跨院区汇总', 'campus-summary'",
		"campus:summary:read",
		"INSERT IGNORE INTO permissions(permission_code, description) SELECT DISTINCT permission_code",
	} {
		if !strings.Contains(store, want) {
			t.Errorf("store.go seed missing %q", want)
		}
	}

	recon := read("..", "..", "migrations", "102_seed_reconciliation.sql")
	for _, want := range []string{
		"-- +goose Up",
		"'2001705'",
		"'campus-summary'",
		"'campus:summary:read'",
		"nursing-management",
		"gradeforms",
		"permission_module = ''",
		"role_menu_permissions",
		"layout = 'bigscreen'",
		"layout = 'fullscreen'",
		"-- +goose Down",
	} {
		if !strings.Contains(recon, want) {
			t.Errorf("102 reconciliation missing %q", want)
		}
	}
}
