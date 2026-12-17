// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：pre_triage_test.go
// 功能说明：验证预检分诊的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triageapi

import (
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestPreTriagePermissionSeparatesReadAndCreate 验证预检分诊权限新增的预期行为、异常边界和回归约束。
func TestPreTriagePermissionSeparatesReadAndCreate(t *testing.T) {
	server := &Server{}
	readUser := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.PreTriagePermissionModule, authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requirePreTriagePermission(httptest.NewRecorder(), readUser, 12, authz.PermQuery) {
		t.Fatal("query permission should allow pre-triage reads")
	}
	response := httptest.NewRecorder()
	if server.requirePreTriagePermission(response, readUser, 12, authz.PermCreate) {
		t.Fatal("query-only permission must not allow registration creation")
	}
	if response.Code != 403 {
		t.Fatalf("expected 403 for missing create permission, got %d", response.Code)
	}
}

// TestPreTriagePermissionAllowsProjectAdministrator 验证预检分诊权限的预期行为、异常边界和回归约束。
func TestPreTriagePermissionAllowsProjectAdministrator(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectAdmins: map[int64]bool{12: true}}
	if !server.requirePreTriagePermission(httptest.NewRecorder(), user, 12, authz.PermCreate) {
		t.Fatal("project administrator should be allowed to create pre-triage registrations")
	}
}

// TestAppendPreTriageReferenceDefaultsPreservesProjectConfiguration 验证预检分诊引用数据配置的预期行为、异常边界和回归约束。
func TestAppendPreTriageReferenceDefaultsPreservesProjectConfiguration(t *testing.T) {
	dictionaries := map[string][]model.RegistrationEditDictionaryItem{
		"brqx": {{TypeCode: "BRQX", InfoCode: "HOSPITAL", Info: "院内自定义去向"}},
	}
	appendPreTriageReferenceDefaults(dictionaries)
	if len(dictionaries["brqx"]) != 1 || dictionaries["brqx"][0].Info != "院内自定义去向" {
		t.Fatalf("project destination configuration was overwritten: %#v", dictionaries["brqx"])
	}
	if len(dictionaries["qxcd"]) != 4 || len(dictionaries["yszt"]) != 4 {
		t.Fatalf("missing fixed clinical fallback values: %#v", dictionaries)
	}
}
