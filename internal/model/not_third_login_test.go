// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：not_third_login_test.go
// 功能说明：验证第三方登录的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import "testing"

// TestNotThirdLoginRejectsAllClientSuppliedFields 验证第三方登录全部字段的预期行为、异常边界和回归约束。
func TestNotThirdLoginRejectsAllClientSuppliedFields(t *testing.T) {
	if err := ValidateNotThirdLoginClientFields(nil); err != nil {
		t.Fatalf("empty entry request should be valid: %v", err)
	}
	for _, field := range []string{"employeeNo", "ygdm", "systemId", "hospitalCode", "CanShuZ", "password", "token", "patient", "redirectUrl"} {
		if err := ValidateNotThirdLoginClientFields([]string{field}); err == nil {
			t.Fatalf("client field %q must be rejected", field)
		}
	}
}

// TestNotThirdLoginAuditEventCannotClaimUnsafeSuccess 验证第三方登录审计事件的预期行为、异常边界和回归约束。
func TestNotThirdLoginAuditEventCannotClaimUnsafeSuccess(t *testing.T) {
	valid := NotThirdLoginAuditEvent{
		ProjectID:      101,
		Outcome:        NotThirdLoginOutcomeContractUnavailable,
		IdentitySource: "authenticated_session",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("safe audit event rejected: %v", err)
	}

	for name, invalid := range map[string]NotThirdLoginAuditEvent{
		"project":         {Outcome: NotThirdLoginOutcomeContractUnavailable, IdentitySource: "authenticated_session"},
		"outcome":         {ProjectID: 101, Outcome: "success", IdentitySource: "authenticated_session"},
		"identity source": {ProjectID: 101, Outcome: NotThirdLoginOutcomeContractUnavailable, IdentitySource: "client_payload"},
		"client identity": {ProjectID: 101, Outcome: NotThirdLoginOutcomeContractUnavailable, IdentitySource: "authenticated_session", ClientIdentityAccepted: true},
		"target":          {ProjectID: 101, Outcome: NotThirdLoginOutcomeContractUnavailable, IdentitySource: "authenticated_session", TargetReturned: true},
	} {
		t.Run(name, func(t *testing.T) {
			if err := invalid.Validate(); err == nil {
				t.Fatal("unsafe audit event should be rejected")
			}
		})
	}
}
