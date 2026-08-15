package platformauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"
	"time"
)

func TestIssueParseAndJWKS(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	manager, err := NewManager(Options{
		Issuer: "test-issuer", Audience: "test-services", KeyID: "test-key",
		PrivateKeyMaterial: base64.StdEncoding.EncodeToString(private),
	})
	if err != nil {
		t.Fatal(err)
	}
	issued, err := manager.Issue(42, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := manager.Parse(issued.Value)
	if err != nil {
		t.Fatal(err)
	}
	userID, err := manager.UserID(claims)
	if err != nil || userID != 42 || claims.ID != issued.SessionID {
		t.Fatalf("unexpected claims: user=%d claims=%+v err=%v", userID, claims, err)
	}
	keys := manager.JWKS()["keys"].([]map[string]any)
	if len(keys) != 1 || keys[0]["kid"] != "test-key" || keys[0]["crv"] != "Ed25519" {
		t.Fatalf("unexpected JWKS: %#v", keys)
	}
}

func TestManagerRejectsInvalidKey(t *testing.T) {
	if _, err := NewManager(Options{PrivateKeyMaterial: "not-base64"}); err == nil {
		t.Fatal("invalid signing key must be rejected")
	}
}

func TestManagerRejectsInconsistentPrivateKey(t *testing.T) {
	private := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	private[len(private)-1] ^= 0xff
	if _, err := NewManager(Options{PrivateKeyMaterial: base64.StdEncoding.EncodeToString(private)}); err == nil {
		t.Fatal("private key with a mismatched public half must be rejected")
	}
}
