package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

type profileTestVerifier struct {
	user model.User
	err  error
}

func (v profileTestVerifier) Verify(context.Context, string) (model.User, error) {
	return v.user, v.err
}

func newProfileTestHandler(cfg config.Config, profile Profile, verifier identity.Verifier) http.Handler {
	return NewWithProfile(cfg, nil, integration.NewDisabledAdapters(), zap.NewNop(), profile, verifier)
}

func TestJWKSIsPublicAndMethodLimited(t *testing.T) {
	handler := newProfileTestHandler(config.Config{}, ProfilePlatform, nil)

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/.well-known/jwks.json", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("public JWKS request failed: status=%d body=%s", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "public, max-age=300" {
		t.Fatalf("unexpected JWKS cache policy: %q", response.Header().Get("Cache-Control"))
	}
	var document struct {
		Keys []map[string]any `json:"keys"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Keys) != 1 || document.Keys[0]["alg"] != "EdDSA" {
		t.Fatalf("unexpected JWKS document: %#v", document.Keys)
	}

	head := httptest.NewRecorder()
	handler.ServeHTTP(head, httptest.NewRequest(http.MethodHead, "/.well-known/jwks.json", nil))
	if head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Fatalf("unexpected JWKS HEAD response: status=%d body=%s", head.Code, head.Body.String())
	}

	methodNotAllowed := httptest.NewRecorder()
	handler.ServeHTTP(methodNotAllowed, httptest.NewRequest(http.MethodPost, "/.well-known/jwks.json", nil))
	if methodNotAllowed.Code != http.StatusMethodNotAllowed {
		t.Fatalf("JWKS accepted POST: status=%d body=%s", methodNotAllowed.Code, methodNotAllowed.Body.String())
	}
}

func TestTokenIntrospectionRequiresServiceCredentials(t *testing.T) {
	cfg := config.Config{Auth: config.AuthConfig{IntrospectionServiceToken: "service-secret"}}
	handler := newProfileTestHandler(cfg, ProfilePlatform, profileTestVerifier{user: model.User{ID: 7}})

	for _, credential := range []string{"", "wrong-secret"} {
		request := httptest.NewRequest(http.MethodPost, "/oauth2/introspect", strings.NewReader("token=valid-token"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if credential != "" {
			request.Header.Set("X-EMIS-Service-Token", credential)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "INVALID_SERVICE_CREDENTIALS") {
			t.Fatalf("credential %q was not rejected: status=%d body=%s", credential, response.Code, response.Body.String())
		}
	}
}

func TestTokenIntrospectionReturnsInactiveForInvalidToken(t *testing.T) {
	cfg := config.Config{Auth: config.AuthConfig{IntrospectionServiceToken: "service-secret"}}
	handler := newProfileTestHandler(cfg, ProfilePlatform, profileTestVerifier{err: identity.ErrInactiveToken})
	request := httptest.NewRequest(http.MethodPost, "/oauth2/introspect", strings.NewReader("token=invalid-token"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("X-EMIS-Service-Token", "service-secret")
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("invalid token introspection returned status %d: %s", response.Code, response.Body.String())
	}
	var payload struct {
		Active bool `json:"active"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Active {
		t.Fatalf("invalid token was reported active: %s", response.Body.String())
	}
}

func TestServiceForPath(t *testing.T) {
	tests := []struct {
		path string
		want Profile
	}{
		{path: "/healthz", want: ProfilePlatform},
		{path: "/.well-known/jwks.json", want: ProfilePlatform},
		{path: "/api/v1/auth/me", want: ProfilePlatform},
		{path: "/api/v1/projects/12", want: ProfilePlatform},
		{path: "/api/v1/projects/12/users", want: ProfilePlatform},
		{path: "/api/v1/projects/12/application-center", want: ProfileEmergency},
		{path: "/api/v1/projects/12/application-center/applications", want: ProfilePlatform},
		{path: "/api/v1/projects/12/application-center/applications/7/menus", want: ProfilePlatform},
		{path: "/api/v1/projects/12/application-center/application-catalog", want: ProfilePlatform},
		{path: "/api/v1/projects/12/application-center/application-copies", want: ProfilePlatform},
		{path: "/api/v1/projects/12/patients", want: ProfileEmergency},
		{path: "/api/v1/projects/12/triage/mass-casualty-events/3", want: ProfileEmergency},
		{path: "/emis/ca/sign/createAuth.json", want: ProfileEmergency},
		{path: "/cdr/emis/sso/check.json", want: ProfileEmergency},
		{path: "/api/v1/dynamic-forms", want: ProfileFirstAid},
		{path: "/api/v1/projects/12/first-aid/patients", want: ProfileFirstAid},
		{path: "/api/v1/projects/12/dynamic-form-records/7", want: ProfileFirstAid},
		{path: "/api/v1/projects/12/aesthetic/bootstrap", want: ProfileAesthetic},
		{path: "/firstaid/patients.json", want: ProfileFirstAid},
		{path: "/cdr/firstaid/patients.json", want: ProfileFirstAid},
		{path: "/api/v1/projects/12/patients-extra", want: ProfilePlatform},
		{path: "/api/v1/projects/12/first-aid-private", want: ProfilePlatform},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			if got := serviceForPath(test.path); got != test.want {
				t.Fatalf("serviceForPath(%q)=%q, want %q", test.path, got, test.want)
			}
		})
	}
}

func TestPlatformProfileProxiesBusinessRoutes(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		configure  func(*config.Config, string)
		upstreamID string
	}{
		{
			name: "emergency", path: "/api/v1/projects/12/patients?state=waiting", upstreamID: "emergency",
			configure: func(cfg *config.Config, target string) { cfg.Services.EmergencyURL = target },
		},
		{
			name: "first-aid", path: "/api/v1/projects/12/first-aid/patients?state=active", upstreamID: "first-aid",
			configure: func(cfg *config.Config, target string) { cfg.Services.FirstAidURL = target },
		},
		{
			name: "aesthetic", path: "/api/v1/projects/12/aesthetic/bootstrap?locale=zh-CN", upstreamID: "aesthetic",
			configure: func(cfg *config.Config, target string) { cfg.Services.AestheticURL = target },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.RequestURI() != test.path {
					t.Errorf("proxy changed request target: got %q want %q", r.URL.RequestURI(), test.path)
				}
				w.Header().Set("X-Upstream-Service", test.upstreamID)
				w.WriteHeader(http.StatusAccepted)
			}))
			defer upstream.Close()

			cfg := config.Config{}
			test.configure(&cfg, upstream.URL)
			handler := newProfileTestHandler(cfg, ProfilePlatform, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))

			if response.Code != http.StatusAccepted || response.Header().Get("X-Upstream-Service") != test.upstreamID {
				t.Fatalf("route was not proxied to %s: status=%d headers=%v body=%s", test.upstreamID, response.Code, response.Header(), response.Body.String())
			}
		})
	}
}

func TestUnifiedCompatibilityProfileProxiesAestheticRoutes(t *testing.T) {
	const path = "/api/v1/projects/12/aesthetic/customers?page=2&pageSize=20"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RequestURI() != path {
			t.Errorf("proxy changed request target: got %q want %q", r.URL.RequestURI(), path)
		}
		w.Header().Set("X-Upstream-Service", "aesthetic")
		w.WriteHeader(http.StatusAccepted)
	}))
	defer upstream.Close()

	cfg := config.Config{Services: config.ServicesConfig{AestheticURL: upstream.URL}}
	handler := newProfileTestHandler(cfg, ProfileUnified, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))

	if response.Code != http.StatusAccepted || response.Header().Get("X-Upstream-Service") != "aesthetic" {
		t.Fatalf("unified compatibility route was not proxied to aesthetic: status=%d headers=%v body=%s", response.Code, response.Header(), response.Body.String())
	}
}

func TestUnifiedCompatibilityProfileKeepsLegacyBusinessRoutesLocal(t *testing.T) {
	upstreamCalled := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalled = true
		w.WriteHeader(http.StatusAccepted)
	}))
	defer upstream.Close()

	cfg := config.Config{Services: config.ServicesConfig{EmergencyURL: upstream.URL}}
	handler := newProfileTestHandler(cfg, ProfileUnified, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects/12/patients", nil))

	if upstreamCalled {
		t.Fatal("unified compatibility profile unexpectedly proxied a legacy emergency route")
	}
	if response.Code == http.StatusAccepted {
		t.Fatalf("legacy emergency route returned upstream status: body=%s", response.Body.String())
	}
}

// TestPlatformProfileKeepsApplicationConfigurationLocal 防止应用配置接口被误转发到未启动的急诊服务。
func TestPlatformProfileKeepsApplicationConfigurationLocal(t *testing.T) {
	handler := newProfileTestHandler(config.Config{}, ProfilePlatform, nil)
	for _, path := range []string{
		"/api/v1/projects/12/application-center/applications",
		"/api/v1/projects/12/application-center/applications/7/menus",
		"/api/v1/projects/12/application-center/application-catalog",
		"/api/v1/projects/12/application-center/application-copies",
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("platform application configuration route was not handled locally: path=%s status=%d body=%s", path, response.Code, response.Body.String())
		}
	}
}

func TestBusinessProfilesRejectRoutesOutsideTheirBoundary(t *testing.T) {
	tests := []struct {
		name    string
		profile Profile
		path    string
	}{
		{name: "emergency rejects first-aid", profile: ProfileEmergency, path: "/api/v1/projects/12/first-aid/patients"},
		{name: "emergency rejects platform", profile: ProfileEmergency, path: "/api/v1/auth/me"},
		{name: "first-aid rejects emergency", profile: ProfileFirstAid, path: "/api/v1/projects/12/patients"},
		{name: "first-aid rejects platform", profile: ProfileFirstAid, path: "/api/v1/auth/me"},
		{name: "aesthetic rejects emergency", profile: ProfileAesthetic, path: "/api/v1/projects/12/patients"},
		{name: "aesthetic rejects platform", profile: ProfileAesthetic, path: "/api/v1/auth/me"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := newProfileTestHandler(config.Config{}, test.profile, profileTestVerifier{err: errors.New("not called")})
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
			if response.Code != http.StatusNotFound || !strings.Contains(response.Body.String(), "SERVICE_ROUTE_NOT_FOUND") {
				t.Fatalf("out-of-bound route was not rejected: status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestAestheticProfileHealthIdentifiesService(t *testing.T) {
	handler := newProfileTestHandler(config.Config{}, ProfileAesthetic, profileTestVerifier{err: errors.New("not called")})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "emis-aesthetic") {
		t.Fatalf("unexpected aesthetic health response: status=%d body=%s", response.Code, response.Body.String())
	}
}
