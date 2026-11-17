package store

import (
	"emis-unified-go/internal/platformfiles"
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

func TestPlatformFileListSelectOmitsSensitiveColumns(t *testing.T) {
	sqlText := PlatformFileListSelectSQL()
	if !strings.Contains(sqlText, "'' AS object_key") || !strings.Contains(sqlText, "'' AS upload_token_hash") {
		t.Fatalf("list query must not return raw object keys or upload tokens: %s", sqlText)
	}
	if strings.Contains(sqlText, "original_name, object_key") || strings.Contains(sqlText, "uploaded_by, upload_token_hash") {
		t.Fatalf("list query still selects sensitive columns: %s", sqlText)
	}
}

func TestPlatformFileListFiltersEscapeLikeWildcards(t *testing.T) {
	where, args := platformFileListFilters(12, platformfiles.NormalizeFileListQuery(platformfiles.FileListQuery{
		Keyword: `a%b_c\d`, Status: platformfiles.StatusAvailable, Purpose: "SIGNATURE", Page: 1, PageSize: 20,
	}))
	if !strings.Contains(where, "project_id=?") || !strings.Contains(where, "original_name LIKE ? ESCAPE") || !strings.Contains(where, "file_status=?") || !strings.Contains(where, "purpose=?") {
		t.Fatalf("unexpected where clause: %s", where)
	}
	if len(args) != 4 || args[1] != `%a\%b\_c\\d%` {
		t.Fatalf("like argument was not escaped: %#v", args)
	}
	where, args = platformFileListFilters(12, platformfiles.NormalizeFileListQuery(platformfiles.FileListQuery{
		RestrictPurposes: true, AllowedPurposes: []string{"SIGNATURE", "CONSENT_DOCUMENT"}, PageSize: 20,
	}))
	if !strings.Contains(where, "purpose IN (?,?)") || len(args) != 3 {
		t.Fatalf("purpose restriction missing: where=%s args=%#v", where, args)
	}
}
