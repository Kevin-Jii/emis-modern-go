// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：imitate_login_test.go
// 功能说明：验证模拟登录的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestImitateLoginAvailabilityIsExplicitAndContainsNoResultData 验证模拟登录数据的预期行为、异常边界和回归约束。
func TestImitateLoginAvailabilityIsExplicitAndContainsNoResultData(t *testing.T) {
	availability, err := (&Store{}).ImitateLoginAvailability(context.Background(), 101)
	if err != nil {
		t.Fatal(err)
	}
	if availability.ProjectID != 101 || availability.Status != "unavailable" || availability.ErrorCode != "NOT_IMPLEMENTED" {
		t.Fatalf("unexpected unavailable boundary: %+v", availability)
	}
	if len(availability.MissingContracts) != 3 {
		t.Fatalf("missing contract evidence: %+v", availability.MissingContracts)
	}
	encoded, err := json.Marshal(availability)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"password", "accessToken", "patientNumber", "visitCard", "targetUrl", "redirectUrl"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("availability must not expose %q: %s", forbidden, encoded)
		}
	}
}

type imitateLoginAuditExecutor struct {
	called bool
	args   []any
	err    error
}

// ExecContext 执行上下文，并保持调用方约定的输入、输出和错误边界。
func (executor *imitateLoginAuditExecutor) ExecContext(_ context.Context, _ string, args ...any) (sql.Result, error) {
	executor.called = true
	executor.args = args
	return nil, executor.err
}

// QueryRowContext 执行查询上下文，并保持调用方约定的输入、输出和错误边界。
func (*imitateLoginAuditExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

// TestImitateLoginAuditContainsOnlySafeOutcomeMetadata 验证模拟登录审计去向元数据的预期行为、异常边界和回归约束。
func TestImitateLoginAuditContainsOnlySafeOutcomeMetadata(t *testing.T) {
	executor := &imitateLoginAuditExecutor{}
	event := ImitateLoginAuditEvent{
		ProjectID: 101,
		Outcome:   ImitateLoginAuditContractUnavailable,
		Method:    "POST",
		Path:      "/api/v1/projects/101/not-menu-imitate-login/entry",
		IP:        "127.0.0.1:1234",
	}
	err := writeImitateLoginAudit(context.Background(), executor, model.User{ID: 9, Username: "operator"}, event)
	if err != nil {
		t.Fatal(err)
	}
	if !executor.called || len(executor.args) != 8 {
		t.Fatalf("audit insert was not executed correctly: called=%v args=%#v", executor.called, executor.args)
	}
	if executor.args[2] != ImitateLoginModuleCode || executor.args[3] != ImitateLoginAuditContractUnavailable {
		t.Fatalf("unexpected audit module/action: %#v", executor.args)
	}
	detail, ok := executor.args[7].([]byte)
	if !ok {
		t.Fatalf("audit detail must be encoded JSON: %T", executor.args[7])
	}
	var metadata map[string]any
	if err := json.Unmarshal(detail, &metadata); err != nil {
		t.Fatal(err)
	}
	if len(metadata) != 5 || metadata["projectId"] != float64(101) || metadata["outcome"] != ImitateLoginAuditContractUnavailable {
		t.Fatalf("unexpected audit detail: %#v", metadata)
	}
	for _, forbidden := range []string{"employeeNo", "visitCard", "patientNumber", "systemId", "password", "token", "url"} {
		if strings.Contains(string(detail), forbidden) {
			t.Fatalf("audit detail leaked %q: %s", forbidden, detail)
		}
	}
}

// TestImitateLoginAuditFailureIsReturned 验证模拟登录审计的预期行为、异常边界和回归约束。
func TestImitateLoginAuditFailureIsReturned(t *testing.T) {
	executor := &imitateLoginAuditExecutor{err: errors.New("audit insert failed")}
	err := writeImitateLoginAudit(context.Background(), executor, model.User{}, ImitateLoginAuditEvent{
		ProjectID: 101,
		Outcome:   ImitateLoginAuditPermissionDenied,
		Method:    "POST",
		Path:      "/api/v1/projects/101/not-menu-imitate-login/entry",
	})
	if !executor.called || err == nil {
		t.Fatalf("audit failure must be propagated: called=%v err=%v", executor.called, err)
	}
}

// TestImitateLoginAuditRejectsUntrustedMetadata 验证模拟登录审计元数据的预期行为、异常边界和回归约束。
func TestImitateLoginAuditRejectsUntrustedMetadata(t *testing.T) {
	executor := &imitateLoginAuditExecutor{}
	err := writeImitateLoginAudit(context.Background(), executor, model.User{}, ImitateLoginAuditEvent{
		ProjectID: 101,
		Outcome:   "employeeNo=secret",
		Method:    "POST",
	})
	if err == nil || executor.called {
		t.Fatalf("untrusted audit outcome must be rejected before insert: called=%v err=%v", executor.called, err)
	}
}

// TestImitateLoginMigrationRegistersProtectedCustomPermission 验证模拟登录数据库迁移权限的预期行为、异常边界和回归约束。
func TestImitateLoginMigrationRegistersProtectedCustomPermission(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "019_seed_not_menu_imitate_login.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{"IMITATE_LOGIN", "ENTRY", "menu_type = 'F'", "not-menu-imitate-login", "CONCAT(p.project_id, ':IMITATE_LOGIN:ENTRY')"} {
		if !strings.Contains(sql, required) {
			t.Fatalf("migration missing %q", required)
		}
	}
}
