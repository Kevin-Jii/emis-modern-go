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

func TestEmergencyCoordinationMigrationDefinesClinicalRecordsWithoutSeedData(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "074_emergency_coordination.sql"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS emergency_coordination_records",
		"CREATE TABLE IF NOT EXISTS emergency_coordination_events",
		"fk_emergency_coordination_patient", "details JSON NOT NULL", "version BIGINT NOT NULL",
		"EMERGENCY_FLOW", "EMERGENCY_TRIAGE_QUEUE", "EMERGENCY_PATHWAY",
		"EMERGENCY_CRITICAL_VALUE", "EMERGENCY_RESUSCITATION", "EMERGENCY_DISPOSITION",
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("migration is missing %q", required)
		}
	}
	if strings.Contains(text, "INSERT INTO emergency_coordination_records") || strings.Contains(text, "INSERT INTO emergency_coordination_events") {
		t.Fatal("migration must not seed synthetic clinical records")
	}
}

func TestEmergencyCoordinationScopeUsesRecordOwnerAndDepartment(t *testing.T) {
	user := model.User{ID: 9, ProjectDataScopes: map[int64][]model.DataScopeGrant{
		12: {{Scope: "SELF"}, {Scope: "CUSTOM", DepartmentIDs: []int64{31, 32}}},
	}}
	where := []string{"r.project_id=?"}
	args := []any{int64(12)}
	appendEmergencyRecordScope(&where, &args, user, 12)
	joined := strings.Join(where, " AND ")
	if !strings.Contains(joined, "r.owner_user_id=?") || !strings.Contains(joined, "r.department_id IN (?,?)") {
		t.Fatalf("record scope was not applied: %s", joined)
	}
	if len(args) != 4 || args[1] != int64(9) || args[2] != int64(31) || args[3] != int64(32) {
		t.Fatalf("scope arguments are incorrect: %#v", args)
	}
}

type emergencyAuditFailingExecutor struct{}

func (emergencyAuditFailingExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errors.New("audit unavailable")
}

func (emergencyAuditFailingExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return &sql.Row{}
}

func TestEmergencyCoordinationAuditFailureIsReturned(t *testing.T) {
	err := writeEmergencyCoordinationAudit(context.Background(), emergencyAuditFailingExecutor{},
		model.User{ID: 7, Username: "doctor"}, model.EmergencyCoordinationAuditEvent{
			Module: model.EmergencyFlowModule, Action: "update", Detail: "更新患者流转",
		}, map[string]any{"recordId": int64(8)})
	if err == nil || !strings.Contains(err.Error(), "audit unavailable") {
		t.Fatalf("audit failure must abort the transaction caller: %v", err)
	}
}
