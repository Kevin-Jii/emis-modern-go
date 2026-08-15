package migration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAestheticTreatmentProcedureNameMigration(t *testing.T) {
	dir := filepath.Join("..", "..", "migrations", "aesthetic")
	path := filepath.Join(dir, "011_treatment_procedure_name.sql")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"-- +goose Up",
		"ADD COLUMN procedure_name VARCHAR(160) NOT NULL DEFAULT ''",
		"JOIN catalog_items ci",
		"SET tr.procedure_name=ci.item_name",
		"-- +goose Down",
		"DROP COLUMN procedure_name",
	} {
		if !strings.Contains(string(content), fragment) {
			t.Errorf("migration is missing %q", fragment)
		}
	}

	_, sources, byName, _, err := buildMigrationFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if sources[11].name != filepath.Base(path) || byName[filepath.Base(path)].version != 11 {
		t.Fatalf("unexpected aesthetic migration registration: source=%#v byName=%#v", sources[11], byName[filepath.Base(path)])
	}
}
