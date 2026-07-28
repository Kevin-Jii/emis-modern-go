// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：server_test.go
// 功能说明：验证服务的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

type fakeCASigner struct{}

// CreateAuthorization 创建授权，并保持调用方约定的输入、输出和错误边界。
func (fakeCASigner) CreateAuthorization(context.Context, integration.SignAuthorizationRequest) (integration.SignAuthorization, error) {
	return integration.SignAuthorization{AuthorizationID: "AUTH-1", Status: "PENDING"}, nil
}

// VerifyAuthorization 验证授权，并保持调用方约定的输入、输出和错误边界。
func (fakeCASigner) VerifyAuthorization(context.Context, string) (integration.SignAuthorization, error) {
	return integration.SignAuthorization{AuthorizationID: "AUTH-1", Status: "VERIFIED"}, nil
}

// Sign 返回固定签名标识，满足 HTTP 服务测试中的电子签名接口。
func (fakeCASigner) Sign(context.Context, integration.SignRequest) (integration.SignatureResult, error) {
	return integration.SignatureResult{SignatureID: "SIGN-1"}, nil
}

// TestSwaggerUIAndOpenAPIDocument 验证OpenAPI文档的预期行为、异常边界和回归约束。
func TestSwaggerUIAndOpenAPIDocument(t *testing.T) {
	handler := New(config.Config{}, nil)

	redirect := httptest.NewRecorder()
	handler.ServeHTTP(redirect, httptest.NewRequest(http.MethodGet, "/swagger", nil))
	if redirect.Code != http.StatusTemporaryRedirect || redirect.Header().Get("Location") != "/swagger/" {
		t.Fatalf("unexpected Swagger redirect: status=%d location=%q", redirect.Code, redirect.Header().Get("Location"))
	}

	ui := httptest.NewRecorder()
	handler.ServeHTTP(ui, httptest.NewRequest(http.MethodGet, "/swagger/", nil))
	if ui.Code != http.StatusOK || !strings.Contains(ui.Body.String(), "/docs/openapi.yaml") {
		t.Fatalf("Swagger UI did not load the OpenAPI document: status=%d", ui.Code)
	}

	document := httptest.NewRecorder()
	handler.ServeHTTP(document, httptest.NewRequest(http.MethodGet, "/docs/openapi.yaml", nil))
	if document.Code != http.StatusOK || !strings.Contains(document.Body.String(), "openapi: 3.0.3") {
		t.Fatalf("OpenAPI document was not served: status=%d", document.Code)
	}
}

// TestChiProjectRouteUsesRealHTTPErrorStatus 验证路由HTTP错误状态的预期行为、异常边界和回归约束。
func TestChiProjectRouteUsesRealHTTPErrorStatus(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/10/patients", nil))
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected project route error: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestDisabledCAAdapterReturnsServiceUnavailable 验证禁用状态适配器服务不可用状态的预期行为、异常边界和回归约束。
func TestDisabledCAAdapterReturnsServiceUnavailable(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/emis/ca/sign/createAuth.json", strings.NewReader("empid=1001")))
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), "EXTERNAL_SYSTEM_UNAVAILABLE") {
		t.Fatalf("unexpected disabled CA response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestCAAdapterCanBeInjectedWithoutProductionMock 验证适配器的预期行为、异常边界和回归约束。
func TestCAAdapterCanBeInjectedWithoutProductionMock(t *testing.T) {
	handler := NewWithAdapters(config.Config{}, nil, integration.Adapters{CA: fakeCASigner{}})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/emis/ca/sign/createAuth.json", strings.NewReader("empid=1001")))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "AUTH-1") {
		t.Fatalf("unexpected fake CA response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestParsePayloadSupportsLegacyFormData 验证旧版兼容表单数据的预期行为、异常边界和回归约束。
func TestParsePayloadSupportsLegacyFormData(t *testing.T) {
	request := httptest.NewRequest("POST", "/cdr/emis/sso/check.json", strings.NewReader("access_token=abc&empid=admin"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	payload, err := parsePayload(request)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Get("access_token") != "abc" || payload.Get("empid") != "admin" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
}

// TestLegacyMenuShape 验证旧版兼容菜单的预期行为、异常边界和回归约束。
func TestLegacyMenuShape(t *testing.T) {
	menus := []model.Menu{
		{ID: 1, ParentID: 0, Name: "急救中心", Path: "emergency", Component: "Layout", MenuType: "M"},
		{ID: 2, ParentID: 1, Name: "患者列表", Path: "patientList", Component: "menu-patient/list", MenuType: "C", Permission: "patient:list"},
	}
	routes := buildLegacyMenus(menus)
	if len(routes) != 1 || routes[0]["path"] != "emergency" {
		t.Fatalf("unexpected routes: %#v", routes)
	}
	children, ok := routes[0]["children"].([]map[string]any)
	if !ok || len(children) != 1 || children[0]["componentType"] != "Import" {
		t.Fatalf("unexpected route children: %#v", routes)
	}
}

// TestRequirePermissionRestrictsCampusConfigurationToSuperAdmin 验证权限配置的预期行为、异常边界和回归约束。
func TestRequirePermissionRestrictsCampusConfigurationToSuperAdmin(t *testing.T) {
	server := &Server{}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/campuses", nil)
	recorder := httptest.NewRecorder()
	delegatedUser := model.User{Username: "operator", Roles: []string{"operator"}, Permissions: []string{"system:campuses:*"}}
	if server.requirePermission(recorder, request, delegatedUser, "campuses", "create") {
		t.Fatal("non-super user must not pass campus configuration authorization")
	}
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-super campus configuration, got %d", recorder.Code)
	}

	superAdmin := model.User{Username: "admin", Roles: []string{"admin"}, ProjectAdmins: map[int64]bool{0: true}}
	if !server.requirePermission(httptest.NewRecorder(), request, superAdmin, "campuses", "create") {
		t.Fatal("super admin should pass campus configuration authorization")
	}
}

// TestProjectFromPayloadIgnoresGeneratedIdentifiers 验证客户端提交的项目编码和系统标识不会覆盖服务端生成值。
func TestProjectFromPayloadIgnoresGeneratedIdentifiers(t *testing.T) {
	project := projectFromPayload(url.Values{
		"code":     {"client-code"},
		"systemId": {"client-system"},
		"name":     {"急诊项目"},
		"baseUrl":  {"https://east.example.test"},
		"enabled":  {"true"},
	})
	if project.Code != "" || project.SystemID != "" {
		t.Fatalf("client identifiers must be ignored: %+v", project)
	}
	if project.Name != "急诊项目" || project.BaseURL != "https://east.example.test" || !project.Enabled {
		t.Fatalf("unexpected mutable project values: %+v", project)
	}
}

// TestPayloadValuesJoinsJSONArraysForBindings 验证JSON的预期行为、异常边界和回归约束。
func TestPayloadValuesJoinsJSONArraysForBindings(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/campuses", strings.NewReader(`{"code":"EAST","projectIds":[12,18]}`))
	request.Header.Set("Content-Type", "application/json")
	values, err := payloadValues(request)
	if err != nil {
		t.Fatal(err)
	}
	if values["projectIds"] != "12,18" {
		t.Fatalf("unexpected project binding values: %q", values["projectIds"])
	}
}

// TestLegacyFreeLoginNeverReturnsDevelopmentPassword 验证旧版兼容登录密码的预期行为、异常边界和回归约束。
func TestLegacyFreeLoginNeverReturnsDevelopmentPassword(t *testing.T) {
	handler := New(config.Config{Auth: config.AuthConfig{DevPassword: "must-not-leak"}}, nil)
	request := httptest.NewRequest(http.MethodPost, "/emis/emrbase/freeLogin.json", strings.NewReader("ygid=admin"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotImplemented {
		t.Fatalf("expected free login to be rejected, got %d: %s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "must-not-leak") || !strings.Contains(response.Body.String(), "NOT_IMPLEMENTED") {
		t.Fatalf("free login leaked credentials or lost structured error: %s", response.Body.String())
	}
}

// TestAuthenticateRequiresExplicitPassword 验证密码的预期行为、异常边界和回归约束。
func TestAuthenticateRequiresExplicitPassword(t *testing.T) {
	server := &Server{config: config.Config{Auth: config.AuthConfig{DevPassword: "must-not-default"}}}
	if _, _, err := server.authenticate(context.Background(), url.Values{"username": {"admin"}}); err == nil {
		t.Fatal("missing password must not fall back to the development password")
	}
}
