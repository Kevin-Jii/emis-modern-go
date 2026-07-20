package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNotThirdLoginMigrationRegistersProtectedCustomPermission(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "022_seed_not_third_login.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{"NOT_THIRD_LOGIN", "ENTRY", "menu_type = 'F'", "not-third-login"} {
		if !strings.Contains(sql, required) {
			t.Fatalf("migration missing %q", required)
		}
	}
}
