// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：imitate_login_test.go
// 功能说明：验证模拟登录的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

// TestImitateLoginRouteRequiresAuthentication 验证模拟登录路由认证的预期行为、异常边界和回归约束。
func TestImitateLoginRouteRequiresAuthentication(t *testing.T) {
	server := &Server{}
	handler := chi.NewRouter()
	handler.Route("/api/v1/projects/{projectId}", server.registerImitateLoginRoutes)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-menu-imitate-login/entry", strings.NewReader(`{"employeeNo":"admin","visitCard":"V-1","mode":"1","systemId":"SYS-1"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("expected authentication requirement, got status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("sensitive entry responses must not be cached: %#v", recorder.Header())
	}
}

// TestRegisterImitateLoginRoutesMatchesOnlyPost 验证模拟登录路由的预期行为、异常边界和回归约束。
func TestRegisterImitateLoginRoutesMatchesOnlyPost(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerImitateLoginRoutes)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/101/not-menu-imitate-login/entry", nil))
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET must not match the entry route: status=%d body=%s", response.Code, response.Body.String())
	}
}

// TestImitateLoginPermissionRequiresProjectMembershipAndCustomAction 验证模拟登录权限操作的预期行为、异常边界和回归约束。
func TestImitateLoginPermissionRequiresProjectMembershipAndCustomAction(t *testing.T) {
	permission := authz.BusinessCode(101, imitateLoginModule, imitateLoginAction)
	allowed := model.User{
		ProjectRoles:       map[int64][]string{101: {"clinician"}},
		ProjectPermissions: map[int64][]string{101: {permission}},
	}
	if !canEnterImitateLogin(allowed, 101) {
		t.Fatal("same-project membership and ENTRY permission should pass")
	}

	permissionOnly := model.User{ProjectPermissions: map[int64][]string{101: {permission}}}
	if canEnterImitateLogin(permissionOnly, 101) {
		t.Fatal("permission text without project membership must be denied")
	}

	membershipOnly := model.User{ProjectRoles: map[int64][]string{101: {"clinician"}}}
	if canEnterImitateLogin(membershipOnly, 101) {
		t.Fatal("project membership without ENTRY permission must be denied")
	}

	if canEnterImitateLogin(allowed, 202) {
		t.Fatal("ENTRY permission must not cross project boundaries")
	}
}

// TestImitateLoginEmployeeMustMatchAuthenticatedPrincipal 验证模拟登录员工主要信息的预期行为、异常边界和回归约束。
func TestImitateLoginEmployeeMustMatchAuthenticatedPrincipal(t *testing.T) {
	user := model.User{EmployeeNo: "E-100"}
	if !imitateLoginEmployeeMatches(user, model.ImitateLoginEntry{EmployeeNo: "E-100"}) {
		t.Fatal("matching authenticated employee should pass")
	}
	if imitateLoginEmployeeMatches(user, model.ImitateLoginEntry{EmployeeNo: "E-101"}) {
		t.Fatal("a caller must not claim another employee identity")
	}
	if imitateLoginEmployeeMatches(model.User{}, model.ImitateLoginEntry{EmployeeNo: "E-100"}) {
		t.Fatal("an authenticated principal without employee binding must be denied")
	}
}

// TestImitateLoginAccessTokenRejectsURLAndMalformedAuthorization 验证模拟登录令牌地址授权的预期行为、异常边界和回归约束。
func TestImitateLoginAccessTokenRejectsURLAndMalformedAuthorization(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/entry?access_token=leaked", nil)
	if _, ok := imitateLoginAccessToken(request); ok {
		t.Fatal("URL access token must not authenticate the entry")
	}

	request = httptest.NewRequest(http.MethodPost, "/entry", nil)
	request.Header.Set("Authorization", "raw-token")
	if _, ok := imitateLoginAccessToken(request); ok {
		t.Fatal("raw Authorization values must be rejected")
	}

	request.Header.Set("Authorization", "Bearer opaque-value")
	if token, ok := imitateLoginAccessToken(request); !ok || token != "opaque-value" {
		t.Fatalf("valid Bearer credential was rejected: token=%q ok=%v", token, ok)
	}
}

// TestDecodeImitateLoginEntryIsStrict 验证模拟登录条目的预期行为、异常边界和回归约束。
func TestDecodeImitateLoginEntryIsStrict(t *testing.T) {
	valid := `{"employeeNo":"E-1","visitCard":"V-1","mode":"2","systemId":"SYS-1","patientNumber":"MZ-1"}`
	request := imitateLoginJSONRequest(valid)
	entry, err := decodeImitateLoginEntry(request)
	if err != nil || entry.EmployeeNo != "E-1" || entry.PatientNumber != "MZ-1" {
		t.Fatalf("valid canonical payload rejected: entry=%+v err=%v", entry, err)
	}

	tests := map[string]string{
		"unknown secret field": `{"employeeNo":"E-1","visitCard":"V-1","mode":"2","systemId":"SYS-1","password":"secret"}`,
		"unknown target field": `{"employeeNo":"E-1","visitCard":"V-1","mode":"2","systemId":"SYS-1","redirectUrl":"https://example.test"}`,
		"duplicate field":      `{"employeeNo":"E-1","employeeNo":"E-2","visitCard":"V-1","mode":"2","systemId":"SYS-1"}`,
		"non-string field":     `{"employeeNo":"E-1","visitCard":123,"mode":"2","systemId":"SYS-1"}`,
		"array payload":        `[]`,
		"trailing object":      valid + `{}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeImitateLoginEntry(imitateLoginJSONRequest(body)); err == nil {
				t.Fatal("unsafe payload must be rejected")
			}
		})
	}

	formRequest := httptest.NewRequest(http.MethodPost, "/entry", strings.NewReader("employeeNo=E-1"))
	formRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := decodeImitateLoginEntry(formRequest); !errors.Is(err, errImitateLoginUnsupportedMediaType) {
		t.Fatalf("form payload must be rejected as unsupported media: %v", err)
	}

	largeRequest := imitateLoginJSONRequest(`{"employeeNo":"` + strings.Repeat("E", imitateLoginMaxBodyBytes) + `"}`)
	if _, err := decodeImitateLoginEntry(largeRequest); !errors.Is(err, errImitateLoginPayloadTooLarge) {
		t.Fatalf("oversized payload must be rejected: %v", err)
	}
}

// TestImitateLoginAuditFailureClosesEntry 验证模拟登录审计条目的预期行为、异常边界和回归约束。
func TestImitateLoginAuditFailureClosesEntry(t *testing.T) {
	server := &Server{store: &store.Store{}}
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-menu-imitate-login/entry", nil)
	if server.auditImitateLoginOrReject(response, request, model.User{ID: 1}, 101, store.ImitateLoginAuditContractUnavailable) {
		t.Fatal("entry must not continue when audit storage is unavailable")
	}
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "AUDIT_UNAVAILABLE") {
		t.Fatalf("expected explicit audit failure, got status=%d body=%s", response.Code, response.Body.String())
	}
}

// imitateLoginJSONRequest 执行模拟登录JSON请求，并保持调用方约定的输入、输出和错误边界。
func imitateLoginJSONRequest(body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, "/entry", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	return request
}
