package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

func TestRegistrationEditMigrationDefinesScopedVersionedAggregate(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "046_registration_edit.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS registration_edit_details",
		"CREATE TABLE IF NOT EXISTS registration_outcomes",
		"FOREIGN KEY (project_id, emg_seq)",
		"REFERENCES patients(project_id, emg_seq)",
		"version BIGINT NOT NULL DEFAULT 1",
		"status IN ('ACTIVE', 'DELETED')",
		"STR_TO_DATE(p.sql_dat",
		"CONCAT(pm.project_id, ':REGISTRATION_EDIT:0000')",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("registration edit migration is missing %q", required)
		}
	}
}

func TestRegistrationEditDictionaryKeysMapLegacyControls(t *testing.T) {
	tests := map[string]string{
		"CST_DSP_COD": "brqx",
		"EMG_FK_COD":  "fenke",
		"CMP_PSN_COD": "psry",
		"NRS_TTBW":    "nrs_ttbw",
	}
	for input, expected := range tests {
		if actual := registrationEditDictionaryKey(input); actual != expected {
			t.Fatalf("%s mapped to %s, want %s", input, actual, expected)
		}
	}
	if validRegistrationEditTypeCode("bad/type") {
		t.Fatal("dictionary type path separators must be rejected")
	}
}

func TestMergeRegistrationEditPatientFieldsUsesCanonicalPatientBoundary(t *testing.T) {
	fields := map[string]any{"cstNam": "stale", "ownerUserId": int64(999), "mewsSco": 3}
	mergeRegistrationEditPatientFields(fields, registrationEditPatient{
		Name: "canonical", VisitCard: "V-1", DepartmentID: 20, OwnerUserID: 7,
	})
	if fields["cstNam"] != "canonical" || fields["vstCad"] != "V-1" || fields["mewsSco"] != 3 {
		t.Fatalf("patient/detail merge crossed the canonical field boundary: %#v", fields)
	}
}

type registrationEditAuditFailingExecutor struct{ called bool }

func (executor *registrationEditAuditFailingExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	executor.called = true
	return nil, errors.New("audit insert failed")
}

func (*registrationEditAuditFailingExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

func TestRegistrationEditAuditFailureIsReturnedToTransactionCaller(t *testing.T) {
	executor := &registrationEditAuditFailingExecutor{}
	err := writeRegistrationEditAudit(context.Background(), executor, model.User{ID: 8, Username: "operator"},
		model.RegistrationEditAuditEvent{
			Module: model.RegistrationEditPermissionModule, Action: "update", Method: "PUT", Path: "/registrations/emg-info",
		}, "registration", 41, 2)
	if !executor.called || err == nil {
		t.Fatalf("audit failure must abort the business transaction: called=%v err=%v", executor.called, err)
	}
}
