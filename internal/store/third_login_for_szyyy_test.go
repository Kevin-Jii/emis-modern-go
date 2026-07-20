package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThirdLoginForSzyyyAvailabilityIsUnavailable(t *testing.T) {
	availability, err := (&Store{}).ThirdLoginForSzyyyAvailability(nil, 101)
	if err != nil {
		t.Fatal(err)
	}
	if availability.Status != "unavailable" || availability.ErrorCode != "MODULE_UNAVAILABLE" {
		t.Fatalf("missing unavailable boundary: %+v", availability)
	}
	if availability.SourcePrefix != "third-login-for-szyyy" || availability.TableName != "emis_third_login_for_szyyy" {
		t.Fatalf("unexpected metadata: %+v", availability)
	}
}

func TestThirdLoginForSzyyyMigrationSeedsEntryPermission(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "022_seed_third_login_for_szyyy.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{"THIRD_LOGIN_FOR_SZYYY", "ENTRY", "menu_type = 'F'", "thirdLoginForSzyyy", "third-login-for-szyyy"} {
		if !strings.Contains(sql, required) {
			t.Fatalf("migration missing %q", required)
		}
	}
}
