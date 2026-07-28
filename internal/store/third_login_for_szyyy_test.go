// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：third_login_for_szyyy_test.go
// 功能说明：验证第三方登录的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

type thirdLoginForSzyyyAuditExecutor struct {
	query string
	args  []any
	err   error
}

// ExecContext 执行上下文，并保持调用方约定的输入、输出和错误边界。
func (executor *thirdLoginForSzyyyAuditExecutor) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	executor.query = query
	executor.args = args
	return thirdLoginForSzyyyAuditResult(1), executor.err
}

// QueryRowContext 执行查询上下文，并保持调用方约定的输入、输出和错误边界。
func (*thirdLoginForSzyyyAuditExecutor) QueryRowContext(context.Context, string, ...any) *sql.Row {
	return nil
}

type thirdLoginForSzyyyAuditResult int64

// LastInsertId 执行标识，并保持调用方约定的输入、输出和错误边界。
func (result thirdLoginForSzyyyAuditResult) LastInsertId() (int64, error) { return int64(result), nil }

// RowsAffected 返回测试桩预设的受影响行数，用于模拟数据库写入结果。
func (result thirdLoginForSzyyyAuditResult) RowsAffected() (int64, error) { return int64(result), nil }

// TestThirdLoginForSzyyyAvailabilityFailsClosed 验证第三方登录的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyAvailabilityFailsClosed(t *testing.T) {
	availability, err := (&Store{}).ThirdLoginForSzyyyAvailability(context.Background(), 101)
	if err != nil {
		t.Fatal(err)
	}
	if availability.ProjectID != 101 || availability.Status != "unavailable" || availability.ErrorCode != "NOT_IMPLEMENTED" {
		t.Fatalf("missing unavailable boundary: %+v", availability)
	}
	if availability.IdentitySource != "authenticated_session" || availability.ClientIdentityAccepted || availability.ExternalIdentityAdapterConfigured {
		t.Fatalf("unsafe identity capability advertised: %+v", availability)
	}
	if len(availability.AllowedHospitalCodes) != 0 || len(availability.AllowedTargets) != 0 || len(availability.MissingContracts) != 4 {
		t.Fatalf("hospital or target boundary was widened: %+v", availability)
	}
	if !strings.Contains(availability.Reason, "上虞中医院") || !strings.Contains(availability.Reason, "宿州市立医院") {
		t.Fatalf("legacy hospital mismatch is not explicit: %s", availability.Reason)
	}

	availability.MissingContracts[0] = "mutated"
	second, err := (&Store{}).ThirdLoginForSzyyyAvailability(context.Background(), 202)
	if err != nil {
		t.Fatal(err)
	}
	if second.ProjectID != 202 || second.MissingContracts[0] != "verified_external_identity_adapter" {
		t.Fatalf("availability state leaked between projects: %+v", second)
	}
}

// TestThirdLoginForSzyyyAvailabilityRejectsInvalidProject 验证第三方登录的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyAvailabilityRejectsInvalidProject(t *testing.T) {
	if _, err := (&Store{}).ThirdLoginForSzyyyAvailability(context.Background(), 0); err == nil {
		t.Fatal("invalid project ID should be rejected")
	}
}

// TestThirdLoginForSzyyyAuditContainsOnlyServerOwnedOutcome 验证第三方登录审计服务去向的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyAuditContainsOnlyServerOwnedOutcome(t *testing.T) {
	executor := &thirdLoginForSzyyyAuditExecutor{}
	err := writeThirdLoginForSzyyyAudit(context.Background(), executor, model.User{ID: 8, Username: "operator"}, ThirdLoginForSzyyyAuditEvent{
		ProjectID: 101,
		Outcome:   ThirdLoginForSzyyyAuditContractUnavailable,
		Method:    http.MethodPost,
		Path:      "/api/v1/projects/101/third-login-for-szyyy/entry",
		IP:        "127.0.0.1:1234",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(executor.query, "INSERT INTO audit_logs") || len(executor.args) != 8 {
		t.Fatalf("unexpected audit write: query=%q args=%#v", executor.query, executor.args)
	}
	if executor.args[2] != ThirdLoginForSzyyyModuleCode || executor.args[3] != ThirdLoginForSzyyyAuditContractUnavailable {
		t.Fatalf("unexpected audit classification: %#v", executor.args)
	}
	var detail map[string]any
	if err := json.Unmarshal(executor.args[7].([]byte), &detail); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"clientIdentityAccepted", "hospitalAllowlistMatched", "targetAllowlistMatched", "credentialProduced", "patientDataReturned", "entryReturned"} {
		if value, ok := detail[key]; !ok || value != false {
			t.Fatalf("audit safety flag %q is not false: %#v", key, detail)
		}
	}
	encoded := string(executor.args[7].([]byte))
	for _, forbidden := range []string{"employeeNo", "hospitalCode", "systemId", "password", "patientId", "redirectUrl", "targetUrl"} {
		if strings.Contains(encoded, forbidden) {
			t.Fatalf("audit detail contains forbidden field %q: %s", forbidden, encoded)
		}
	}
}

// TestThirdLoginForSzyyyAuditRejectsInvalidMetadataAndFailures 验证第三方登录审计元数据的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyAuditRejectsInvalidMetadataAndFailures(t *testing.T) {
	valid := ThirdLoginForSzyyyAuditEvent{ProjectID: 101, Outcome: ThirdLoginForSzyyyAuditPayloadRejected, Method: http.MethodPost}
	for name, event := range map[string]ThirdLoginForSzyyyAuditEvent{
		"project": {ProjectID: 0, Outcome: valid.Outcome, Method: valid.Method},
		"outcome": {ProjectID: valid.ProjectID, Outcome: "entry_issued", Method: valid.Method},
		"method":  {ProjectID: valid.ProjectID, Outcome: valid.Outcome, Method: http.MethodGet},
	} {
		t.Run(name, func(t *testing.T) {
			if err := writeThirdLoginForSzyyyAudit(context.Background(), &thirdLoginForSzyyyAuditExecutor{}, model.User{}, event); err == nil {
				t.Fatal("invalid audit metadata should fail")
			}
		})
	}

	want := errors.New("audit unavailable")
	executor := &thirdLoginForSzyyyAuditExecutor{err: want}
	if err := writeThirdLoginForSzyyyAudit(context.Background(), executor, model.User{}, valid); !errors.Is(err, want) {
		t.Fatalf("audit storage failure not propagated: %v", err)
	}
	if err := (*Store)(nil).WriteThirdLoginForSzyyyAudit(context.Background(), model.User{}, valid); err == nil {
		t.Fatal("nil audit store should fail closed")
	}
}

// TestThirdLoginForSzyyyMigrationSeedsEntryPermission 验证第三方登录数据库迁移条目权限的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyMigrationSeedsEntryPermission(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "022_seed_third_login_for_szyyy.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{"THIRD_LOGIN_FOR_SZYYY", "ENTRY", "menu_type = 'F'", "thirdLoginForSzyyy", "third-login-for-szyyy"} {
		if !strings.Contains(sql, required) {
			t.Fatalf("migration missing %q", required)
		}
	}
}
