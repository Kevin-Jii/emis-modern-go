package httpresponse

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"emis-unified-go/internal/logging"
)

func TestMiddlewareInjectsRequestIDAndTimestamp(t *testing.T) {
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":401,"errorCode":"AUTHENTICATION_REQUIRED","message":"登录已失效","msg":"登录已失效"}`))
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req = req.WithContext(logging.WithRequestID(req.Context(), "abc123"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["requestId"] != "abc123" || payload["timestamp"] == nil || payload["timestamp"] == "" {
		t.Fatalf("payload=%v", payload)
	}
	if rec.Header().Get("X-Request-ID") != "abc123" {
		t.Fatalf("header=%q", rec.Header().Get("X-Request-ID"))
	}
}

func TestMiddlewarePassthroughNonJSON(t *testing.T) {
	handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Body.String() != "ok" {
		t.Fatalf("body=%q", rec.Body.String())
	}
}
