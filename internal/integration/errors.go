// Package integration（集成）提供的能力包括：外部临床系统契约、容错边界与适配能力。
//
// 文件名称：errors.go
// 功能说明：实现错误相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package integration

import (
	"errors"
	"fmt"
	"net/http"
)

// ErrorKind 定义错误使用的类型约束。
type ErrorKind string

const (
	// ErrorUnavailable 定义错误不可用状态使用的固定值或共享状态。
	ErrorUnavailable ErrorKind = "EXTERNAL_SYSTEM_UNAVAILABLE"
	// ErrorTimeout 定义错误超时使用的固定值或共享状态。
	ErrorTimeout ErrorKind = "EXTERNAL_SYSTEM_TIMEOUT"
	// ErrorUpstream 定义错误使用的固定值或共享状态。
	ErrorUpstream ErrorKind = "EXTERNAL_SYSTEM_ERROR"
)

// Error 定义错误使用的数据结构。
type Error struct {
	Kind      ErrorKind
	System    string
	Operation string
	Err       error
}

// Error 执行错误，并保持调用方约定的输入、输出和错误边界。
func (e *Error) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("%s %s: %s", e.System, e.Operation, e.Kind)
	}
	return fmt.Sprintf("%s %s: %s: %v", e.System, e.Operation, e.Kind, e.Err)
}

// Unwrap 返回集成错误包装的底层原因，使 errors.Is 和 errors.As 可以继续沿错误链判断。
func (e *Error) Unwrap() error { return e.Err }

// HTTPStatus 执行HTTP状态，并保持调用方约定的输入、输出和错误边界。
func HTTPStatus(err error) int {
	var externalError *Error
	if !errors.As(err, &externalError) {
		return http.StatusBadGateway
	}
	switch externalError.Kind {
	case ErrorUnavailable:
		return http.StatusServiceUnavailable
	case ErrorTimeout:
		return http.StatusGatewayTimeout
	default:
		return http.StatusBadGateway
	}
}

// PublicErrorCode 生成错误编码，并保持调用方约定的输入、输出和错误边界。
func PublicErrorCode(err error) string {
	var externalError *Error
	if errors.As(err, &externalError) {
		return string(externalError.Kind)
	}
	return string(ErrorUpstream)
}
