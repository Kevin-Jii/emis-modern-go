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

func TestNotMenuIframePrintRouteRegistrationRequiresAuthentication(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuIframePrintRoutes)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/not-menu-iframe-print/capability", nil))

	if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected unauthenticated capability response: status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestNotMenuIframePrintRouteRegistrationRejectsUnsupportedMethods(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuIframePrintRoutes)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/projects/12/not-menu-iframe-print/capability", strings.NewReader(`{"html":"<p>must not be accepted</p>","url":"https://example.test"}`)))

	if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("unsafe capability input was not rejected: status=%d allow=%q body=%s", response.Code, response.Header().Get("Allow"), response.Body.String())
	}
}

func TestNotMenuIframePrintPermissionDoesNotCrossProjects(t *testing.T) {
	server := &Server{}
	permission := authz.BusinessCode(12, iframePrintPermissionModule, authz.PermissionMaskCode(authz.PermQuery))
	user := model.User{ProjectPermissions: map[int64][]string{12: {permission}}}

	if !server.requireIframePrintPermission(httptest.NewRecorder(), user, 12) {
		t.Fatal("same-project query bit should authorize capability inspection")
	}
	denied := httptest.NewRecorder()
	if server.requireIframePrintPermission(denied, user, 13) {
		t.Fatalf("print capability permission crossed project boundary: status=%d", denied.Code)
	}
}
