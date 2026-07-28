// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：not_third_login_test.go
// 功能说明：验证第三方登录的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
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

type fakeNotThirdLoginBackend struct {
	availability    model.NotThirdLoginContractStatus
	availabilityErr error
	auditErr        error
	events          []model.NotThirdLoginAuditEvent
}

// NotThirdLoginAvailability 执行第三方登录，并保持调用方约定的输入、输出和错误边界。
func (backend *fakeNotThirdLoginBackend) NotThirdLoginAvailability(context.Context, int64) (model.NotThirdLoginContractStatus, error) {
	return backend.availability, backend.availabilityErr
}

// WriteNotThirdLoginAudit 写入第三方登录审计，并保持调用方约定的输入、输出和错误边界。
func (backend *fakeNotThirdLoginBackend) WriteNotThirdLoginAudit(_ context.Context, _ model.User, event model.NotThirdLoginAuditEvent, _, _, _ string) error {
	backend.events = append(backend.events, event)
	return backend.auditErr
}

// TestNotThirdLoginRouteRequiresAuthentication 验证第三方登录路由认证的预期行为、异常边界和回归约束。
func TestNotThirdLoginRouteRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-third-login/entry", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("expected authentication requirement, got status=%d body=%s", response.Code, response.Body.String())
	}
}

// TestNotThirdLoginAuthenticationAcceptsOnlyBearerHeaderOrCookie 验证第三方登录认证的预期行为、异常边界和回归约束。
func TestNotThirdLoginAuthenticationAcceptsOnlyBearerHeaderOrCookie(t *testing.T) {
	for name, request := range map[string]*http.Request{
		"bearer": httptest.NewRequest(http.MethodPost, "/entry", nil),
		"cookie": httptest.NewRequest(http.MethodPost, "/entry", nil),
	} {
		t.Run(name, func(t *testing.T) {
			if name == "bearer" {
				request.Header.Set("Authorization", "Bearer server-session")
			} else {
				request.AddCookie(&http.Cookie{Name: "emis_access_token", Value: "server-session"})
			}
			if token, ok := notThirdLoginAccessToken(request); !ok || token != "server-session" {
				t.Fatalf("trusted token transport rejected: token=%q ok=%v", token, ok)
			}
		})
	}
	for name, request := range map[string]*http.Request{
		"basic":       httptest.NewRequest(http.MethodPost, "/entry", nil),
		"malformed":   httptest.NewRequest(http.MethodPost, "/entry", nil),
		"query token": httptest.NewRequest(http.MethodPost, "/entry?access_token=client-token", nil),
	} {
		t.Run(name, func(t *testing.T) {
			switch name {
			case "basic":
				request.Header.Set("Authorization", "Basic client-token")
			case "malformed":
				request.Header.Set("Authorization", "Bearer")
			}
			if token, ok := notThirdLoginAccessToken(request); ok || token != "" {
				t.Fatalf("untrusted token transport accepted: token=%q ok=%v", token, ok)
			}
		})
	}
}

// TestRegisterNotThirdLoginRoutesAndMethods 验证第三方登录路由的预期行为、异常边界和回归约束。
func TestRegisterNotThirdLoginRoutesAndMethods(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerNotThirdLoginRoutes)

	post := httptest.NewRecorder()
	router.ServeHTTP(post, httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-third-login/entry", nil))
	if post.Code != http.StatusUnauthorized {
		t.Fatalf("registered POST must reach authentication boundary: %d %s", post.Code, post.Body.String())
	}

	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(method, "/api/v1/projects/101/not-third-login/entry", nil))
			if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != http.MethodPost {
				t.Fatalf("unexpected method response: status=%d allow=%q body=%s", response.Code, response.Header().Get("Allow"), response.Body.String())
			}
		})
	}
}

// TestNotThirdLoginPermissionRequiresMembershipAndSameProjectCustomAction 验证第三方登录权限操作的预期行为、异常边界和回归约束。
func TestNotThirdLoginPermissionRequiresMembershipAndSameProjectCustomAction(t *testing.T) {
	permission := authz.BusinessCode(101, notThirdLoginModule, notThirdLoginAction)
	user := model.User{
		ProjectRoles:       map[int64][]string{101: {"entry-user"}},
		ProjectPermissions: map[int64][]string{101: {permission}},
	}
	if !canEnterNotThirdLogin(user, 101) {
		t.Fatal("same-project member with ENTRY permission should pass")
	}
	if canEnterNotThirdLogin(user, 202) {
		t.Fatal("ENTRY permission must not cross project boundaries")
	}

	permissionOnly := user
	permissionOnly.ProjectRoles = nil
	if canEnterNotThirdLogin(permissionOnly, 101) {
		t.Fatal("ENTRY permission without project membership must be denied")
	}
	memberOnly := user
	memberOnly.ProjectPermissions = nil
	if canEnterNotThirdLogin(memberOnly, 101) {
		t.Fatal("project membership without ENTRY permission must be denied")
	}
}

// TestNotThirdLoginRejectsClientReportedIdentityCredentialPatientAndTarget 验证第三方登录凭据患者的预期行为、异常边界和回归约束。
func TestNotThirdLoginRejectsClientReportedIdentityCredentialPatientAndTarget(t *testing.T) {
	server := &Server{}
	backend := newFakeNotThirdLoginBackend(101)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-third-login/entry", strings.NewReader(`{
		"employeeNo":"FORGED-EMPLOYEE", "systemId":"FORGED-SYSTEM", "hospitalCode":"FORGED-HOSPITAL",
		"CanShuZ":"FORGED-CONTEXT", "password":"FORGED-PASSWORD", "patient":"FORGED-PATIENT",
		"redirectUrl":"https://attacker.invalid/entry"
	}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.serveAuthenticatedNotThirdLogin(response, request, backend, 101, authorizedNotThirdLoginUser(101))

	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "VALIDATION_ERROR") {
		t.Fatalf("client-reported security context must be rejected: %d %s", response.Code, response.Body.String())
	}
	for _, leaked := range []string{"FORGED-EMPLOYEE", "FORGED-SYSTEM", "FORGED-HOSPITAL", "FORGED-CONTEXT", "FORGED-PASSWORD", "FORGED-PATIENT", "attacker.invalid"} {
		if strings.Contains(response.Body.String(), leaked) {
			t.Fatalf("validation response leaked client value %q: %s", leaked, response.Body.String())
		}
	}
	if len(backend.events) != 1 || backend.events[0].Outcome != model.NotThirdLoginOutcomeValidationRejected || backend.events[0].ClientIdentityAccepted || backend.events[0].TargetReturned {
		t.Fatalf("unsafe request was not safely audited: %+v", backend.events)
	}
}

// TestNotThirdLoginRejectsQueryTargetAndNonJSONBody 验证第三方登录查询JSON的预期行为、异常边界和回归约束。
func TestNotThirdLoginRejectsQueryTargetAndNonJSONBody(t *testing.T) {
	server := &Server{}
	backend := newFakeNotThirdLoginBackend(101)
	user := authorizedNotThirdLoginUser(101)
	for name, request := range map[string]*http.Request{
		"query": httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-third-login/entry?target=https://attacker.invalid", nil),
		"form":  httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-third-login/entry", strings.NewReader("employeeNo=forged")),
	} {
		t.Run(name, func(t *testing.T) {
			if name == "form" {
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			}
			response := httptest.NewRecorder()
			server.serveAuthenticatedNotThirdLogin(response, request, backend, 101, user)
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "VALIDATION_ERROR") {
				t.Fatalf("unsafe request must be rejected: %d %s", response.Code, response.Body.String())
			}
		})
	}
}

// TestValidateNotThirdLoginRequestEnforcesEmptyObjectAndSizeLimit 验证校验第三方登录请求的预期行为、异常边界和回归约束。
func TestValidateNotThirdLoginRequestEnforcesEmptyObjectAndSizeLimit(t *testing.T) {
	for name, request := range map[string]*http.Request{
		"null":      httptest.NewRequest(http.MethodPost, "/entry", strings.NewReader("null")),
		"array":     httptest.NewRequest(http.MethodPost, "/entry", strings.NewReader("[]")),
		"malformed": httptest.NewRequest(http.MethodPost, "/entry", strings.NewReader("{")),
		"multiple":  httptest.NewRequest(http.MethodPost, "/entry", strings.NewReader("{} {}")),
		"oversized": httptest.NewRequest(http.MethodPost, "/entry", strings.NewReader(strings.Repeat(" ", notThirdLoginMaxRequestBytes+1))),
	} {
		t.Run(name, func(t *testing.T) {
			request.Header.Set("Content-Type", "application/json")
			if err := validateNotThirdLoginRequest(httptest.NewRecorder(), request); err == nil {
				t.Fatal("invalid entry request should be rejected")
			}
		})
	}

	for name, request := range map[string]*http.Request{
		"empty":  httptest.NewRequest(http.MethodPost, "/entry", nil),
		"object": httptest.NewRequest(http.MethodPost, "/entry", strings.NewReader("{}")),
	} {
		t.Run(name, func(t *testing.T) {
			request.Header.Set("Content-Type", "application/json")
			if err := validateNotThirdLoginRequest(httptest.NewRecorder(), request); err != nil {
				t.Fatalf("safe empty entry request rejected: %v", err)
			}
		})
	}
}

// TestNotThirdLoginReturns501WithoutVerifiedAdapterAndAllowlist 验证第三方登录适配器的预期行为、异常边界和回归约束。
func TestNotThirdLoginReturns501WithoutVerifiedAdapterAndAllowlist(t *testing.T) {
	server := &Server{}
	backend := newFakeNotThirdLoginBackend(101)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-third-login/entry", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.serveAuthenticatedNotThirdLogin(response, request, backend, 101, authorizedNotThirdLoginUser(101))

	body := response.Body.String()
	if response.Code != http.StatusNotImplemented || !strings.Contains(body, "NOT_THIRD_LOGIN_CONTRACT_NOT_IMPLEMENTED") {
		t.Fatalf("missing contracts must return explicit 501: %d %s", response.Code, body)
	}
	for _, required := range []string{"verified_external_identity_adapter", "project_scoped_target_allowlist", `"entryReturned":false`} {
		if !strings.Contains(body, required) {
			t.Fatalf("501 response missing %q: %s", required, body)
		}
	}
	for _, forbidden := range []string{"redirectUrl", `"token"`, `"password"`, `"patient"`} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("501 response fabricated forbidden field %q: %s", forbidden, body)
		}
	}
	if len(backend.events) != 1 || backend.events[0].Outcome != model.NotThirdLoginOutcomeContractUnavailable {
		t.Fatalf("501 boundary must be audited: %+v", backend.events)
	}
}

// TestNotThirdLoginReturns503WhenRuntimeStoreIsUnavailable 验证第三方登录存储不可用状态的预期行为、异常边界和回归约束。
func TestNotThirdLoginReturns503WhenRuntimeStoreIsUnavailable(t *testing.T) {
	server := &Server{}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-third-login/entry", nil)
	response := httptest.NewRecorder()
	server.serveAuthenticatedNotThirdLogin(response, request, nil, 101, authorizedNotThirdLoginUser(101))
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "NOT_THIRD_LOGIN_RUNTIME_UNAVAILABLE") {
		t.Fatalf("missing runtime store must return explicit 503: %d %s", response.Code, response.Body.String())
	}
}

// TestNotThirdLoginFailsClosedWhenAuditIsUnavailable 验证第三方登录审计不可用状态的预期行为、异常边界和回归约束。
func TestNotThirdLoginFailsClosedWhenAuditIsUnavailable(t *testing.T) {
	server := &Server{}
	backend := newFakeNotThirdLoginBackend(101)
	backend.auditErr = errors.New("audit offline")
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-third-login/entry", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.serveAuthenticatedNotThirdLogin(response, request, backend, 101, authorizedNotThirdLoginUser(101))
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "AUDIT_UNAVAILABLE") {
		t.Fatalf("audit failure must fail closed: %d %s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "NOT_THIRD_LOGIN_CONTRACT_NOT_IMPLEMENTED") {
		t.Fatalf("handler continued after audit failure: %s", response.Body.String())
	}
}

// TestNotThirdLoginRejectsInvalidProjectBeforeAuthentication 验证第三方登录认证的预期行为、异常边界和回归约束。
func TestNotThirdLoginRejectsInvalidProjectBeforeAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/projects/not-a-project/not-third-login/entry", nil))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "VALIDATION_ERROR") {
		t.Fatalf("invalid project must be rejected: %d %s", response.Code, response.Body.String())
	}
}

// authorizedNotThirdLoginUser 执行第三方登录用户，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func authorizedNotThirdLoginUser(projectID int64) model.User {
	return model.User{
		ID:                 7,
		Username:           "entry-user",
		EmployeeNo:         "SERVER-EMPLOYEE",
		ProjectRoles:       map[int64][]string{projectID: {"entry-user"}},
		ProjectPermissions: map[int64][]string{projectID: {authz.BusinessCode(projectID, notThirdLoginModule, notThirdLoginAction)}},
	}
}

// newFakeNotThirdLoginBackend 创建第三方登录，并保持调用方约定的输入、输出和错误边界。
func newFakeNotThirdLoginBackend(projectID int64) *fakeNotThirdLoginBackend {
	return &fakeNotThirdLoginBackend{availability: store.UnavailableNotThirdLoginContract(projectID)}
}
