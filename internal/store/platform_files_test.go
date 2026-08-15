package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlatformFileMigrationAddsProjectScopedEvidenceFields(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "083_platform_file_service.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"ADD COLUMN project_id BIGINT",
		"ADD COLUMN sha256 CHAR(64)",
		"ADD COLUMN purpose VARCHAR(64)",
		"ADD COLUMN file_status VARCHAR(24)",
		"ADD COLUMN upload_token_hash CHAR(64)",
		"ADD COLUMN version BIGINT",
		"idx_files_project_status (project_id, file_status, file_id)",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("platform file migration is missing %q", required)
		}
	}
	if strings.Contains(strings.ToUpper(sqlText), "FOREIGN KEY") {
		t.Fatal("platform file metadata must not create a cross-service foreign key")
	}
}
