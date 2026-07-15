package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestUserReferencePermissionKeepsProjectBoundary(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		101: {authz.BusinessCode(101, "OBSERVATION", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireUserReferencePermission(httptest.NewRecorder(), user, 101) {
		t.Fatal("same-project query permission should allow the staff selector")
	}
	denied := httptest.NewRecorder()
	if server.requireUserReferencePermission(denied, user, 202) {
		t.Fatal("staff selector permission must not cross project boundaries")
	}
	if denied.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden response, got %d", denied.Code)
	}
}
