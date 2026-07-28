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

func TestFirstAidRoutesRequireAuthentication(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerFirstAidRoutes)
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/first-aid/bootstrap"},
		{http.MethodGet, "/api/v1/projects/12/dynamic-forms"},
		{http.MethodPut, "/api/v1/projects/12/dynamic-forms/form_1"},
		{http.MethodGet, "/api/v1/projects/12/dynamic-form-records"},
		{http.MethodPost, "/api/v1/projects/12/dynamic-form-records"},
		{http.MethodGet, "/api/v1/projects/12/first-aid/dynamic-forms"},
		{http.MethodPut, "/api/v1/projects/12/first-aid/dynamic-forms/form_1"},
		{http.MethodGet, "/api/v1/projects/12/first-aid/dynamic-form-records"},
		{http.MethodPost, "/api/v1/projects/12/first-aid/dynamic-form-records"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(request.method, request.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
}

func TestFirstAidPermissionIsProjectScoped(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.DynamicFormDesignModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
	}}
	if !server.requireFirstAidPermission(httptest.NewRecorder(), user, 12, model.DynamicFormDesignModule, authz.PermQuery) {
		t.Fatal("query permission should be accepted")
	}
	if server.requireFirstAidPermission(httptest.NewRecorder(), user, 12, model.DynamicFormDesignModule, authz.PermCreate) {
		t.Fatal("query/update mask must not authorize create")
	}
	if server.requireFirstAidPermission(httptest.NewRecorder(), user, 13, model.DynamicFormDesignModule, authz.PermQuery) {
		t.Fatal("permission must not cross projects")
	}
}

func TestDecodeFirstAidDynamicFormValidatesIdentityAndShape(t *testing.T) {
	request := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{
		"id":"form_1","code":"CHEST_PAIN","name":"胸痛评估","status":"draft",
		"fields":[],"settings":{"columns":2},"storageVersion":3
	}`))
	definition, form, err := decodeFirstAidDynamicForm(request, 12, "form_1", model.User{Username: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if form.Code != "CHEST_PAIN" || form.StorageVersion != 3 || !strings.Contains(string(definition), `"projectId":"12"`) {
		t.Fatalf("unexpected normalized form: form=%+v definition=%s", form, definition)
	}

	invalid := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"id":"other","code":"bad code","name":"","status":"active","fields":{},"settings":{}}`))
	if _, _, err := decodeFirstAidDynamicForm(invalid, 12, "form_1", model.User{}); err == nil {
		t.Fatal("invalid dynamic form must be rejected")
	}
}
