// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：triage_test.go
// 功能说明：验证分诊的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triagestore

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/triage"
)

// TestTriageTimeoutMigrationDefinesProjectIsolationAndVersions 验证分诊超时数据库迁移版本的预期行为、异常边界和回归约束。
func TestTriageTimeoutMigrationDefinesProjectIsolationAndVersions(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "008_triage_timeout_rules.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS triage_timeout_rules",
		"UNIQUE KEY uk_triage_timeout_project_level (project_id, triage_level_code)",
		"department_id BIGINT NOT NULL DEFAULT 0",
		"owner_user_id BIGINT NOT NULL DEFAULT 0",
		"version BIGINT NOT NULL DEFAULT 1",
		"WHERE existing.rule_id IS NULL",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("triage timeout migration is missing %q", required)
		}
	}
}

// TestTriageGradeMenuSeedMapsSharedReminderPermission 验证分诊评分菜单提醒权限的预期行为、异常边界和回归约束。
func TestTriageGradeMenuSeedMapsSharedReminderPermission(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "014_seed_triage_grade_menu.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'pre-triage/grade'",
		"'PRE_TRIAGE_REMINDER'",
		"':PRE_TRIAGE_REMINDER:0000'",
		"menu-pre-examination-triage/pre-triage-grade/index.vue",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("triage grade menu seed is missing %q", required)
		}
	}
}

type triageAuditFailingExecutor struct {
	called bool
}

// ExecContext 执行上下文，并保持调用方约定的输入、输出和错误边界。
func (e *triageAuditFailingExecutor) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	e.called = true
	return nil, errors.New("audit insert failed")
}

// QueryRowContext 执行查询上下文，并保持调用方约定的输入、输出和错误边界。
func (*triageAuditFailingExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

// TestTriageAuditFailureReturnsToTransactionCaller 验证分诊审计事务的预期行为、异常边界和回归约束。
func TestTriageAuditFailureReturnsToTransactionCaller(t *testing.T) {
	executor := &triageAuditFailingExecutor{}
	err := writeTriageAudit(context.Background(), executor, model.User{ID: 8, Username: "nurse"}, triage.AuditEvent{
		Module: "PRE_TRIAGE_REMINDER", Action: "update", Method: "PUT", Path: "/api/v1/projects/12/triage/timeout-rules",
	}, map[string]any{"triageLevelCodes": []string{"0"}})
	if err == nil || !executor.called {
		t.Fatalf("audit failure must abort the rule transaction: called=%v err=%v", executor.called, err)
	}
}
