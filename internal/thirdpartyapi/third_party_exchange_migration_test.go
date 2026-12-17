package thirdpartyapi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestThirdPartyExchangeMigrationDefinesHiddenProjectPermission(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "086_third_party_exchange_permission.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{"THIRD_PARTY_EXCHANGE", "EXECUTE", "menu_type = 'F'", "thirdPartyExchange"} {
		if !strings.Contains(sql, required) {
			t.Fatalf("migration missing %q", required)
		}
	}
}
