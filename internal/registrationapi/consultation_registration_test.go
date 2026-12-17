// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：consultation_registration_test.go
// 功能说明：验证会诊登记的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package registrationapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/registrationstore"
)

// TestConsultationRegistrationPermissionsUseQueryAndApproveBits 验证会诊登记权限查询的预期行为、异常边界和回归约束。
func TestConsultationRegistrationPermissionsUseQueryAndApproveBits(t *testing.T) {
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.ConsultationRegistrationModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermApprove))},
	}, ProjectRoles: map[int64][]string{12: {"consultation-signer"}}}
	server := New(nil, nil, nil, nil)
	if !server.requireConsultationRegistrationPermission(httptest.NewRecorder(), user, 12, authz.PermQuery) {
		t.Fatal("query permission should pass")
	}
	if !server.requireConsultationRegistrationPermission(httptest.NewRecorder(), user, 12, authz.PermApprove) {
		t.Fatal("approve permission should pass")
	}
	denied := httptest.NewRecorder()
	if server.requireConsultationRegistrationPermission(denied, user, 13, authz.PermQuery) || denied.Code != http.StatusForbidden {
		t.Fatalf("permission must remain project-scoped: code=%d", denied.Code)
	}
	if !strings.Contains(denied.Body.String(), "PROJECT_ACCESS_DENIED") {
		t.Fatalf("cross-project denial must identify the project boundary: %s", denied.Body.String())
	}
}

// TestConsultationRegistrationErrorsExposeSafeStatusCodes 验证会诊登记错误状态编码的预期行为、异常边界和回归约束。
func TestConsultationRegistrationErrorsExposeSafeStatusCodes(t *testing.T) {
	server := New(nil, nil, nil, nil)
	tests := []struct {
		err      error
		status   int
		codePart string
	}{
		{model.ErrConsultationRegistrationIdentityMismatch, http.StatusForbidden, "DATA_SCOPE_DENIED"},
		{domainerr.ErrNotFound, http.StatusNotFound, "RESOURCE_NOT_FOUND"},
		{domainerr.ErrConflict, http.StatusConflict, "CONCURRENT_MODIFICATION"},
		{registrationstore.ErrConsultationRegistrationExternalContractUnavailable, http.StatusNotImplemented, "EXTERNAL_CONTRACT_NOT_IMPLEMENTED"},
	}
	for _, test := range tests {
		recorder := httptest.NewRecorder()
		server.writeConsultationRegistrationError(recorder, test.err, "failed")
		if recorder.Code != test.status || !strings.Contains(recorder.Body.String(), test.codePart) {
			t.Fatalf("error %v returned %d %s", test.err, recorder.Code, recorder.Body.String())
		}
	}
}

// TestConsultationRegistrationModuleRouteRegistration 验证会诊登记模块路由登记的预期行为、异常边界和回归约束。
func TestConsultationRegistrationModuleRouteRegistration(t *testing.T) {
	server := New(nil, nil, nil, nil)
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerConsultationRegistrationRoutes)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/consultation-registration/consultants", nil)
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("registered route should reach authentication boundary, got %d", recorder.Code)
	}

	recorder = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/consultation-registration/sign", nil)
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("authentication must run before method or storage handling, got %d", recorder.Code)
	}
}

// TestConsultationRegistrationRoutesAreProjectScoped 验证会诊登记路由的预期行为、异常边界和回归约束。
func TestConsultationRegistrationRoutesAreProjectScoped(t *testing.T) {
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", New(nil, nil, nil, nil).RegisterProjectRoutes)
	handler := router
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/consultation-registration/consultants", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("registered route should reach authentication boundary, got %d", recorder.Code)
	}
}
