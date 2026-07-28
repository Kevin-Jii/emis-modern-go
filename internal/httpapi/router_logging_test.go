// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：router_logging_test.go
// 功能说明：验证路由的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"emis-unified-go/internal/logging"
)

// TestAccessLogMiddlewarePropagatesRequestIDAndFields 验证日志请求标识字段的预期行为、异常边界和回归约束。
func TestAccessLogMiddlewarePropagatesRequestIDAndFields(t *testing.T) {
	core, observed := observer.New(zap.DebugLevel)
	server := &Server{logger: zap.New(core)}
	handler := server.accessLogMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := logging.RequestID(r.Context()); got != "request-123" {
			t.Fatalf("unexpected request ID in context: %q", got)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))

	request := httptest.NewRequest(http.MethodPost, "/api/v1/projects?access_token=secret", nil)
	request.Header.Set(requestIDHeader, "request-123")
	request.Header.Set("User-Agent", "middleware-test")
	request.RemoteAddr = "192.0.2.10:4321"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if got := response.Header().Get(requestIDHeader); got != "request-123" {
		t.Fatalf("unexpected response request ID %q", got)
	}
	entries := observed.FilterMessage("HTTP request completed").All()
	if len(entries) != 1 {
		t.Fatalf("expected one access log, got %d", len(entries))
	}
	fields := entries[0].ContextMap()
	if fields["request_id"] != "request-123" || fields["method"] != http.MethodPost || fields["path"] != "/api/v1/projects" {
		t.Fatalf("unexpected request fields: %#v", fields)
	}
	if fields["status"] != int64(http.StatusCreated) || fields["response_bytes"] != int64(2) || fields["client_ip"] != "192.0.2.10" {
		t.Fatalf("unexpected response fields: %#v", fields)
	}
	if strings.Contains(entries[0].Message+fields["path"].(string), "secret") {
		t.Fatalf("query data leaked into access log: %#v", fields)
	}
}

// TestRecoveryMiddlewareLogsPanicWithStack 验证异常恢复日志的预期行为、异常边界和回归约束。
func TestRecoveryMiddlewareLogsPanicWithStack(t *testing.T) {
	core, observed := observer.New(zap.DebugLevel)
	server := &Server{logger: zap.New(core)}
	handler := server.accessLogMiddleware(server.recoveryMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("test panic")
	})))

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/panic", nil))

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("unexpected panic response status %d", response.Code)
	}
	panicEntries := observed.FilterMessage("panic handling HTTP request").All()
	if len(panicEntries) != 1 {
		t.Fatalf("expected one panic log, got %d", len(panicEntries))
	}
	fields := panicEntries[0].ContextMap()
	if fields["request_id"] == "" || fields["method"] != http.MethodGet || fields["path"] != "/panic" || fields["stack"] == "" {
		t.Fatalf("unexpected panic fields: %#v", fields)
	}
	accessEntries := observed.FilterMessage("HTTP request completed").All()
	if len(accessEntries) != 1 || accessEntries[0].Level != zap.ErrorLevel {
		t.Fatalf("expected one error access log, got %#v", accessEntries)
	}
}
