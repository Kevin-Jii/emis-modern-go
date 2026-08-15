package aestheticapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/logging"
)

type readinessStub struct {
	err   error
	calls int
}

func (s *readinessStub) PingContext(context.Context) error {
	s.calls++
	return s.err
}

func TestReadyChecksDatabase(t *testing.T) {
	checker := &readinessStub{}
	handler := NewWithRuntime(aesthetic.NewService(), nil, RuntimeOptions{Readiness: checker})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if response.Code != http.StatusOK || checker.calls != 1 {
		t.Fatalf("status=%d calls=%d body=%s", response.Code, checker.calls, response.Body.String())
	}
}

func TestReadyFailsWhenDatabaseIsUnavailable(t *testing.T) {
	checker := &readinessStub{err: errors.New("database unavailable")}
	handler := NewWithRuntime(aesthetic.NewService(), nil, RuntimeOptions{Readiness: checker})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if response.Code != http.StatusServiceUnavailable || checker.calls != 1 {
		t.Fatalf("status=%d calls=%d body=%s", response.Code, checker.calls, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"code":"NOT_READY"`) {
		t.Fatalf("unexpected body %s", response.Body.String())
	}
}

func TestRuntimePropagatesRequestIDAndExposesMetrics(t *testing.T) {
	core, observed := observer.New(zap.InfoLevel)
	runtime := newHTTPRuntime(RuntimeOptions{Logger: zap.New(core)})
	handler := runtime.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := logging.RequestID(r.Context()); got != "request-123" {
			t.Fatalf("request ID in context = %q", got)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))
	request := httptest.NewRequest(http.MethodPost, "/customers?token=secret", nil)
	request.Header.Set(requestIDHeader, "request-123")
	request.RemoteAddr = "192.0.2.1:4321"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if got := response.Header().Get(requestIDHeader); got != "request-123" {
		t.Fatalf("response request ID = %q", got)
	}
	entries := observed.FilterMessage("HTTP request completed").All()
	if len(entries) != 1 {
		t.Fatalf("access log entries = %d", len(entries))
	}
	fields := entries[0].ContextMap()
	if fields["request_id"] != "request-123" || fields["path"] != "/customers" || fields["status"] != int64(http.StatusCreated) {
		t.Fatalf("access log fields = %#v", fields)
	}
	if strings.Contains(fields["path"].(string), "secret") {
		t.Fatalf("query leaked into access log: %#v", fields)
	}

	metricsResponse := httptest.NewRecorder()
	runtime.serveMetrics(metricsResponse, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	metrics := metricsResponse.Body.String()
	if !strings.Contains(metrics, "aesthetic_http_requests_total 1") ||
		!strings.Contains(metrics, `aesthetic_http_responses_total{class="2xx"} 1`) {
		t.Fatalf("unexpected metrics:\n%s", metrics)
	}
}
