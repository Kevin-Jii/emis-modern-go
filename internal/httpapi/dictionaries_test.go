// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：dictionaries_test.go
// 功能说明：验证字典的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestDictionaryPermissionAcceptsAnyProjectQueryBit 验证字典权限查询的预期行为、异常边界和回归约束。
func TestDictionaryPermissionAcceptsAnyProjectQueryBit(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		101: {authz.BusinessCode(101, "TRIAGE", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireDictionaryPermission(httptest.NewRecorder(), user, 101) {
		t.Fatal("shared reference data should be available to an authorized project page")
	}
	denied := httptest.NewRecorder()
	if server.requireDictionaryPermission(denied, user, 202) {
		t.Fatal("dictionary permission must not cross project boundaries")
	}
	if denied.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden response, got %d", denied.Code)
	}
}
