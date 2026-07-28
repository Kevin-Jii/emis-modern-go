// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：not_menu_iframe_print_test.go
// 功能说明：验证非菜单内嵌页面打印的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestNotMenuIframePrintRouteRegistrationRequiresAuthentication 验证非菜单内嵌页面打印路由登记认证的预期行为、异常边界和回归约束。
func TestNotMenuIframePrintRouteRegistrationRequiresAuthentication(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuIframePrintRoutes)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/not-menu-iframe-print/capability", nil))

	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected unauthenticated capability response: status=%d body=%s", response.Code, response.Body.String())
	}
}

// TestNotMenuIframePrintRouteRegistrationRejectsUnsupportedMethods 验证非菜单内嵌页面打印路由登记的预期行为、异常边界和回归约束。
func TestNotMenuIframePrintRouteRegistrationRejectsUnsupportedMethods(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuIframePrintRoutes)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/not-menu-iframe-print/capability", strings.NewReader(`{"html":"<p>must not be accepted</p>","url":"https://example.test"}`)))

	if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("unsafe capability input was not rejected: status=%d allow=%q body=%s", response.Code, response.Header().Get("Allow"), response.Body.String())
	}
}

// TestNotMenuIframePrintPermissionDoesNotCrossProjects 验证非菜单内嵌页面打印权限项目的预期行为、异常边界和回归约束。
func TestNotMenuIframePrintPermissionDoesNotCrossProjects(t *testing.T) {
	server := &Server{}
	permission := authz.BusinessCode(12, iframePrintPermissionModule, authz.PermissionMaskCode(authz.PermQuery))
	user := model.User{ProjectPermissions: map[int64][]string{12: {permission}}}

	if !server.requireIframePrintPermission(httptest.NewRecorder(), user, 12) {
		t.Fatal("same-project query bit should authorize capability inspection")
	}
	denied := httptest.NewRecorder()
	if server.requireIframePrintPermission(denied, user, 13) {
		t.Fatalf("print capability permission crossed project boundary: status=%d", denied.Code)
	}
}
