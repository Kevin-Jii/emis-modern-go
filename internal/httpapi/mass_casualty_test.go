package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestMassCasualtyPermissionAcceptsEitherInjuryModule(t *testing.T) {
	server := &Server{}
	for _, module := range massCasualtyPermissionModules {
		user := model.User{ProjectPermissions: map[int64][]string{
			12: {authz.BusinessCode(12, module, authz.PermissionMaskCode(authz.PermQuery|authz.PermCreate|authz.PermUpdate|authz.PermDelete))},
		}}
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
			if !server.requireMassCasualtyPermission(httptest.NewRecorder(), user, 12, method) {
				t.Fatalf("module %s should authorize %s", module, method)
			}
		}
	}
}

func TestMassCasualtyPermissionSeparatesProjectsAndBits(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, "PRE_TRIAGE_INJURY", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	for _, test := range []struct {
		projectID int64
		method    string
	}{
		{projectID: 13, method: http.MethodGet},
		{projectID: 12, method: http.MethodPost},
	} {
		response := httptest.NewRecorder()
		if server.requireMassCasualtyPermission(response, user, test.projectID, test.method) {
			t.Fatalf("unexpected permission for project=%d method=%s", test.projectID, test.method)
		}
		if response.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", response.Code)
		}
	}
}

func TestMassCasualtyPathMethodsUseRESTSemantics(t *testing.T) {
	if !massCasualtyPathAllowsMethod(0, http.MethodGet) || !massCasualtyPathAllowsMethod(0, http.MethodPost) {
		t.Fatal("collection must support GET and POST")
	}
	if !massCasualtyPathAllowsMethod(9, http.MethodPut) || !massCasualtyPathAllowsMethod(9, http.MethodDelete) {
		t.Fatal("detail must support PUT and DELETE")
	}
	if massCasualtyPathAllowsMethod(9, http.MethodPost) || massCasualtyPathAllowsMethod(0, http.MethodDelete) {
		t.Fatal("legacy all-POST semantics must not leak into the REST resource")
	}
}

func TestMassCasualtyMemberPathMethodsUsePartialUpdateSemantics(t *testing.T) {
	if !massCasualtyMemberPathAllowsMethod(0, http.MethodGet) {
		t.Fatal("member collection must support GET")
	}
	if !massCasualtyMemberPathAllowsMethod(9, http.MethodPatch) || !massCasualtyMemberPathAllowsMethod(9, http.MethodDelete) {
		t.Fatal("member detail must support PATCH and DELETE")
	}
	if massCasualtyMemberPathAllowsMethod(9, http.MethodPost) || massCasualtyMemberPathAllowsMethod(0, http.MethodPost) {
		t.Fatal("unreviewed legacy POST semantics must not leak into member resources")
	}
}
