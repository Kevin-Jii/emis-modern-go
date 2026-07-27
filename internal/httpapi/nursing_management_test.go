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

func TestNursingManagementRoutesRequireAuthentication(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerNursingManagementRoutes)
	requests := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/nursing-management/admission-assessment?emgSeq=9"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/admission-assessments?emgSeq=9"},
		{http.MethodPost, "/api/v1/projects/12/nursing-management/admission-assessments"},
		{http.MethodDelete, "/api/v1/projects/12/nursing-management/admission-assessments/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/system-assessments?emgSeq=9"},
		{http.MethodDelete, "/api/v1/projects/12/nursing-management/system-assessments/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/condition-records?emgSeq=9"},
		{http.MethodDelete, "/api/v1/projects/12/nursing-management/condition-records/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/handover-records?emgSeq=9"},
		{http.MethodDelete, "/api/v1/projects/12/nursing-management/handover-records/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/drug-registrations?emgSeq=9"},
		{http.MethodDelete, "/api/v1/projects/12/nursing-management/drug-registrations/1"},
		{http.MethodGet, "/api/v1/projects/12/nursing-management/external-forms"},
	}
	for _, request := range requests {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(request.method, request.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: expected authentication error, status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
}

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

func TestNursingManagementQueryRejectsMissingEncounterAndInvalidDateRange(t *testing.T) {
	if _, err := nursingManagementQuery(httptest.NewRequest(http.MethodGet, "/", nil)); err == nil {
		t.Fatal("missing emgSeq must be rejected")
	}
	request := httptest.NewRequest(http.MethodGet, "/?emgSeq=9&startTime=2026-07-22&endTime=2026-07-21", nil)
	if _, err := nursingManagementQuery(request); err == nil {
		t.Fatal("reversed date range must be rejected")
	}
}
