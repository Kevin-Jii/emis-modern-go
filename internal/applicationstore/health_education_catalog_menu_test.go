package applicationstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHealthEducationCatalogMenuMigrationRegistersSymbolicPage(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "100_health_education_catalog_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'/basic-manage-education'",
		"'health-education-catalog'",
		"'PATIENT'",
		"patient_health_education_items",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("health education catalog menu migration is missing %q", required)
		}
	}
	for _, forbidden := range []string{".vue' AS component_key", "src/", "views/", "CREATE TABLE"} {
		if strings.Contains(sqlText, forbidden) {
			t.Fatalf("health education catalog menu migration must not invent schema or Vue paths, found %q", forbidden)
		}
	}
}
