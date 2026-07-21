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

func TestRegistrationEditRoutesRequireAuthentication(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerRegistrationEditRoutes)
	tests := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/projects/12/pre-triage/empbyempseq?emgSeq=1"},
		{http.MethodGet, "/api/v1/projects/12/pre-triage/yyfz-dictionary-info-list"},
		{http.MethodGet, "/api/v1/projects/12/rescue-observation/emis-bed-inf-by-type-code?emgSeq=1"},
		{http.MethodPut, "/api/v1/projects/12/registrations/emg-info"},
		{http.MethodGet, "/api/v1/projects/12/registrations/base-org-depart-list-by-page"},
		{http.MethodGet, "/api/v1/projects/12/registrations/sql-info-by-emg-seq?emgSeq=1"},
		{http.MethodPut, "/api/v1/projects/12/registrations/sql-info-by-emg-seq"},
		{http.MethodDelete, "/api/v1/projects/12/registrations/sql-info-by-emg-seq?sqlSeq=1&version=1"},
		{http.MethodDelete, "/api/v1/projects/12/registrations/del-by-id?sqlSeq=1&version=1"},
	}
	for _, test := range tests {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(test.method, test.path, nil)
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s bypassed authentication: status=%d body=%s", test.method, test.path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestRegistrationEditLegacyDeleteAliasRejectsGET(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerRegistrationEditRoutes)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet,
		"/api/v1/projects/12/registrations/del-by-id?sqlSeq=1&version=1", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("legacy deletion path must never mutate through GET, got %d", recorder.Code)
	}
}

func TestDecodeRegistrationEditInputAcceptsNestedAndLegacyTopLevelFields(t *testing.T) {
	request := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{
		"emgSeq":"41", "version":2,
		"fields":{"cstNam":"张三","emgDat":"2026-07-21 09:30:00"},
		"nrsSco":0, "chkLvlCod":"2"
	}`))
	input, err := decodeRegistrationEditInput(request)
	if err != nil {
		t.Fatal(err)
	}
	if input.EmgSeq != 41 || input.Version != 2 || input.Fields["cstNam"] != "张三" || input.Fields["nrsSco"] == nil {
		t.Fatalf("registration edit fields were not preserved: %+v", input)
	}
}

func TestRegistrationEditPermissionIsProjectScopedAndUsesCRUDMask(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.RegistrationEditPermissionModule,
			authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
	}}
	if !server.requireRegistrationEditPermission(httptest.NewRecorder(), user, 12, authz.PermQuery) {
		t.Fatal("query bit should authorize registration edit reads")
	}
	if !server.requireRegistrationEditPermission(httptest.NewRecorder(), user, 12, authz.PermUpdate) {
		t.Fatal("update bit should authorize registration updates")
	}
	if server.requireRegistrationEditPermission(httptest.NewRecorder(), user, 12, authz.PermDelete) {
		t.Fatal("query/update mask must not authorize outcome deletion")
	}
	if server.requireRegistrationEditPermission(httptest.NewRecorder(), user, 13, authz.PermQuery) {
		t.Fatal("registration edit permission must not cross project boundaries")
	}
}

func TestDecodeRegistrationEditOutcomeInputRequiresExplicitVersionField(t *testing.T) {
	request := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{
		"sqlSeq":"9", "emgSeq":41, "sqlDat":"2026-07-21 10:30:00", "version":3
	}`))
	input, err := decodeRegistrationEditOutcomeInput(request)
	if err != nil {
		t.Fatal(err)
	}
	if input.SQLSeq != 9 || input.EmgSeq != 41 || input.Version != 3 {
		t.Fatalf("unexpected outcome input: %+v", input)
	}
}
