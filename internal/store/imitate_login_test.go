package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImitateLoginMigrationRegistersProtectedCustomPermission(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "019_seed_not_menu_imitate_login.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{"IMITATE_LOGIN", "ENTRY", "menu_type = 'F'", "not-menu-imitate-login"} {
		if !strings.Contains(sql, required) {
			t.Fatalf("migration missing %q", required)
		}
	}
}
