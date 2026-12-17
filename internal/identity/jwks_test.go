package identity

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestRemoteVerifierRejectsInvalidJWTLocally(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var introspections atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/jwks.json", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"keys":[{"kty":"OKP","crv":"Ed25519","kid":"k1","x":"` +
			base64.RawURLEncoding.EncodeToString(public) + `"}]}`))
	})
	mux.HandleFunc("/oauth2/introspect", func(w http.ResponseWriter, _ *http.Request) {
		introspections.Add(1)
		_, _ = w.Write([]byte(`{"active":true,"identity":{"userId":7}}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	verifier, err := NewRemoteVerifier(server.URL+"/oauth2/introspect", "")
	if err != nil {
		t.Fatal(err)
	}
	sign := func(expires time.Time) string {
		token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.RegisteredClaims{
			Issuer: expectedIssuer, Audience: jwt.ClaimStrings{"emis-services", "emis-emergency"},
			Subject: "7", ID: "session", ExpiresAt: jwt.NewNumericDate(expires),
		})
		token.Header["kid"] = "k1"
		value, err := token.SignedString(private)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	if _, err := verifier.Verify(context.Background(), sign(time.Now().Add(time.Hour))); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if introspections.Load() != 1 {
		t.Fatalf("valid token should introspect once, got %d", introspections.Load())
	}
	if _, err := verifier.Verify(context.Background(), sign(time.Now().Add(-time.Hour))); err == nil {
		t.Fatal("expired token must be rejected")
	}
	tampered := sign(time.Now().Add(time.Hour))
	parts := strings.Split(tampered, ".")
	parts[2] = base64.RawURLEncoding.EncodeToString(make([]byte, 64))
	if _, err := verifier.Verify(context.Background(), strings.Join(parts, ".")); err == nil {
		t.Fatal("tampered token must be rejected")
	}
	if introspections.Load() != 1 {
		t.Fatalf("invalid tokens must not reach introspection, got %d calls", introspections.Load())
	}
}

func TestRemoteVerifierAudiencePerService(t *testing.T) {
	verifier := &RemoteVerifier{audience: "emis-emergency"}
	if err := verifier.checkAudience([]string{"emis-services", "emis-emergency", "emis-firstaid"}); err != nil {
		t.Fatalf("own audience must pass: %v", err)
	}
	if err := verifier.checkAudience([]string{"emis-firstaid"}); err == nil {
		t.Fatal("other service audience must be rejected")
	}
	if err := verifier.checkAudience([]string{"emis-services"}); err != nil {
		t.Fatalf("legacy audience must fall back, got %v", err)
	}
}
