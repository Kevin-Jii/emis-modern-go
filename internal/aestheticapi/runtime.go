package aestheticapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"emis-unified-go/internal/logging"
)

const requestIDHeader = "X-Request-ID"

type ReadinessChecker interface {
	PingContext(context.Context) error
}

type RuntimeOptions struct {
	Readiness ReadinessChecker
	Logger    *zap.Logger
}

type httpRuntime struct {
	readiness ReadinessChecker
	logger    *zap.Logger
	metrics   httpMetrics
}

type httpMetrics struct {
	requests       atomic.Uint64
	inFlight       atomic.Int64
	responses2xx   atomic.Uint64
	responses4xx   atomic.Uint64
	responses5xx   atomic.Uint64
	durationMicros atomic.Uint64
}

type trackedResponseWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func newHTTPRuntime(options RuntimeOptions) *httpRuntime {
	logger := options.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	return &httpRuntime{readiness: options.Readiness, logger: logger}
}

func (rt *httpRuntime) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		requestID := normalizeRequestID(r.Header.Get(requestIDHeader))
		requestLogger := rt.logger.With(zap.String("request_id", requestID))
		ctx := logging.WithRequestID(r.Context(), requestID)
		ctx = logging.WithLogger(ctx, requestLogger)
		r = r.WithContext(ctx)
		w.Header().Set(requestIDHeader, requestID)

		response := &trackedResponseWriter{ResponseWriter: w}
		rt.metrics.requests.Add(1)
		rt.metrics.inFlight.Add(1)
		defer func() {
			if recovered := recover(); recovered != nil {
				requestLogger.Error("panic handling HTTP request", zap.Any("panic", recovered), zap.Stack("stack"))
				if response.status == 0 {
					writeJSON(response, http.StatusInternalServerError, errorEnvelope{Error: apiError{
						Code: "INTERNAL_ERROR", Message: "internal server error", Details: nil,
					}})
				}
			}
			rt.metrics.inFlight.Add(-1)
			status := response.status
			if status == 0 {
				status = http.StatusOK
			}
			switch {
			case status >= 500:
				rt.metrics.responses5xx.Add(1)
			case status >= 400:
				rt.metrics.responses4xx.Add(1)
			case status >= 200:
				rt.metrics.responses2xx.Add(1)
			}
			duration := time.Since(startedAt)
			rt.metrics.durationMicros.Add(uint64(duration.Microseconds()))
			fields := []zap.Field{
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
				zap.Int("status", status),
				zap.Duration("duration", duration),
				zap.Int("response_bytes", response.bytes),
				zap.String("client_ip", remoteAddressIP(r.RemoteAddr)),
				zap.String("user_agent", r.UserAgent()),
			}
			switch {
			case status >= 500:
				requestLogger.Error("HTTP request completed", fields...)
			case status >= 400:
				requestLogger.Warn("HTTP request completed", fields...)
			default:
				requestLogger.Info("HTTP request completed", fields...)
			}
		}()

		next.ServeHTTP(response, r)
	})
}

func (rt *httpRuntime) ready(w http.ResponseWriter, r *http.Request) {
	if rt.readiness == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorEnvelope{Error: apiError{
			Code: "NOT_READY", Message: "readiness check is not configured", Details: nil,
		}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := rt.readiness.PingContext(ctx); err != nil {
		logging.Logger(r.Context()).Warn("aesthetic database readiness check failed", zap.Error(err))
		writeJSON(w, http.StatusServiceUnavailable, errorEnvelope{Error: apiError{
			Code: "NOT_READY", Message: "aesthetic database is unavailable", Details: nil,
		}})
		return
	}
	writeJSON(w, http.StatusOK, responseEnvelope{Data: map[string]string{
		"status": "ready", "service": "aesthetic",
	}})
}

func (rt *httpRuntime) serveMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = fmt.Fprintf(w, `# HELP aesthetic_http_requests_total Total HTTP requests received.
# TYPE aesthetic_http_requests_total counter
aesthetic_http_requests_total %d
# HELP aesthetic_http_requests_in_flight Current HTTP requests being processed.
# TYPE aesthetic_http_requests_in_flight gauge
aesthetic_http_requests_in_flight %d
# HELP aesthetic_http_responses_total Total HTTP responses by status class.
# TYPE aesthetic_http_responses_total counter
aesthetic_http_responses_total{class="2xx"} %d
aesthetic_http_responses_total{class="4xx"} %d
aesthetic_http_responses_total{class="5xx"} %d
# HELP aesthetic_http_request_duration_seconds_total Cumulative HTTP request duration in seconds.
# TYPE aesthetic_http_request_duration_seconds_total counter
aesthetic_http_request_duration_seconds_total %.6f
`, rt.metrics.requests.Load(), rt.metrics.inFlight.Load(), rt.metrics.responses2xx.Load(),
		rt.metrics.responses4xx.Load(), rt.metrics.responses5xx.Load(), float64(rt.metrics.durationMicros.Load())/1_000_000)
}

func (w *trackedResponseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *trackedResponseWriter) Write(payload []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	written, err := w.ResponseWriter.Write(payload)
	w.bytes += written
	return written, err
}

func (w *trackedResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func normalizeRequestID(value string) string {
	value = strings.TrimSpace(value)
	if value != "" && len(value) <= 128 {
		valid := true
		for _, char := range value {
			if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
				(char >= '0' && char <= '9') || strings.ContainsRune("-_.:", char) {
				continue
			}
			valid = false
			break
		}
		if valid {
			return value
		}
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err == nil {
		return hex.EncodeToString(random[:])
	}
	return strconv.FormatInt(time.Now().UTC().UnixNano(), 36)
}

func remoteAddressIP(address string) string {
	address = strings.TrimSpace(address)
	if host, _, err := net.SplitHostPort(address); err == nil {
		return host
	}
	return address
}
