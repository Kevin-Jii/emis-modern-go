// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：not_menu_permission_test.go
// 功能说明：验证非菜单权限的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestNotMenuPermissionModuleAvailabilityDoesNotClaimProjectAuthorization 验证非菜单权限模块授权的预期行为、异常边界和回归约束。
func TestNotMenuPermissionModuleAvailabilityDoesNotClaimProjectAuthorization(t *testing.T) {
	availability := NotMenuPermissionModuleAvailability()
	if availability.ProjectID != 0 || availability.CapabilityScope != "module" || availability.ProjectAccessRequired {
		t.Fatalf("global capability made a project claim: %+v", availability)
	}
	if availability.BusinessAuthorizationEstablished || availability.RedirectSupported || availability.LegacyQueryContextTrusted {
		t.Fatalf("unsafe legacy behavior was advertised: %+v", availability)
	}
	if availability.Status != "unavailable" || availability.ErrorCode != "MODULE_UNAVAILABLE" {
		t.Fatalf("unavailable boundary is not explicit: %+v", availability)
	}
}

// TestNotMenuPermissionProjectAvailabilityIsCapabilityOnly 验证非菜单权限能力状态的预期行为、异常边界和回归约束。
func TestNotMenuPermissionProjectAvailabilityIsCapabilityOnly(t *testing.T) {
	availability := NotMenuPermissionProjectAvailability(101)
	if availability.ProjectID != 101 || availability.CapabilityScope != "project" || !availability.ProjectAccessRequired {
		t.Fatalf("unexpected project capability boundary: %+v", availability)
	}
	if availability.BusinessAuthorizationEstablished || availability.RedirectSupported {
		t.Fatalf("project inspection must not imply a business action or redirect: %+v", availability)
	}
	if len(availability.LegacyClientBehavior) != 5 || len(availability.MissingContracts) != 4 {
		t.Fatalf("legacy evidence is incomplete: %+v", availability)
	}

	encoded, err := json.Marshal(availability)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"redirectUrl", "targetUrl", "menuDTO", "buttonList", "accessToken"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("capability payload exposed forbidden field %q: %s", forbidden, encoded)
		}
	}
}

// TestNotMenuPermissionAvailabilityReturnsIndependentEvidence 验证非菜单权限的预期行为、异常边界和回归约束。
func TestNotMenuPermissionAvailabilityReturnsIndependentEvidence(t *testing.T) {
	first := NotMenuPermissionProjectAvailability(101)
	first.LegacyClientBehavior[0] = "mutated"
	first.MissingContracts[0] = "mutated"

	second := NotMenuPermissionProjectAvailability(202)
	if second.ProjectID != 202 || second.LegacyClientBehavior[0] != "copy_query_values_to_client_state" || second.MissingContracts[0] != "trusted_legacy_identity_handoff" {
		t.Fatalf("capability evidence leaked across projects or callers: %+v", second)
	}
}
