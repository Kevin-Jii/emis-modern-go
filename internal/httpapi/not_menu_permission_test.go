package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"emis-unified-go/internal/config"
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

	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for unsupported method, got %d", recorder.Code)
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
}
