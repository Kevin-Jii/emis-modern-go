package identity

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRemoteVerifierLoadsProjectAuthorization(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-EMIS-Service-Token") != "service-secret" {
			t.Fatal("missing service credential")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"active":true,"identity":{"userId":7,"userName":"doctor","projectRoles":{"12":["physician"]},"projectPermissions":{"12":["12:FIRST_AID_PATIENT:0001"]},"projectAdmins":{"12":false},"projectMenuGrants":{},"projectRoleIds":{},"projectDataScopes":{"12":[{"roleId":3,"scope":"ALL","departmentIds":[]}]}}}`))
	}))
	defer server.Close()

	verifier, err := NewRemoteVerifier(server.URL, "service-secret")
	if err != nil {
		t.Fatal(err)
	}
	user, err := verifier.Verify(context.Background(), "signed-token")
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != 7 || !HasProjectAccess(user, 12) || len(user.ProjectDataScopes[12]) != 1 {
		t.Fatalf("unexpected identity: %+v", user)
	}
}

func TestRemoteVerifierRejectsInactiveToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"active":false}`))
	}))
	defer server.Close()
	verifier, err := NewRemoteVerifier(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(context.Background(), "expired"); err == nil {
		t.Fatal("inactive token must be rejected")
	}
}

func TestRemoteVerifierDoesNotForwardServiceCredentialOnRedirect(t *testing.T) {
	redirectFollowed := make(chan struct{}, 1)
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		redirectFollowed <- struct{}{}
	}))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-EMIS-Service-Token") != "service-secret" {
			t.Fatal("missing service credential on the configured endpoint")
		}
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer server.Close()

	verifier, err := NewRemoteVerifier(server.URL, "service-secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.Verify(context.Background(), "signed-token"); err == nil {
		t.Fatal("redirecting introspection endpoint must be rejected")
	}
	select {
	case <-redirectFollowed:
		t.Fatal("introspection redirect was followed")
	default:
	}
}
