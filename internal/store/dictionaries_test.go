package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectDictionaryMigrationSeparatesSystemAndProjectData(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "007_project_dictionaries.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS project_dictionary_types",
		"CREATE TABLE IF NOT EXISTS project_dictionary_items",
		"UNIQUE KEY uk_project_dictionary_types_code (project_id, type_code)",
		"UNIQUE KEY uk_project_dictionary_items_code (project_id, type_code, info_code)",
		"department_id BIGINT NOT NULL DEFAULT 0",
		"owner_user_id BIGINT NOT NULL DEFAULT 0",
		"version BIGINT NOT NULL DEFAULT 1",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("project dictionary migration is missing %q", required)
		}
	}
}
