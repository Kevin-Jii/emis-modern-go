// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：emergency_coordination_test.go
// 功能说明：验证急诊协同的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package coordinationstore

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

// TestEmergencyCoordinationMigrationDefinesClinicalRecordsWithoutSeedData 验证急诊协同数据库迁移临床记录数据的预期行为、异常边界和回归约束。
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

// TestEmergencyCoordinationScopeUsesRecordOwnerAndDepartment 验证急诊协同数据范围记录部门的预期行为、异常边界和回归约束。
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

// ExecContext 执行上下文，并保持调用方约定的输入、输出和错误边界。
func (emergencyAuditFailingExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, errors.New("audit unavailable")
}

// QueryRowContext 执行查询上下文，并保持调用方约定的输入、输出和错误边界。
func (emergencyAuditFailingExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return &sql.Row{}
}

// TestEmergencyCoordinationAuditFailureIsReturned 验证急诊协同审计的预期行为、异常边界和回归约束。
func TestEmergencyCoordinationAuditFailureIsReturned(t *testing.T) {
	err := writeEmergencyCoordinationAudit(context.Background(), emergencyAuditFailingExecutor{},
		model.User{ID: 7, Username: "doctor"}, model.EmergencyCoordinationAuditEvent{
			Module: model.EmergencyFlowModule, Action: "update", Detail: "更新患者流转",
		}, map[string]any{"recordId": int64(8)})
	if err == nil || !strings.Contains(err.Error(), "audit unavailable") {
		t.Fatalf("audit failure must abort the transaction caller: %v", err)
	}
}
