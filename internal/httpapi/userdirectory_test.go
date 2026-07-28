// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：userdirectory_test.go
// 功能说明：验证HTTP 接口层的业务行为、异常边界和兼容约束。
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

// TestUserReferencePermissionKeepsProjectBoundary 验证用户引用数据权限的预期行为、异常边界和回归约束。
func TestUserReferencePermissionKeepsProjectBoundary(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		101: {authz.BusinessCode(101, "OBSERVATION", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireUserReferencePermission(httptest.NewRecorder(), user, 101) {
		t.Fatal("same-project query permission should allow the staff selector")
	}
	denied := httptest.NewRecorder()
	if server.requireUserReferencePermission(denied, user, 202) {
		t.Fatal("staff selector permission must not cross project boundaries")
	}
	if denied.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden response, got %d", denied.Code)
	}
}
