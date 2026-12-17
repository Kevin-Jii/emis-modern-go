// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：room_observation_test.go
// 功能说明：验证抢救留观的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package roomstore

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

// TestRoomObservationMigrationDefinesScopedVersionedBedsWithoutClinicalSeeds 验证抢救留观数据库迁移床位临床的预期行为、异常边界和回归约束。
func TestRoomObservationMigrationDefinesScopedVersionedBedsWithoutClinicalSeeds(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "047_room_observation.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS room_observation_beds", "project_id BIGINT NOT NULL",
		"FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq)",
		"status IN ('ACTIVE', 'DELETED')", "version BIGINT NOT NULL DEFAULT 1",
		"UNIQUE KEY uk_room_observation_bed_patient (project_id, emg_seq)",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("room observation migration is missing %q", required)
		}
	}
	if strings.Contains(strings.ToUpper(sqlText), "INSERT INTO ROOM_OBSERVATION_BEDS") {
		t.Fatal("room observation migration must not seed fake bed or patient assignments")
	}
}

// TestRoomObservationInventoryMigrationBackfillsOnlyPersistedPatientBeds 验证抢救留观库存数据库迁移患者床位的预期行为、异常边界和回归约束。
func TestRoomObservationInventoryMigrationBackfillsOnlyPersistedPatientBeds(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "056_room_observation_bed_inventory.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"uk_room_observation_bed_project_type_num", "INSERT IGNORE INTO room_observation_beds",
		"FROM patients", "lg_bed_nam", "lq_bed_nam", "emg_bed", "fss_bed_nam", "frlg_bed_nam",
		"TRIM(COALESCE", "SELECT DISTINCT",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("real bed inventory migration is missing %q", required)
		}
	}
	upper := strings.ToUpper(sqlText)
	if strings.Contains(upper, "INSERT INTO ROOM_OBSERVATION_BEDS VALUES") || strings.Contains(upper, "BED_NUM) VALUES") {
		t.Fatal("bed inventory migration must not contain fixed or simulated bed rows")
	}
}

// TestRoomObservationApplicationMigrationRegistersBedCards 验证抢救留观应用数据库迁移床位就诊卡的预期行为、异常边界和回归约束。
func TestRoomObservationApplicationMigrationRegistersBedCards(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "061_room_observation_application.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'observation-room'", "'留观病区'", "'/observation-room/bed-cards'",
		"'observation-room-bed-cards'", "'床位卡'", "'MENU_ROOM_OBSERVATION'",
		"'observation-room'", "navigation_visible", "patient_context_required",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("room observation application migration is missing %q", required)
		}
	}
	for _, forbidden := range []string{"src/views", ".vue'"} {
		if strings.Contains(sqlText, forbidden) {
			t.Fatalf("room observation application migration contains executable component path %q", forbidden)
		}
	}
}

// TestRoomObservationWaitingWhereAppliesPatientScopeAndExcludesAssignments 验证抢救留观筛选条件患者数据范围的预期行为、异常边界和回归约束。
func TestRoomObservationWaitingWhereAppliesPatientScopeAndExcludesAssignments(t *testing.T) {
	user := model.User{ID: 7, ProjectDataScopes: map[int64][]model.DataScopeGrant{
		12: {{Scope: "SELF"}, {Scope: "DEPARTMENT", DepartmentIDs: []int64{20}}},
	}}
	where, args := roomObservationWaitingWhere(user, 12, model.PatientListQuery{CstNam: "张"})
	joined := strings.Join(where, " AND ")
	for _, required := range []string{
		"project_id = ?", "owner_user_id = ?", "department_id IN (?)",
		"cst_dsp_cod IN ('6','11')", "NOT EXISTS", "room_observation_beds",
		"state='TRIAGED'", "lq_bed_nam=''", "lg_bed_nam=''", "bed_num=''", "emg_bed=''",
	} {
		if !strings.Contains(joined, required) {
			t.Fatalf("waiting query lost %q: %s", required, joined)
		}
	}
	if len(args) != 4 || args[0] != int64(12) {
		t.Fatalf("unexpected scoped waiting arguments: %#v", args)
	}
}

// TestRoomObservationPatientSequenceWhereDeniesUnscopedUser 验证抢救留观患者筛选条件用户的预期行为、异常边界和回归约束。
func TestRoomObservationPatientSequenceWhereDeniesUnscopedUser(t *testing.T) {
	where, args := roomObservationPatientSequenceWhere(model.User{}, 12, []int64{9, 10})
	joined := strings.Join(where, " AND ")
	if !strings.Contains(joined, "project_id=?") || !strings.Contains(joined, "emg_seq IN (?,?)") || !strings.Contains(joined, "1 = 0") {
		t.Fatalf("patient lookup must retain project and data scope: %s", joined)
	}
	if len(args) != 3 {
		t.Fatalf("unexpected patient lookup arguments: %#v", args)
	}
}

type failingRoomObservationAuditExecutor struct{ called bool }

// ExecContext 执行上下文，并保持调用方约定的输入、输出和错误边界。
func (executor *failingRoomObservationAuditExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	executor.called = true
	return nil, errors.New("audit unavailable")
}

// QueryRowContext 执行查询上下文，并保持调用方约定的输入、输出和错误边界。
func (*failingRoomObservationAuditExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

// TestRoomObservationAuditFailureIsReturnedToTransactionCaller 验证抢救留观审计事务的预期行为、异常边界和回归约束。
func TestRoomObservationAuditFailureIsReturnedToTransactionCaller(t *testing.T) {
	executor := &failingRoomObservationAuditExecutor{}
	err := writeRoomObservationAudit(context.Background(), executor, model.User{ID: 7, Username: "nurse"}, model.RoomObservationAuditEvent{
		Module: model.RoomObservationPermissionModule, Action: "move", Method: "PUT", Path: "/beds/2/assignment",
	}, map[string]any{"bedId": 2})
	if err == nil || !executor.called {
		t.Fatalf("audit failure must abort the surrounding transaction: called=%v err=%v", executor.called, err)
	}
}

// TestRoomObservationMutationsKeepAuditInsideTransaction 验证抢救留观变更审计事务的预期行为、异常边界和回归约束。
func TestRoomObservationMutationsKeepAuditInsideTransaction(t *testing.T) {
	content, err := os.ReadFile("room_observation.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)
	for _, method := range []string{
		"CreateRoomObservationBedAudited", "UpdateRoomObservationBedAudited", "DeleteRoomObservationBedAudited",
		"MoveRoomObservationPatient", "ClearRoomObservationBed",
	} {
		start := strings.Index(source, "func (s *Store) "+method)
		if start < 0 {
			t.Fatalf("missing %s", method)
		}
		rest := source[start:]
		end := strings.Index(rest[1:], "\nfunc ")
		if end >= 0 {
			rest = rest[:end+1]
		}
		for _, required := range []string{"BeginTx", "writeRoomObservationAudit(ctx, tx", "tx.Commit"} {
			if !strings.Contains(rest, required) {
				t.Fatalf("%s must mutate and audit in one transaction; missing %s", method, required)
			}
		}
	}
}
