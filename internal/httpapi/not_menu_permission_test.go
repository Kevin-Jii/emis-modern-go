package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

func TestNotMenuPermissionRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/modules/not-menu-permission", nil))

	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("expected an authenticated boundary, got status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestNotMenuPermissionRejectsUnsupportedMethods(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/modules/not-menu-permission", nil))

	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodGet || !strings.Contains(recorder.Body.String(), "METHOD_NOT_ALLOWED") {
		t.Fatalf("expected structured 405 for unsupported method, got status=%d allow=%q body=%s", recorder.Code, recorder.Header().Get("Allow"), recorder.Body.String())
	}
}

func TestNotMenuPermissionAvailabilityIsExplicit(t *testing.T) {
	availability := notMenuPermissionAvailability()
	if availability.ModuleCode != "not_menu_permission" || availability.SourcePrefix != "not-menu-permission" {
		t.Fatalf("unexpected module metadata: %+v", availability)
	}
	if availability.Status != "unavailable" || availability.ErrorCode != "MODULE_UNAVAILABLE" {
		t.Fatalf("missing unavailable boundary: %+v", availability)
	}
	if availability.TableName != "emis_not_menu_permission" || availability.LegacyRoute != "/permission" {
		t.Fatalf("unexpected legacy metadata: %+v", availability)
	}
	if availability.CapabilityScope != "module" || availability.BusinessAuthorizationEstablished || availability.RedirectSupported || availability.LegacyQueryContextTrusted {
		t.Fatalf("global capability widened the legacy contract: %+v", availability)
	}
}

func TestNotMenuPermissionModuleRegistrationsDeclareOnlyCapabilityPaths(t *testing.T) {
	server := &Server{}
	global := chi.NewRouter()
	server.registerNotMenuPermissionModuleRoute(global)
	project := chi.NewRouter()
	server.registerNotMenuPermissionRoutes(project)

	routes := make(map[string]bool)
	for _, router := range []*chi.Mux{global, project} {
		if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			routes[route] = true
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(routes) != 2 || !routes["/api/v1/modules/not-menu-permission"] || !routes["/not-menu-permission/capability"] {
		t.Fatalf("unexpected not-menu-permission routes: %#v", routes)
	}
}

func TestNotMenuPermissionProjectRouteRequiresAuthentication(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuPermissionRoutes)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/101/not-menu-permission/capability", nil))
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("project capability did not enforce authentication: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestNotMenuPermissionProjectRouteRejectsUnsupportedMethods(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuPermissionRoutes)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/v1/projects/101/not-menu-permission/capability?permission=101:NOT_MENU_PERMISSION:0001", strings.NewReader(`{"redirect":"/"}`)))
	if recorder.Code != http.StatusMethodNotAllowed || recorder.Header().Get("Allow") != http.MethodGet || !strings.Contains(recorder.Body.String(), "METHOD_NOT_ALLOWED") {
		t.Fatalf("unsafe project method was not rejected: status=%d allow=%q body=%s", recorder.Code, recorder.Header().Get("Allow"), recorder.Body.String())
	}
}

func TestNotMenuPermissionCapabilityAccessDoesNotCrossProjects(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectRoles: map[int64][]string{101: {"project-member"}}}
	if !server.requireNotMenuPermissionCapabilityAccess(httptest.NewRecorder(), user, 101) {
		t.Fatal("same-project membership should allow capability inspection")
	}
	denied := httptest.NewRecorder()
	if server.requireNotMenuPermissionCapabilityAccess(denied, user, 202) || denied.Code != http.StatusForbidden || !strings.Contains(denied.Body.String(), "PERMISSION_DENIED") {
		t.Fatalf("capability access crossed the server-side project boundary: status=%d body=%s", denied.Code, denied.Body.String())
	}

	clientClaimOnly := model.User{ProjectPermissions: map[int64][]string{
		101: {"101:NOT_MENU_PERMISSION:0001"},
	}}
	denied = httptest.NewRecorder()
	if server.requireNotMenuPermissionCapabilityAccess(denied, clientClaimOnly, 101) || denied.Code != http.StatusForbidden {
		t.Fatalf("a permission-looking value without server-side project membership was accepted: status=%d body=%s", denied.Code, denied.Body.String())
	}
}

func TestNotMenuPermissionProjectRouteRejectsInvalidPathProject(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.registerNotMenuPermissionRoutes)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/not-a-project/not-menu-permission/capability?projectId=101", nil))
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "VALIDATION_ERROR") {
		t.Fatalf("client-reported project ID replaced the path boundary: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestNotMenuPermissionAuthorizedCapabilityStaysUnavailable(t *testing.T) {
	server := &Server{}
	recorder := httptest.NewRecorder()
	server.writeNotMenuPermissionUnavailable(recorder, store.NotMenuPermissionProjectAvailability(101))

	var payload struct {
		Code      int                                 `json:"code"`
		ErrorCode string                              `json:"errorCode"`
		Data      model.NotMenuPermissionAvailability `json:"data"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusNotImplemented || payload.Code != http.StatusNotImplemented || payload.ErrorCode != "MODULE_UNAVAILABLE" {
		t.Fatalf("authorized capability must stop at 501: status=%d payload=%+v", recorder.Code, payload)
	}
	if payload.Data.ProjectID != 101 || payload.Data.BusinessAuthorizationEstablished || payload.Data.RedirectSupported {
		t.Fatalf("501 capability response widened the project contract: %+v", payload.Data)
	}
}
