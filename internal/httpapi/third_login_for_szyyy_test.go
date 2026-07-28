// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：third_login_for_szyyy_test.go
// 功能说明：验证第三方登录的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

// TestThirdLoginForSzyyyRouteRequiresAuthentication 验证第三方登录路由认证的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyRouteRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/third-login-for-szyyy/entry", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("expected authentication requirement, got status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Cache-Control") != "no-store" || recorder.Header().Get("Pragma") != "no-cache" {
		t.Fatalf("entry response may be cached: headers=%v", recorder.Header())
	}
}

// TestThirdLoginForSzyyyRouteReturns503WithoutAuthenticationStore 验证第三方登录路由认证存储的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyRouteReturns503WithoutAuthenticationStore(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/third-login-for-szyyy/entry", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer opaque-token")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), "STORAGE_UNAVAILABLE") {
		t.Fatalf("missing authentication storage should be explicit: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// TestThirdLoginForSzyyyRouteRegistrationAndMethods 验证第三方登录路由登记的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyRouteRegistrationAndMethods(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerThirdLoginForSzyyyRoutes)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut, "/api/v1/projects/101/third-login-for-szyyy/entry", strings.NewReader(`{"password":"forbidden"}`)))
	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodPost || !strings.Contains(recorder.Body.String(), "METHOD_NOT_ALLOWED") {
		t.Fatalf("unsafe method was not rejected: status=%d allow=%q body=%s", recorder.Code, recorder.Header().Get("Allow"), recorder.Body.String())
	}

	routes := make(map[string]bool)
	if err := chi.Walk(router, func(_ string, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 1 || !routes["/api/v1/projects/{projectId}/third-login-for-szyyy/entry"] {
		t.Fatalf("unexpected module routes: %#v", routes)
	}
}

// TestThirdLoginForSzyyyRouteRejectsQueryContextAndInvalidProject 验证第三方登录路由查询上下文的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyRouteRejectsQueryContextAndInvalidProject(t *testing.T) {
	handler := New(config.Config{}, nil)
	for name, target := range map[string]string{
		"query context":   "/api/v1/projects/101/third-login-for-szyyy/entry?employeeNo=other&hospitalCode=11&target=/outsideDocument",
		"invalid project": "/api/v1/projects/not-a-project/third-login-for-szyyy/entry?projectId=101",
	} {
		t.Run(name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, target, strings.NewReader(`{}`))
			request.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "VALIDATION_ERROR") {
				t.Fatalf("client context changed the server boundary: status=%d body=%s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

// TestThirdLoginForSzyyyEntryDecoderAcceptsOnlyEmptyJSONObject 验证第三方登录条目JSON的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyEntryDecoderAcceptsOnlyEmptyJSONObject(t *testing.T) {
	for _, body := range []string{`{}`, `{   }`} {
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json; charset=utf-8")
		if _, err := decodeThirdLoginForSzyyyEntry(request); err != nil {
			t.Fatalf("empty command %q rejected: %v", body, err)
		}
	}

	for name, body := range map[string]string{
		"employee":       `{"employeeNo":"other"}`,
		"hospital":       `{"hospitalCode":"11"}`,
		"system":         `{"systemId":"2002903"}`,
		"target":         `{"target":"/outsideDocument"}`,
		"redirect URL":   `{"redirectUrl":"https://example.test"}`,
		"opaque context": `{"CanShuZ":"opaque"}`,
		"password":       `{"password":"secret"}`,
		"null":           `null`,
		"array":          `[]`,
		"empty":          ``,
		"trailing":       `{} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			if _, err := decodeThirdLoginForSzyyyEntry(request); err == nil {
				t.Fatalf("unsafe payload was accepted: %s", body)
			}
		})
	}
}

// TestThirdLoginForSzyyyEntryDecoderEnforcesMediaTypeAndSize 验证第三方登录条目的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyEntryDecoderEnforcesMediaTypeAndSize(t *testing.T) {
	form := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("employeeNo=other"))
	form.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := decodeThirdLoginForSzyyyEntry(form); !errors.Is(err, errThirdLoginForSzyyyUnsupportedMediaType) {
		t.Fatalf("form payload should be rejected, got %v", err)
	}

	large := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"value":"`+strings.Repeat("x", thirdLoginForSzyyyMaxBodyBytes)+`"}`))
	large.Header.Set("Content-Type", "application/json")
	if _, err := decodeThirdLoginForSzyyyEntry(large); !errors.Is(err, errThirdLoginForSzyyyPayloadTooLarge) {
		t.Fatalf("oversized payload should be rejected, got %v", err)
	}
}

// TestThirdLoginForSzyyyAccessTokenParsing 验证第三方登录令牌的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyAccessTokenParsing(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.Header.Set("Authorization", "Bearer opaque-token")
	if token, ok := thirdLoginForSzyyyAccessToken(request); !ok || token != "opaque-token" {
		t.Fatalf("valid bearer token rejected: token=%q ok=%v", token, ok)
	}

	request = httptest.NewRequest(http.MethodPost, "/?access_token=query-token", nil)
	if token, ok := thirdLoginForSzyyyAccessToken(request); ok || token != "" {
		t.Fatalf("query token was accepted: token=%q ok=%v", token, ok)
	}
	request.Header.Set("Authorization", "Basic credentials")
	if token, ok := thirdLoginForSzyyyAccessToken(request); ok || token != "" {
		t.Fatalf("non-bearer authorization was accepted: token=%q ok=%v", token, ok)
	}
}

// TestThirdLoginForSzyyyPermissionIsProjectScoped 验证第三方登录权限的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyPermissionIsProjectScoped(t *testing.T) {
	permission := authz.BusinessCode(101, thirdLoginForSzyyyPermissionModule, thirdLoginForSzyyyPermissionAction)
	user := model.User{
		ProjectRoles:       map[int64][]string{101: {"project-member"}},
		ProjectPermissions: map[int64][]string{101: {permission}},
	}
	if !canEnterThirdLoginForSzyyy(user, 101) {
		t.Fatal("same-project member with entry permission should pass")
	}
	if canEnterThirdLoginForSzyyy(user, 202) {
		t.Fatal("entry permission crossed project boundaries")
	}

	claimOnly := model.User{ProjectPermissions: map[int64][]string{101: {permission}}}
	if canEnterThirdLoginForSzyyy(claimOnly, 101) {
		t.Fatal("permission-shaped data without server-side project membership was accepted")
	}
	memberOnly := model.User{ProjectRoles: map[int64][]string{101: {"project-member"}}}
	if canEnterThirdLoginForSzyyy(memberOnly, 101) {
		t.Fatal("project membership without ENTRY permission was accepted")
	}
}

// TestThirdLoginForSzyyyUnavailableResponseContainsNoEntry 验证第三方登录不可用状态响应条目的预期行为、异常边界和回归约束。
func TestThirdLoginForSzyyyUnavailableResponseContainsNoEntry(t *testing.T) {
	availability, err := (&store.Store{}).ThirdLoginForSzyyyAvailability(nil, 101)
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	(&Server{}).writeThirdLoginForSzyyyUnavailable(recorder, availability)

	var payload struct {
		Code      int                                  `json:"code"`
		ErrorCode string                               `json:"errorCode"`
		Data      model.ThirdLoginForSzyyyAvailability `json:"data"`
		Entry     map[string]any                       `json:"entry"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusNotImplemented || payload.Code != http.StatusNotImplemented || payload.ErrorCode != "NOT_IMPLEMENTED" {
		t.Fatalf("unverified contract did not stop at 501: status=%d payload=%+v", recorder.Code, payload)
	}
	if payload.Entry != nil || len(payload.Data.AllowedHospitalCodes) != 0 || len(payload.Data.AllowedTargets) != 0 || payload.Data.ExternalIdentityAdapterConfigured {
		t.Fatalf("501 response exposed an entry or widened an allowlist: %+v", payload)
	}
}
