package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestDictionaryPermissionAcceptsAnyProjectQueryBit(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		101: {authz.BusinessCode(101, "TRIAGE", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	if !server.requireDictionaryPermission(httptest.NewRecorder(), user, 101) {
		t.Fatal("shared reference data should be available to an authorized project page")
	}
	denied := httptest.NewRecorder()
	if server.requireDictionaryPermission(denied, user, 202) {
		t.Fatal("dictionary permission must not cross project boundaries")
	}
	if denied.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden response, got %d", denied.Code)
	}
}
