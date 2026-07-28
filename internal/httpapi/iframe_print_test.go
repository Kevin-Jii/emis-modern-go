// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：iframe_print_test.go
// 功能说明：验证内嵌页面打印的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/model"
)

// TestIframePrintPermissionRequiresProjectQueryBit 验证内嵌页面打印权限查询的预期行为、异常边界和回归约束。
func TestIframePrintPermissionRequiresProjectQueryBit(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, iframePrintPermissionModule, authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireIframePrintPermission(httptest.NewRecorder(), user, 12) {
		t.Fatal("iframe print query permission should be accepted")
	}
	denied := httptest.NewRecorder()
	if server.requireIframePrintPermission(denied, user, 13) || denied.Code != http.StatusForbidden {
		t.Fatalf("iframe print permission crossed project boundary: status=%d", denied.Code)
	}
}

// TestIframePrintCapabilityRequiresAuthentication 验证内嵌页面打印能力状态认证的预期行为、异常边界和回归约束。
func TestIframePrintCapabilityRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/not-menu-iframe-print/capability", strings.NewReader("")))
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected iframe print authentication response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
