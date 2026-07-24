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

func TestPatientOperationRoutesRequireAuthentication(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerPatientOperationRoutes)
	paths := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/projects/12/patients/statistics"},
		{http.MethodGet, "/api/v1/projects/12/patients/health-education/catalog"},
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

func TestPatientOperationDateRange(t *testing.T) {
	if !validPatientOperationDateRange("2026-07-01", "2026-07-23") {
		t.Fatal("valid date range was rejected")
	}
	if validPatientOperationDateRange("2026-07-24", "2026-07-23") || validPatientOperationDateRange("07/01/2026", "") {
		t.Fatal("invalid patient operation date range was accepted")
	}
}
