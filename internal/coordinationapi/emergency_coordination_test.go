// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：emergency_coordination_test.go
// 功能说明：验证急诊协同的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package coordinationapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
)

// TestEmergencyCoordinationRoutesRequireAuthentication 验证急诊协同路由认证的预期行为、异常边界和回归约束。
func TestEmergencyCoordinationRoutesRequireAuthentication(t *testing.T) {
	server := New(nil, nil, nil)
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerEmergencyCoordinationRoutes)
	requests := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/emergency-coordination/summary"},
		{http.MethodGet, "/api/v1/projects/12/emergency-coordination/patient-flows"},
		{http.MethodPost, "/api/v1/projects/12/emergency-coordination/triage-queue"},
		{http.MethodPut, "/api/v1/projects/12/emergency-coordination/green-pathways/3"},
		{http.MethodGet, "/api/v1/projects/12/emergency-coordination/critical-values/3/events"},
		{http.MethodPost, "/api/v1/projects/12/emergency-coordination/resuscitations/3/events"},
		{http.MethodPost, "/api/v1/projects/12/emergency-coordination/dispositions/3/transition"},
	}
	for _, request := range requests {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(request.method, request.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: expected authentication error, status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
}

// TestEmergencyCoordinationPermissionsSeparateModulesAndPatientData 验证急诊协同权限模块患者数据的预期行为、异常边界和回归约束。
func TestEmergencyCoordinationPermissionsSeparateModulesAndPatientData(t *testing.T) {
	server := &Server{}
	flowQuery := authz.BusinessCode(12, model.EmergencyFlowModule, authz.PermissionMaskCode(authz.PermQuery))
	queueQuery := authz.BusinessCode(12, model.EmergencyTriageQueueModule, authz.PermissionMaskCode(authz.PermQuery))
	patientQuery := authz.BusinessCode(12, patientModuleCode, authz.PermissionMaskCode(authz.PermQuery))
	flowUser := model.User{ProjectPermissions: map[int64][]string{12: {flowQuery, patientQuery}}}
	if !server.requireEmergencyCoordinationPermission(httptest.NewRecorder(), flowUser, 12, model.EmergencyKindPatientFlow, authz.PermQuery) {
		t.Fatal("flow and patient grants should allow patient-flow queries")
	}
	wrongModule := httptest.NewRecorder()
	if server.requireEmergencyCoordinationPermission(wrongModule, flowUser, 12, model.EmergencyKindTriageQueue, authz.PermQuery) || !strings.Contains(wrongModule.Body.String(), queueQuery) {
		t.Fatalf("patient-flow permission must not cross into triage queue: %s", wrongModule.Body.String())
	}
	missingPatient := httptest.NewRecorder()
	if server.requireEmergencyCoordinationPermission(missingPatient,
		model.User{ProjectPermissions: map[int64][]string{12: {flowQuery}}}, 12, model.EmergencyKindPatientFlow, authz.PermQuery) {
		t.Fatal("module permission without patient permission must be denied")
	}
	if !strings.Contains(missingPatient.Body.String(), "PATIENT_PERMISSION_DENIED") || !strings.Contains(missingPatient.Body.String(), patientQuery) {
		t.Fatalf("patient permission denial lost the actionable permission code: %s", missingPatient.Body.String())
	}
}

// TestEmergencyCoordinationQueryValidatesModuleStatusAndPagination 验证急诊协同查询校验模块状态的预期行为、异常边界和回归约束。
func TestEmergencyCoordinationQueryValidatesModuleStatusAndPagination(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?emgSeq=17&status=called&priority=1&pageNum=2&pageSize=50&keyword=%E8%83%B8%E7%97%9B", nil)
	query, err := parseEmergencyCoordinationQuery(request, model.EmergencyKindTriageQueue)
	if err != nil {
		t.Fatal(err)
	}
	if query.EmgSeq != 17 || query.Status != "CALLED" || query.Priority != 1 || query.PageNum != 2 || query.Keyword != "胸痛" {
		t.Fatalf("query was not preserved: %+v", query)
	}
	for _, rawURL := range []string{"/?pageSize=101", "/?priority=6", "/?emgSeq=-1", "/?status=ADMITTED"} {
		if _, err := parseEmergencyCoordinationQuery(httptest.NewRequest(http.MethodGet, rawURL, nil), model.EmergencyKindTriageQueue); err == nil {
			t.Fatalf("expected validation error for %s", rawURL)
		}
	}
}

// TestEmergencyCoordinationErrorsExposeConflictAndNotFound 验证急诊协同错误的预期行为、异常边界和回归约束。
func TestEmergencyCoordinationErrorsExposeConflictAndNotFound(t *testing.T) {
	server := &Server{}
	for err, expected := range map[error]string{
		domainerr.ErrConflict: "CONCURRENT_MODIFICATION",
		domainerr.ErrNotFound: "RESOURCE_NOT_FOUND",
		errors.New("transition from WAITING to ADMITTED is not allowed"): "VALIDATION_ERROR",
	} {
		response := httptest.NewRecorder()
		server.writeEmergencyCoordinationError(response, err, "fallback")
		if !strings.Contains(response.Body.String(), expected) {
			t.Fatalf("error %v did not map to %s: %s", err, expected, response.Body.String())
		}
	}
}
