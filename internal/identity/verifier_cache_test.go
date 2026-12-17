package identity

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRemoteVerifierCachesIntrospection(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"active":true,"identity":{"userId":7,"userName":"doctor"}}`))
	}))
	defer server.Close()
	verifier, err := NewRemoteVerifier(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	verifier.now = func() time.Time { return now }
	for range 3 {
		if _, err := verifier.Verify(context.Background(), "token"); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 introspection call within TTL, got %d", calls.Load())
	}
	now = now.Add(introspectionCacheTTL + time.Second)
	if _, err := verifier.Verify(context.Background(), "token"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected re-introspection after TTL, got %d calls", calls.Load())
	}
}

func TestRemoteVerifierStaleOnPlatformFailure(t *testing.T) {
	var fail atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"active":true,"identity":{"userId":7}}`))
	}))
	defer server.Close()
	verifier, err := NewRemoteVerifier(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	verifier.now = func() time.Time { return now }
	if _, err := verifier.Verify(context.Background(), "token"); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	now = now.Add(2 * time.Minute) // 过 TTL、未过陈旧上限
	user, err := verifier.Verify(context.Background(), "token")
	if err != nil || user.ID != 7 {
		t.Fatalf("expected stale identity, got %+v err=%v", user, err)
	}
	now = now.Add(introspectionStaleMaxAge) // 超过陈旧上限 fail-closed
	if _, err := verifier.Verify(context.Background(), "token"); err == nil {
		t.Fatal("expected failure after stale window")
	}
}

func TestRemoteVerifierNegativeCache(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"active":false}`))
	}))
	defer server.Close()
	verifier, err := NewRemoteVerifier(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	verifier.now = func() time.Time { return now }
	for range 3 {
		if _, err := verifier.Verify(context.Background(), "bad"); err == nil {
			t.Fatal("inactive token must be rejected")
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("expected negative cache to merge calls, got %d", calls.Load())
	}
	now = now.Add(introspectionNegativeTTL + time.Second)
	_, _ = verifier.Verify(context.Background(), "bad")
	if calls.Load() != 2 {
		t.Fatalf("expected re-check after negative TTL, got %d calls", calls.Load())
	}
}
