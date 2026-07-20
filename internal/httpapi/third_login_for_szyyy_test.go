package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

func TestThirdLoginForSzyyyRouteRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/third-login-for-szyyy/entry", strings.NewReader(`{"employeeNo":"1001","systemId":"2002903","hospitalCode":"11"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("expected authentication requirement, got status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestThirdLoginForSzyyyPermissionIsProjectScoped(t *testing.T) {
	user := model.User{ProjectPermissions: map[int64][]string{
		101: {authz.BusinessCode(101, thirdLoginForSzyyyPermissionModule, thirdLoginForSzyyyPermissionAction)},
	}}
	if !authz.HasCustomBusinessPermission(user, 101, thirdLoginForSzyyyPermissionModule, thirdLoginForSzyyyPermissionAction) {
		t.Fatal("same-project third-login entry permission should pass")
	}
	if authz.HasCustomBusinessPermission(user, 202, thirdLoginForSzyyyPermissionModule, thirdLoginForSzyyyPermissionAction) {
		t.Fatal("third-login permission must not cross project boundaries")
	}
}

func TestThirdLoginForSzyyyMetadata(t *testing.T) {
	if store.ThirdLoginForSzyyySourcePrefix != "third-login-for-szyyy" || store.ThirdLoginForSzyyyTableName != "emis_third_login_for_szyyy" {
		t.Fatalf("unexpected module metadata: %s %s", store.ThirdLoginForSzyyySourcePrefix, store.ThirdLoginForSzyyyTableName)
	}
}
