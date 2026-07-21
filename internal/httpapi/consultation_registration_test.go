package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

func TestConsultationRegistrationPermissionsUseQueryAndApproveBits(t *testing.T) {
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.ConsultationRegistrationModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermApprove))},
	}, ProjectRoles: map[int64][]string{12: {"consultation-signer"}}}
	server := &Server{}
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

func TestConsultationRegistrationErrorsExposeSafeStatusCodes(t *testing.T) {
	server := &Server{}
	tests := []struct {
		err      error
		status   int
		codePart string
	}{
		{model.ErrConsultationRegistrationIdentityMismatch, http.StatusForbidden, "DATA_SCOPE_DENIED"},
		{store.ErrNotFound, http.StatusNotFound, "RESOURCE_NOT_FOUND"},
		{store.ErrConflict, http.StatusConflict, "CONCURRENT_MODIFICATION"},
		{store.ErrConsultationRegistrationExternalContractUnavailable, http.StatusNotImplemented, "EXTERNAL_CONTRACT_NOT_IMPLEMENTED"},
	}
	for _, test := range tests {
		recorder := httptest.NewRecorder()
		server.writeConsultationRegistrationError(recorder, test.err, "failed")
		if recorder.Code != test.status || !strings.Contains(recorder.Body.String(), test.codePart) {
			t.Fatalf("error %v returned %d %s", test.err, recorder.Code, recorder.Body.String())
		}
	}
}

func TestConsultationRegistrationModuleRouteRegistration(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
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

func TestConsultationRegistrationRoutesAreProjectScoped(t *testing.T) {
	handler := (&Server{}).routes()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/consultation-registration/consultants", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("registered route should reach authentication boundary, got %d", recorder.Code)
	}
}
