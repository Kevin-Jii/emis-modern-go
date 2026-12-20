// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：patient_operations_test.go
// 功能说明：验证患者操作的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package patientapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestPatientOperationRoutesRequireAuthentication 验证患者操作路由认证的预期行为、异常边界和回归约束。
func TestPatientOperationRoutesRequireAuthentication(t *testing.T) {
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", New(nil, nil, nil, nil, nil, nil, nil).RegisterProjectRoutes)
	paths := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/projects/12/patients/statistics"},
		{http.MethodGet, "/api/v1/projects/12/patients/health-education/catalog"},
		{http.MethodGet, "/api/v1/projects/12/health-education/items"},
		{http.MethodPost, "/api/v1/projects/12/health-education/items"},
		{http.MethodPut, "/api/v1/projects/12/health-education/items/9"},
		{http.MethodDelete, "/api/v1/projects/12/health-education/items/9"},
		{http.MethodPut, "/api/v1/projects/12/patients/1/signature"},
		{http.MethodPut, "/api/v1/projects/12/patients/1/green-channel"},
		{http.MethodPost, "/api/v1/projects/12/patients/1/outcomes"},
		{http.MethodGet, "/api/v1/projects/12/patients/1/temperature"},
	}
	for _, item := range paths {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(item.method, item.path, nil))
		if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s bypassed authentication: status=%d body=%s", item.method, item.path, recorder.Code, recorder.Body.String())
		}
	}
}

// TestPatientOperationPermissionUsesRequestedBit 验证患者操作权限的预期行为、异常边界和回归约束。
func TestPatientOperationPermissionUsesRequestedBit(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.PatientOperationsPermissionModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
	}}
	if !server.requirePatientOperationPermission(httptest.NewRecorder(), user, 12, authz.PermQuery) {
		t.Fatal("query permission should pass")
	}
	if !server.requirePatientOperationPermission(httptest.NewRecorder(), user, 12, authz.PermUpdate) {
		t.Fatal("update permission should pass")
	}
	denied := httptest.NewRecorder()
	if server.requirePatientOperationPermission(denied, user, 12, authz.PermDelete) {
		t.Fatal("delete must not be implied by query/update")
	}
	if denied.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden response, got %d", denied.Code)
	}
}

// TestPatientOperationDateRange 验证患者操作日期的预期行为、异常边界和回归约束。
func TestPatientOperationDateRange(t *testing.T) {
	if !validPatientOperationDateRange("2026-07-01", "2026-07-23") {
		t.Fatal("valid date range was rejected")
	}
	if validPatientOperationDateRange("2026-07-24", "2026-07-23") || validPatientOperationDateRange("07/01/2026", "") {
		t.Fatal("invalid patient operation date range was accepted")
	}
}
