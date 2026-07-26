package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMedicationManagementMigrationDefinesProjectScopedResource(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "069_medication_management.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, expected := range []string{
		"CREATE TABLE IF NOT EXISTS medications",
		"UNIQUE KEY uk_medications_project_code (project_id, drug_code)",
		"system:medications:*",
		"'药品管理'",
		"'/medications'",
	} {
		if !strings.Contains(sqlText, expected) {
			t.Fatalf("medication migration is missing %q", expected)
		}
	}
}

func TestMedicationAdminResourceIsRegistered(t *testing.T) {
	resource, ok := AdminResource("medications")
	if !ok || resource.Permission != "medications" || resource.ReadOnly {
		t.Fatalf("unexpected medication resource registration: %#v, ok=%t", resource, ok)
	}
	if !strings.Contains(exposedTableQueries["medications"], "FROM medications") {
		t.Fatal("medication resource must expose the medication table query")
	}
}
