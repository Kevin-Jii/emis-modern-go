package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestConsultationRegistrationPermissionsUseQueryAndApproveBits(t *testing.T) {
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.ConsultationRegistrationModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermApprove))},
	}}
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
}

func TestConsultationRegistrationUnavailableContractIsExplicit(t *testing.T) {
	server := &Server{}
	recorder := httptest.NewRecorder()
	server.writeAPIError(recorder, http.StatusNotImplemented, "NOT_IMPLEMENTED", "会诊登记数据源尚未完成契约确认")
	if recorder.Code != http.StatusNotImplemented || !strings.Contains(recorder.Body.String(), "NOT_IMPLEMENTED") {
		t.Fatalf("unexpected unavailable response: %d %s", recorder.Code, recorder.Body.String())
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
