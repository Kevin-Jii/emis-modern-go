package integration

import (
	"errors"
	"fmt"
	"net/http"
)

// ErrorKind categorizes a stable external-system failure.
type ErrorKind string

const (
	// ErrorUnavailable indicates that an external adapter is not configured.
	ErrorUnavailable ErrorKind = "EXTERNAL_SYSTEM_UNAVAILABLE"
	// ErrorTimeout indicates that an external operation exceeded its deadline.
	ErrorTimeout ErrorKind = "EXTERNAL_SYSTEM_TIMEOUT"
	// ErrorUpstream indicates that a configured upstream rejected or failed a call.
	ErrorUpstream ErrorKind = "EXTERNAL_SYSTEM_ERROR"
)

// Error carries the external system and operation without exposing credentials
// or raw upstream medical payloads.
type Error struct {
	Kind      ErrorKind
	System    string
	Operation string
	Err       error
}

// Error returns a diagnostic message safe for server logs.
func (e *Error) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("%s %s: %s", e.System, e.Operation, e.Kind)
	}
	return fmt.Sprintf("%s %s: %s: %v", e.System, e.Operation, e.Kind, e.Err)
}

// Unwrap exposes the underlying transport error for errors.Is and errors.As.
func (e *Error) Unwrap() error { return e.Err }

// HTTPStatus maps a typed integration error to the public REST status code.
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

// PublicErrorCode returns the stable errorCode exposed to frontend callers.
func PublicErrorCode(err error) string {
	var externalError *Error
	if errors.As(err, &externalError) {
		return string(externalError.Kind)
	}
	return string(ErrorUpstream)
}
