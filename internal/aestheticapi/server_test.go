package aestheticapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/model"
)

type fakeVerifier struct {
	user  model.User
	err   error
	token string
	calls int
}

func (v *fakeVerifier) Verify(_ context.Context, token string) (model.User, error) {
	v.calls++
	v.token = token
	return v.user, v.err
}

func TestHealthDoesNotRequireIdentity(t *testing.T) {
	verifier := &fakeVerifier{}
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if verifier.calls != 0 {
		t.Fatal("health endpoint must not call the identity service")
	}
}

func TestBootstrapAuthenticatesAndChecksProjectAccess(t *testing.T) {
	verifier := &fakeVerifier{user: model.User{
		ID: 7, ProjectRoles: map[int64][]string{12: {"aesthetic-consultant"}},
	}}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/bootstrap", nil)
	request.Header.Set("Authorization", "Bearer signed-token")
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if verifier.calls != 1 || verifier.token != "signed-token" {
		t.Fatalf("unexpected verification: calls=%d token=%q", verifier.calls, verifier.token)
	}
	var payload struct {
		Data aesthetic.Bootstrap `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Data.ProjectID != 12 || len(payload.Data.Modules) != 3 {
		t.Fatalf("unexpected payload: %+v", payload.Data)
	}
}

func TestBootstrapRejectsMissingBearerToken(t *testing.T) {
	verifier := &fakeVerifier{}
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/bootstrap", nil))
	if response.Code != http.StatusUnauthorized || verifier.calls != 0 {
		t.Fatalf("status=%d calls=%d body=%s", response.Code, verifier.calls, response.Body.String())
	}
}

func TestBootstrapRejectsInactiveToken(t *testing.T) {
	verifier := &fakeVerifier{err: errors.New("inactive")}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/bootstrap", nil)
	request.Header.Set("Authorization", "Bearer expired")
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestBootstrapRejectsUserOutsideProject(t *testing.T) {
	verifier := &fakeVerifier{user: model.User{ID: 7, ProjectRoles: map[int64][]string{99: {"viewer"}}}}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/aesthetic/bootstrap", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestBootstrapRejectsInvalidProjectID(t *testing.T) {
	verifier := &fakeVerifier{}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/projects/not-a-number/aesthetic/bootstrap", nil)
	request.Header.Set("Authorization", "Bearer valid")
	response := httptest.NewRecorder()
	New(aesthetic.NewService(), verifier).ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || verifier.calls != 0 {
		t.Fatalf("status=%d calls=%d body=%s", response.Code, verifier.calls, response.Body.String())
	}
}
