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

func TestNotMenuIframeRouteRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/101/not-menu-iframe", nil))
	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected iframe auth response: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestNotMenuIframeUsesProjectScopedQueryPermission(t *testing.T) {
	permission := authz.BusinessCode(101, notMenuIframePermissionModule, authz.PermissionMaskCode(authz.PermQuery))
	user := model.User{ProjectPermissions: map[int64][]string{101: {permission}}}
	if !authz.HasBusinessPermission(user, 101, notMenuIframePermissionModule, authz.PermQuery) {
		t.Fatalf("expected project query permission %q", permission)
	}
	if authz.HasBusinessPermission(user, 202, notMenuIframePermissionModule, authz.PermQuery) {
		t.Fatal("iframe permission must not cross project boundaries")
	}
}

func TestNotMenuIframeRouteRejectsInvalidProjectBeforeAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/nope/not-menu-iframe", nil))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "VALIDATION_ERROR") {
		t.Fatalf("unexpected iframe validation response: status=%d body=%s", response.Code, response.Body.String())
	}
}
