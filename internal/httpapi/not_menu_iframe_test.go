package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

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
	user := model.User{
		ProjectRoles:       map[int64][]string{101: {"iframe-reader"}},
		ProjectPermissions: map[int64][]string{101: {permission}},
	}
	if !canQueryNotMenuIframe(user, 101) {
		t.Fatalf("expected project member with query permission %q to be authorized", permission)
	}
	if canQueryNotMenuIframe(user, 202) {
		t.Fatal("iframe permission must not cross project boundaries")
	}
	user.ProjectRoles = nil
	if canQueryNotMenuIframe(user, 101) {
		t.Fatal("query permission without project membership must be denied")
	}
	user.ProjectRoles = map[int64][]string{101: {"iframe-reader"}}
	user.ProjectPermissions = nil
	if canQueryNotMenuIframe(user, 101) {
		t.Fatal("project membership without NOT_MENU_IFRAME query permission must be denied")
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

func TestRegisterNotMenuIframeRoutesReachesAuthenticationBoundary(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuIframeRoutes)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/101/not-menu-iframe", nil))
	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("module route did not reach authentication boundary: status=%d body=%s", response.Code, response.Body.String())
	}
}
