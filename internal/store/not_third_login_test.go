// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：not_third_login_test.go
// 功能说明：验证第三方登录的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestNotThirdLoginMigrationRegistersProtectedCustomPermission 验证第三方登录数据库迁移权限的预期行为、异常边界和回归约束。
func TestNotThirdLoginMigrationRegistersProtectedCustomPermission(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "022_seed_not_third_login.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(content)
	for _, required := range []string{"NOT_THIRD_LOGIN", "ENTRY", "menu_type = 'F'", "not-third-login"} {
		if !strings.Contains(sql, required) {
			t.Fatalf("migration missing %q", required)
		}
	}
}

// TestNotThirdLoginAvailabilityNamesBothBlockingContracts 验证第三方登录契约的预期行为、异常边界和回归约束。
func TestNotThirdLoginAvailabilityNamesBothBlockingContracts(t *testing.T) {
	availability, err := (&Store{}).NotThirdLoginAvailability(context.Background(), 101)
	if err != nil {
		t.Fatal(err)
	}
	if availability.ProjectID != 101 || availability.ModuleCode != NotThirdLoginModuleCode || availability.Status != "UNAVAILABLE" {
		t.Fatalf("unexpected unavailable contract: %+v", availability)
	}
	if availability.ExternalIdentityAdapterConfigured || availability.TargetAllowlistConfigured || availability.EntryReturned {
		t.Fatalf("unverified dependencies must never report a usable entry: %+v", availability)
	}
	wanted := map[string]bool{
		"verified_external_identity_adapter": false,
		"project_scoped_target_allowlist":    false,
	}
	for _, missing := range availability.MissingContracts {
		if _, ok := wanted[missing]; ok {
			wanted[missing] = true
		}
	}
	for contract, found := range wanted {
		if !found {
			t.Fatalf("missing contract evidence %q", contract)
		}
	}
	encoded, err := json.Marshal(availability)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"redirectUrl", "token", "password", "patient"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("unavailable payload exposed forbidden field %q: %s", forbidden, encoded)
		}
	}
}

// TestUnavailableNotThirdLoginContractDoesNotShareMutableEvidence 验证不可用状态第三方登录契约的预期行为、异常边界和回归约束。
func TestUnavailableNotThirdLoginContractDoesNotShareMutableEvidence(t *testing.T) {
	first := UnavailableNotThirdLoginContract(101)
	first.MissingContracts[0] = "mutated"
	second := UnavailableNotThirdLoginContract(202)
	if second.ProjectID != 202 || second.MissingContracts[0] != "verified_external_identity_adapter" {
		t.Fatalf("contract evidence leaked between projects: %+v", second)
	}
}

// TestNotThirdLoginAuditRequiresRealStorageAndSafeEvent 验证第三方登录审计事件的预期行为、异常边界和回归约束。
func TestNotThirdLoginAuditRequiresRealStorageAndSafeEvent(t *testing.T) {
	event := model.NotThirdLoginAuditEvent{
		ProjectID:      101,
		Outcome:        model.NotThirdLoginOutcomeContractUnavailable,
		IdentitySource: "authenticated_session",
	}
	err := (&Store{}).WriteNotThirdLoginAudit(context.Background(), model.User{ID: 1, Username: "operator"}, event, "POST", "/entry", "127.0.0.1")
	if !errors.Is(err, ErrNotThirdLoginAuditUnavailable) {
		t.Fatalf("missing audit database must fail explicitly: %v", err)
	}
	event.TargetReturned = true
	if err := (&Store{}).WriteNotThirdLoginAudit(context.Background(), model.User{}, event, "POST", "/entry", ""); err == nil || errors.Is(err, ErrNotThirdLoginAuditUnavailable) {
		t.Fatalf("unsafe event must fail validation before storage: %v", err)
	}
}
