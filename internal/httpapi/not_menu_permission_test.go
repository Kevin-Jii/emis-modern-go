// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：not_menu_permission_test.go
// 功能说明：验证非菜单权限的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

// TestNotMenuPermissionRequiresAuthentication 验证非菜单权限认证的预期行为、异常边界和回归约束。
func TestNotMenuPermissionRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/modules/not-menu-permission", nil))

	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("expected an authenticated boundary, got status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestNotMenuPermissionRejectsUnsupportedMethods 验证非菜单权限的预期行为、异常边界和回归约束。
func TestNotMenuPermissionRejectsUnsupportedMethods(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/modules/not-menu-permission", nil))

	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodGet || !strings.Contains(recorder.Body.String(), "METHOD_NOT_ALLOWED") {
		t.Fatalf("expected structured 405 for unsupported method, got status=%d allow=%q body=%s", recorder.Code, recorder.Header().Get("Allow"), recorder.Body.String())
	}
}

// TestNotMenuPermissionAvailabilityIsExplicit 验证非菜单权限的预期行为、异常边界和回归约束。
func TestNotMenuPermissionAvailabilityIsExplicit(t *testing.T) {
	availability := notMenuPermissionAvailability()
	if availability.ModuleCode != "not_menu_permission" || availability.SourcePrefix != "not-menu-permission" {
		t.Fatalf("unexpected module metadata: %+v", availability)
	}
	if availability.Status != "unavailable" || availability.ErrorCode != "MODULE_UNAVAILABLE" {
		t.Fatalf("missing unavailable boundary: %+v", availability)
	}
	if availability.TableName != "emis_not_menu_permission" || availability.LegacyRoute != "/permission" {
		t.Fatalf("unexpected legacy metadata: %+v", availability)
	}
	if availability.CapabilityScope != "module" || availability.BusinessAuthorizationEstablished || availability.RedirectSupported || availability.LegacyQueryContextTrusted {
		t.Fatalf("global capability widened the legacy contract: %+v", availability)
	}
}

// TestNotMenuPermissionModuleRegistrationsDeclareOnlyCapabilityPaths 验证非菜单权限模块登记能力状态的预期行为、异常边界和回归约束。
func TestNotMenuPermissionModuleRegistrationsDeclareOnlyCapabilityPaths(t *testing.T) {
	server := &Server{}
	global := chi.NewRouter()
	server.registerNotMenuPermissionModuleRoute(global)
	project := chi.NewRouter()
	server.registerNotMenuPermissionRoutes(project)

	routes := make(map[string]bool)
	for _, router := range []*chi.Mux{global, project} {
		if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			routes[route] = true
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(routes) != 2 || !routes["/api/v1/modules/not-menu-permission"] || !routes["/not-menu-permission/capability"] {
		t.Fatalf("unexpected not-menu-permission routes: %#v", routes)
	}
}

// TestNotMenuPermissionProjectRouteRequiresAuthentication 验证非菜单权限路由认证的预期行为、异常边界和回归约束。
func TestNotMenuPermissionProjectRouteRequiresAuthentication(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuPermissionRoutes)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/101/not-menu-permission/capability", nil))
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("project capability did not enforce authentication: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestNotMenuPermissionProjectRouteRejectsUnsupportedMethods 验证非菜单权限路由的预期行为、异常边界和回归约束。
func TestNotMenuPermissionProjectRouteRejectsUnsupportedMethods(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuPermissionRoutes)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-menu-permission/capability?permission=101:NOT_MENU_PERMISSION:0001", strings.NewReader(`{"redirect":"/"}`)))
	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodGet || !strings.Contains(recorder.Body.String(), "METHOD_NOT_ALLOWED") {
		t.Fatalf("unsafe project method was not rejected: status=%d allow=%q body=%s", recorder.Code, recorder.Header().Get("Allow"), recorder.Body.String())
	}
}

// TestNotMenuPermissionCapabilityAccessDoesNotCrossProjects 验证非菜单权限能力状态项目的预期行为、异常边界和回归约束。
func TestNotMenuPermissionCapabilityAccessDoesNotCrossProjects(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectRoles: map[int64][]string{101: {"project-member"}}}
	if !server.requireNotMenuPermissionCapabilityAccess(httptest.NewRecorder(), user, 101) {
		t.Fatal("same-project membership should allow capability inspection")
	}
	denied := httptest.NewRecorder()
	if server.requireNotMenuPermissionCapabilityAccess(denied, user, 202) || denied.Code != http.StatusForbidden || !strings.Contains(denied.Body.String(), "PERMISSION_DENIED") {
		t.Fatalf("capability access crossed the server-side project boundary: status=%d body=%s", denied.Code, denied.Body.String())
	}

	clientClaimOnly := model.User{ProjectPermissions: map[int64][]string{
		101: {"101:NOT_MENU_PERMISSION:0001"},
	}}
	denied = httptest.NewRecorder()
	if server.requireNotMenuPermissionCapabilityAccess(denied, clientClaimOnly, 101) || denied.Code != http.StatusForbidden {
		t.Fatalf("a permission-looking value without server-side project membership was accepted: status=%d body=%s", denied.Code, denied.Body.String())
	}
}

// TestNotMenuPermissionProjectRouteRejectsInvalidPathProject 验证非菜单权限路由的预期行为、异常边界和回归约束。
func TestNotMenuPermissionProjectRouteRejectsInvalidPathProject(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuPermissionRoutes)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/not-a-project/not-menu-permission/capability?projectId=101", nil))
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "VALIDATION_ERROR") {
		t.Fatalf("client-reported project ID replaced the path boundary: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestNotMenuPermissionAuthorizedCapabilityStaysUnavailable 验证非菜单权限能力状态不可用状态的预期行为、异常边界和回归约束。
func TestNotMenuPermissionAuthorizedCapabilityStaysUnavailable(t *testing.T) {
	server := &Server{}
	recorder := httptest.NewRecorder()
	server.writeNotMenuPermissionUnavailable(recorder, store.NotMenuPermissionProjectAvailability(101))

	var payload struct {
		Code      int                                 `json:"code"`
		ErrorCode string                              `json:"errorCode"`
		Data      model.NotMenuPermissionAvailability `json:"data"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusNotImplemented || payload.Code != http.StatusNotImplemented || payload.ErrorCode != "MODULE_UNAVAILABLE" {
		t.Fatalf("authorized capability must stop at 501: status=%d payload=%+v", recorder.Code, payload)
	}
	if payload.Data.ProjectID != 101 || payload.Data.BusinessAuthorizationEstablished || payload.Data.RedirectSupported {
		t.Fatalf("501 capability response widened the project contract: %+v", payload.Data)
	}
}
