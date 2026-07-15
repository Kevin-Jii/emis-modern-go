package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoordinationMigrationDefinesNestedProjectBoundary(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "010_mass_casualty_coordinations.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS mass_casualty_coordinations",
		"project_id BIGINT NOT NULL",
		"event_id BIGINT NOT NULL",
		"department_id BIGINT NOT NULL DEFAULT 0",
		"owner_user_id BIGINT NOT NULL DEFAULT 0",
		"version BIGINT NOT NULL DEFAULT 1",
		"CONSTRAINT fk_mass_coordination_event FOREIGN KEY (event_id, project_id)",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("coordination migration is missing %q", required)
		}
	}
}
