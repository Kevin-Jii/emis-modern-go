// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：mass_casualty_test.go
// 功能说明：验证群伤的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triageapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestMassCasualtyPermissionAcceptsEitherInjuryModule 验证群伤权限模块的预期行为、异常边界和回归约束。
func TestMassCasualtyPermissionAcceptsEitherInjuryModule(t *testing.T) {
	server := &Server{}
	for _, module := range massCasualtyPermissionModules {
		user := model.User{ProjectPermissions: map[int64][]string{
			12: {authz.BusinessCode(12, module, authz.PermissionMaskCode(authz.PermQuery|authz.PermCreate|authz.PermUpdate|authz.PermDelete))},
		}}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
			if !server.requireMassCasualtyPermission(httptest.NewRecorder(), user, 12, method) {
				t.Fatalf("module %s should authorize %s", module, method)
			}
		}
	}
}

// TestMassCasualtyPermissionSeparatesProjectsAndBits 验证群伤权限项目的预期行为、异常边界和回归约束。
func TestMassCasualtyPermissionSeparatesProjectsAndBits(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, "PRE_TRIAGE_INJURY", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	for _, test := range []struct {
		projectID int64
		method    string
	}{
		{projectID: 13, method: http.MethodGet},
		{projectID: 12, method: http.MethodPost},
	} {
		response := httptest.NewRecorder()
		if server.requireMassCasualtyPermission(response, user, test.projectID, test.method) {
			t.Fatalf("unexpected permission for project=%d method=%s", test.projectID, test.method)
		}
		if response.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", response.Code)
		}
	}
}

// TestMassCasualtyPathMethodsUseRESTSemantics 验证群伤REST的预期行为、异常边界和回归约束。
func TestMassCasualtyPathMethodsUseRESTSemantics(t *testing.T) {
	if !massCasualtyPathAllowsMethod(0, http.MethodGet) || !massCasualtyPathAllowsMethod(0, http.MethodPost) {
		t.Fatal("collection must support GET and POST")
	}
	if !massCasualtyPathAllowsMethod(9, http.MethodPut) || !massCasualtyPathAllowsMethod(9, http.MethodDelete) {
		t.Fatal("detail must support PUT and DELETE")
	}
	if massCasualtyPathAllowsMethod(9, http.MethodPost) || massCasualtyPathAllowsMethod(0, http.MethodDelete) {
		t.Fatal("legacy all-POST semantics must not leak into the REST resource")
	}
}

// TestMassCasualtyMemberPathMethodsUsePartialUpdateSemantics 验证群伤成员更新的预期行为、异常边界和回归约束。
func TestMassCasualtyMemberPathMethodsUsePartialUpdateSemantics(t *testing.T) {
	if !massCasualtyMemberPathAllowsMethod(0, http.MethodGet) {
		t.Fatal("member collection must support GET")
	}
	if !massCasualtyMemberPathAllowsMethod(9, http.MethodPatch) || !massCasualtyMemberPathAllowsMethod(9, http.MethodDelete) {
		t.Fatal("member detail must support PATCH and DELETE")
	}
	if massCasualtyMemberPathAllowsMethod(9, http.MethodPost) || massCasualtyMemberPathAllowsMethod(0, http.MethodPost) {
		t.Fatal("unreviewed legacy POST semantics must not leak into member resources")
	}
}
