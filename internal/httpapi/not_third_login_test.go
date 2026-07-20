package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/model"
)

func TestNotThirdLoginRouteRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-third-login/entry", strings.NewReader(`{"employeeNo":"E-1","systemId":"SYS-1","hospitalCode":"11"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("expected authentication requirement, got status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestNotThirdLoginPermissionIsProjectScopedCustomAction(t *testing.T) {
	user := model.User{ProjectPermissions: map[int64][]string{101: {authz.BusinessCode(101, notThirdLoginModule, notThirdLoginAction)}}}
	if !authz.HasCustomBusinessPermission(user, 101, notThirdLoginModule, notThirdLoginAction) {
		t.Fatal("same-project entry permission should pass")
	}
	if authz.HasCustomBusinessPermission(user, 202, notThirdLoginModule, notThirdLoginAction) {
		t.Fatal("entry permission must not cross project boundaries")
	}
}
