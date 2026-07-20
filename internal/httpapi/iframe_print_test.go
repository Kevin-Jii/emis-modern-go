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

func TestIframePrintPermissionRequiresProjectQueryBit(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, iframePrintPermissionModule, authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireIframePrintPermission(httptest.NewRecorder(), user, 12) {
		t.Fatal("iframe print query permission should be accepted")
	}
	denied := httptest.NewRecorder()
	if server.requireIframePrintPermission(denied, user, 13) || denied.Code != http.StatusForbidden {
		t.Fatalf("iframe print permission crossed project boundary: status=%d", denied.Code)
	}
}

func TestIframePrintCapabilityRequiresAuthentication(t *testing.T) {
	handler := New(config.Config{}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/not-menu-iframe-print/capability", strings.NewReader("")))
	if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), "AUTHENTICATION_REQUIRED") {
		t.Fatalf("unexpected iframe print authentication response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
