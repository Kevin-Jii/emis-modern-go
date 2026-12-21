// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：nursing_management_test.go
// 功能说明：验证护理管理的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package nursingapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/docs"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nursingstore"
)

// TestNursingManagementPermissionsAreProjectResourceAndBitScoped 验证护理管理权限资源的预期行为、异常边界和回归约束。
func TestNursingManagementPermissionsAreProjectResourceAndBitScoped(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.NursingConditionPermissionModule, authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireNursingManagementPermission(httptest.NewRecorder(), user, 12, model.NursingConditionPermissionModule, authz.PermQuery) {
		t.Fatal("condition query permission should be accepted")
	}
	for _, test := range []struct {
		projectID int64
		module    string
		bit       uint64
	}{
		{13, model.NursingConditionPermissionModule, authz.PermQuery},
		{12, model.NursingHandoverPermissionModule, authz.PermQuery},
		{12, model.NursingConditionPermissionModule, authz.PermDelete},
	} {
		response := httptest.NewRecorder()
		if server.requireNursingManagementPermission(response, user, test.projectID, test.module, test.bit) || response.Code != http.StatusForbidden {
			t.Fatalf("permission boundary was not enforced: %+v status=%d", test, response.Code)
		}
	}

	workstationOnly := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, "NURSE_ORDER_EXECUTION", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if server.requireNursingManagementPermission(httptest.NewRecorder(), workstationOnly, 12, model.NursingConditionPermissionModule, authz.PermQuery) {
		t.Fatal("nurse workstation permission must not grant nursing management access")
	}
}

// TestNursingManagementRoutesRequireAuthentication 验证护理管理路由认证的预期行为、异常边界和回归约束。
func TestNursingManagementRoutesRequireAuthentication(t *testing.T) {
	server := New(nil, nil, integration.Adapters{}, nil)
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	requests := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/nursing-management/admission-assessment?emgSeq=9"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/admission-assessments?emgSeq=9"},
		{http.MethodPost, "/api/v1/projects/12/nursing-management/admission-assessments"},
		{http.MethodPut, "/api/v1/projects/12/nursing-management/admission-assessments/1"},
		{http.MethodDelete, "/api/v1/projects/12/nursing-management/admission-assessments/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/system-assessments?emgSeq=9"},
		{http.MethodPost, "/api/v1/projects/12/nursing-management/system-assessments"},
		{http.MethodPut, "/api/v1/projects/12/nursing-management/system-assessments/1"},
		{http.MethodDelete, "/api/v1/projects/12/nursing-management/system-assessments/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/condition-records?emgSeq=9"},
		{http.MethodPost, "/api/v1/projects/12/nursing-management/condition-records"},
		{http.MethodPut, "/api/v1/projects/12/nursing-management/condition-records/1"},
		{http.MethodDelete, "/api/v1/projects/12/nursing-management/condition-records/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/handover-records?emgSeq=9"},
		{http.MethodPost, "/api/v1/projects/12/nursing-management/handover-records"},
		{http.MethodPut, "/api/v1/projects/12/nursing-management/handover-records/1"},
		{http.MethodDelete, "/api/v1/projects/12/nursing-management/handover-records/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/drug-registrations?emgSeq=9"},
		{http.MethodPost, "/api/v1/projects/12/nursing-management/drug-registrations"},
		{http.MethodPut, "/api/v1/projects/12/nursing-management/drug-registrations/1"},
		{http.MethodDelete, "/api/v1/projects/12/nursing-management/drug-registrations/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/external-forms"},
		{http.MethodPost, "/api/v1/projects/12/nursing-management/print"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/print/jobs/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/print/jobs/1/file"},
	}
	for _, request := range requests {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(request.method, request.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: expected authentication error, status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
}

// TestNursingManagementQueryPreservesFrontendFilters 验证护理管理查询筛选的预期行为、异常边界和回归约束。
func TestNursingManagementQueryPreservesFrontendFilters(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/?emgSeq=99&pageNum=2&pageSize=50&tempno=b.15&startTime=2026-07-01&endTime=2026-07-21&patientName=%E5%BC%A0&drugName=%E8%8D%AF", nil)
	query, err := nursingManagementQuery(request)
	if err != nil {
		t.Fatal(err)
	}
	if query.EmgSeq != 99 || query.PageNum != 2 || query.PageSize != 50 || query.TempNo != "b.15" || query.PatientName != "张" || query.DrugName != "药" {
		t.Fatalf("frontend filters were not preserved: %+v", query)
	}
}

// TestNursingManagementQueryRejectsMissingEncounterAndInvalidDateRange 验证护理管理查询日期的预期行为、异常边界和回归约束。
func TestNursingManagementQueryRejectsMissingEncounterAndInvalidDateRange(t *testing.T) {
	if _, err := nursingManagementQuery(httptest.NewRequest(http.MethodGet, "/", nil)); err == nil {
		t.Fatal("missing emgSeq must be rejected")
	}
	request := httptest.NewRequest(http.MethodGet, "/?emgSeq=9&startTime=2026-07-22&endTime=2026-07-21", nil)
	if _, err := nursingManagementQuery(request); err == nil {
		t.Fatal("reversed date range must be rejected")
	}
}

type nursingManagementStoreStub struct {
	updateErr error
	updated   map[string]any
}

func (s nursingManagementStoreStub) GetNursingAdmissionAssessment(context.Context, int64, model.User, int64) (map[string]any, error) {
	return map[string]any{}, nil
}
func (s nursingManagementStoreStub) CreateNursingAdmissionAssessment(context.Context, int64, model.User, model.NursingAdmissionAssessmentInput, model.NursingManagementAuditEvent) (map[string]any, error) {
	return map[string]any{}, nil
}
func (s nursingManagementStoreStub) CreateNursingManagementRecord(context.Context, int64, model.User, model.NursingManagementRecordKind, model.NursingManagementRecordInput, model.NursingManagementAuditEvent) (map[string]any, error) {
	return map[string]any{}, nil
}
func (s nursingManagementStoreStub) UpdateNursingManagementRecord(_ context.Context, _ int64, _ model.User, _ model.NursingManagementRecordKind, _ int64, input model.NursingManagementRecordInput, _ model.NursingManagementAuditEvent) (map[string]any, error) {
	if s.updateErr != nil {
		return nil, s.updateErr
	}
	if s.updated != nil {
		return s.updated, nil
	}
	return map[string]any{"recordId": int64(1), "version": input.Version + 1}, nil
}
func (s nursingManagementStoreStub) ListNursingManagementRecords(context.Context, int64, model.User, model.NursingManagementRecordKind, model.NursingManagementQuery) (model.NursingManagementPage, error) {
	return model.NursingManagementPage{}, nil
}
func (s nursingManagementStoreStub) DeleteNursingManagementRecord(context.Context, int64, model.User, model.NursingManagementRecordKind, int64, model.NursingManagementAuditEvent) error {
	return nil
}
func (s nursingManagementStoreStub) GetNursingManagementRecordForPrint(context.Context, int64, model.User, model.NursingManagementRecordKind, int64, int64) (model.NursingPrintRecord, error) {
	return model.NursingPrintRecord{}, nil
}

func nursingUpdateRouter(store Store, user model.User) http.Handler {
	server := New(store, nil, integration.Adapters{}, func(*http.Request) (model.User, bool) { return user, true })
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	return router
}

func nursingUpdateUser(bit uint64) model.User {
	return model.User{ID: 7, Username: "nurse", ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.NursingConditionPermissionModule, authz.PermissionMaskCode(bit))},
	}}
}

// TestNursingManagementUpdateRequiresVersionAndMapsStoreErrors 验证护理记录更新必须携带 version，并映射冲突与不存在错误。
func TestNursingManagementUpdateRequiresVersionAndMapsStoreErrors(t *testing.T) {
	router := nursingUpdateRouter(nursingManagementStoreStub{}, nursingUpdateUser(authz.PermUpdate))
	missingVersion := httptest.NewRecorder()
	router.ServeHTTP(missingVersion, httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/nursing-management/condition-records/8", strings.NewReader(`{"fields":{"tmpNbr":"36.6"}}`)))
	if missingVersion.Code != http.StatusBadRequest || !strings.Contains(missingVersion.Body.String(), "VALIDATION_ERROR") {
		t.Fatalf("missing version must be rejected: status=%d body=%s", missingVersion.Code, missingVersion.Body.String())
	}

	conflict := httptest.NewRecorder()
	nursingUpdateRouter(nursingManagementStoreStub{updateErr: nursingstore.ErrConflict}, nursingUpdateUser(authz.PermUpdate)).ServeHTTP(
		conflict, httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/nursing-management/condition-records/8", strings.NewReader(`{"version":2,"fields":{"tmpNbr":"36.7"}}`)),
	)
	if conflict.Code != http.StatusConflict || !strings.Contains(conflict.Body.String(), "CONCURRENT_MODIFICATION") {
		t.Fatalf("version conflict must return 409: status=%d body=%s", conflict.Code, conflict.Body.String())
	}

	missing := httptest.NewRecorder()
	nursingUpdateRouter(nursingManagementStoreStub{updateErr: nursingstore.ErrNursingManagementRecordNotFound}, nursingUpdateUser(authz.PermUpdate)).ServeHTTP(
		missing, httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/nursing-management/condition-records/8", strings.NewReader(`{"version":2,"fields":{"tmpNbr":"36.7"}}`)),
	)
	if missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), "RESOURCE_NOT_FOUND") {
		t.Fatalf("missing record must return 404: status=%d body=%s", missing.Code, missing.Body.String())
	}

	forbidden := httptest.NewRecorder()
	nursingUpdateRouter(nursingManagementStoreStub{}, nursingUpdateUser(authz.PermQuery)).ServeHTTP(
		forbidden, httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/nursing-management/condition-records/8", strings.NewReader(`{"version":2,"fields":{"tmpNbr":"36.7"}}`)),
	)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("query permission must not update records: status=%d body=%s", forbidden.Code, forbidden.Body.String())
	}

	success := httptest.NewRecorder()
	router.ServeHTTP(success, httptest.NewRequest(http.MethodPut, "/api/v1/projects/12/nursing-management/condition-records/8", strings.NewReader(`{"version":2,"fields":{"tmpNbr":"36.7"}}`)))
	if success.Code != http.StatusOK || !strings.Contains(success.Body.String(), `"version":3`) {
		t.Fatalf("valid update should return the incremented record: status=%d body=%s", success.Code, success.Body.String())
	}
}

// TestNursingManagementOpenAPIContract 验证护理管理更新接口已写入 OpenAPI。
func TestNursingManagementOpenAPIContract(t *testing.T) {
	contract := string(docs.OpenAPI)
	for _, path := range []string{
		"/v1/projects/{projectId}/nursing-management/{nursingResource}:",
		"/v1/projects/{projectId}/nursing-management/{nursingResource}/{recordId}:",
		"condition-records",
		"handover-records",
		"drug-registrations",
		"system-assessments",
		"admission-assessments",
	} {
		if !strings.Contains(contract, path) {
			t.Fatalf("OpenAPI is missing %s", path)
		}
	}
	if !strings.Contains(contract, "CONCURRENT_MODIFICATION") || !strings.Contains(contract, "NursingManagementUpdateInput") {
		t.Fatal("OpenAPI nursing update contract is incomplete")
	}
}
