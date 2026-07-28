// Package logging（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：logging_test.go
// 功能说明：验证业务模块的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package logging

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"go.uber.org/zap"

	"emis-unified-go/internal/config"
)

// TestNewWritesStructuredJSON 验证JSON的预期行为、异常边界和回归约束。
func TestNewWritesStructuredJSON(t *testing.T) {
	outputPath := filepath.Join(t.TempDir(), "application.log")
	logger, err := New(config.LoggingConfig{
		Level:            "debug",
		Encoding:         "json",
		OutputPaths:      []string{outputPath},
		ErrorOutputPaths: []string{outputPath},
	})
	if err != nil {
		t.Fatal(err)
	}
	logger.Debug("structured event", zap.String("component", "test"), zap.Int("attempt", 2))
	if err := Sync(logger); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	var event map[string]any
	if err := json.Unmarshal(content, &event); err != nil {
		t.Fatalf("decode log event: %v\n%s", err, content)
	}
	if event["level"] != "debug" || event["message"] != "structured event" || event["component"] != "test" || event["attempt"] != float64(2) {
		t.Fatalf("unexpected structured event: %#v", event)
	}
	if event["timestamp"] == nil {
		t.Fatalf("timestamp is missing: %#v", event)
	}
}

// TestNewRejectsInvalidConfiguration 验证配置的预期行为、异常边界和回归约束。
func TestNewRejectsInvalidConfiguration(t *testing.T) {
	if _, err := New(config.LoggingConfig{Level: "verbose"}); err == nil {
		t.Fatal("expected invalid level error")
	}
	if _, err := New(config.LoggingConfig{Encoding: "xml"}); err == nil {
		t.Fatal("expected invalid encoding error")
	}
}

// TestContextLoggerAndRequestID 验证上下文请求标识的预期行为、异常边界和回归约束。
func TestContextLoggerAndRequestID(t *testing.T) {
	logger := zap.NewNop()
	ctx := WithRequestID(context.Background(), "request-42")
	ctx = WithLogger(ctx, logger)

	gotLogger, ok := FromContext(ctx)
	if !ok || gotLogger != logger {
		t.Fatal("logger was not preserved in context")
	}
	if got := RequestID(ctx); got != "request-42" {
		t.Fatalf("unexpected request ID %q", got)
	}
}
