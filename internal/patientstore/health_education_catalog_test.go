package patientstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHealthEducationCatalogMaintenanceUsesExistingItemTable(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("health_education_catalog.go"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"patient_health_education_items",
		"item_no",
		"parent_no",
		"item_name",
		"spell_code",
		"enable_state",
		"show_order",
		"content",
		"remark",
		"version=version+1",
		"INSERT INTO audit_logs",
	} {
		if required == "INSERT INTO audit_logs" {
			if !strings.Contains(sqlText, "writePatientOperationAudit") {
				t.Fatal("catalog writes must persist audit in the same transaction")
			}
			continue
		}
		if !strings.Contains(sqlText, required) {
			t.Fatalf("catalog maintenance store is missing %q", required)
		}
	}
	if strings.Contains(sqlText, "CREATE TABLE") {
		t.Fatal("catalog maintenance must reuse the existing item table")
	}
}
