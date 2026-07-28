// Package logging（日志基础设施）提供结构化日志配置、上下文传递和安全刷新能力。
//
// 文件名称：logging.go
// 功能说明：创建结构化日志器、传递请求日志上下文并安全刷新日志缓冲区。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package logging

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"emis-unified-go/internal/config"
)

type contextKey uint8

const (
	loggerContextKey contextKey = iota
	requestIDContextKey
)

// New 校验日志级别和编码，补齐输出目标默认值，并创建统一字段格式的 Zap 日志器。
func New(cfg config.LoggingConfig) (*zap.Logger, error) {
	levelText := strings.TrimSpace(strings.ToLower(cfg.Level))
	if levelText == "" {
		levelText = "info"
	}
	level := zap.NewAtomicLevel()
	if err := level.UnmarshalText([]byte(levelText)); err != nil {
		return nil, fmt.Errorf("invalid logging level %q: %w", cfg.Level, err)
	}

	encoding := strings.TrimSpace(strings.ToLower(cfg.Encoding))
	if encoding == "" {
		encoding = "json"
	}
	if encoding != "json" && encoding != "console" {
		return nil, fmt.Errorf("invalid logging encoding %q: expected json or console", cfg.Encoding)
	}

	outputPaths := cfg.OutputPaths
	if len(outputPaths) == 0 {
		outputPaths = []string{"stdout"}
	}
	errorOutputPaths := cfg.ErrorOutputPaths
	if len(errorOutputPaths) == 0 {
		errorOutputPaths = []string{"stderr"}
	}

	zapConfig := zap.NewProductionConfig()
	zapConfig.Level = level
	zapConfig.Development = cfg.Development
	zapConfig.Encoding = encoding
	zapConfig.OutputPaths = outputPaths
	zapConfig.ErrorOutputPaths = errorOutputPaths
	zapConfig.EncoderConfig.TimeKey = "timestamp"
	zapConfig.EncoderConfig.MessageKey = "message"
	zapConfig.EncoderConfig.EncodeLevel = zapcore.LowercaseLevelEncoder
	zapConfig.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder

	logger, err := zapConfig.Build()
	if err != nil {
		return nil, fmt.Errorf("build zap logger: %w", err)
	}
	return logger, nil
}

// Sync 刷新日志缓冲区，并忽略终端或标准流不支持同步时常见的 EINVAL 与 ENOTTY 错误。
func Sync(logger *zap.Logger) error {
	if logger == nil {
		return nil
	}
	if err := logger.Sync(); err != nil && !errors.Is(err, syscall.EINVAL) && !errors.Is(err, syscall.ENOTTY) {
		return err
	}
	return nil
}

// WithLogger 把日志器写入上下文；传入空日志器时使用无输出实现，避免调用链增加空值判断。
func WithLogger(ctx context.Context, logger *zap.Logger) context.Context {
	if logger == nil {
		logger = zap.NewNop()
	}
	return context.WithValue(ctx, loggerContextKey, logger)
}

// FromContext 从上下文读取有效日志器，并通过布尔值区分未设置或类型不匹配的情况。
func FromContext(ctx context.Context) (*zap.Logger, bool) {
	if ctx == nil {
		return nil, false
	}
	logger, ok := ctx.Value(loggerContextKey).(*zap.Logger)
	return logger, ok && logger != nil
}

// Logger 返回上下文中的日志器；不存在时返回无输出日志器，保证调用方可以直接记录。
func Logger(ctx context.Context) *zap.Logger {
	if logger, ok := FromContext(ctx); ok {
		return logger
	}
	return zap.NewNop()
}

// WithRequestID 把请求标识写入上下文，供日志中间件和下游处理函数关联同一次请求。
func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDContextKey, requestID)
}

// RequestID 从上下文读取请求标识；上下文为空或未设置时返回空字符串。
func RequestID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	requestID, _ := ctx.Value(requestIDContextKey).(string)
	return requestID
}
