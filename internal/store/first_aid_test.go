package store

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirstAidMigrationKeepsAppliedChecksumAndHistoricalPermissions(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "075_first_aid_web.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"first_aid_dynamic_forms", "first_aid_dynamic_form_records",
		"FIRST_AID_APP", "FIRST_AID_FORM_DESIGN", "FIRST_AID_FORM_RECORD",
		"version", "project_id", "role_menu_permissions",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("first aid migration is missing %q", required)
		}
	}
	const appliedChecksum = "5c502f6dc0a4b5a752a3f1afb38ba32cdc8ffaa382a42d016081442fd57fefcd"
	if checksum := fmt.Sprintf("%x", sha256.Sum256(content)); checksum != appliedChecksum {
		t.Fatalf("applied migration 075 must remain immutable: got %s", checksum)
	}
}

func TestFirstAidAndDynamicFormProjectsMigrationDefinesIndependentProjects(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "077_first_aid_dynamic_form_projects.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"急救中心", "first-aid-web", "http://127.0.0.1:8711",
		"动态表单平台", "dynamic-form-web", "http://127.0.0.1:8712",
		"FIRST_AID_FORM_DESIGN", "FIRST_AID_FORM_RECORD",
		"DYNAMIC_FORM_DESIGNER", "DYNAMIC_FORM_RECORD", "campus_projects",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("project migration is missing %q", required)
		}
	}
}
