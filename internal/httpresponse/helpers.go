package httpresponse

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// WriteJSON 写 JSON 响应（各域 api 包共用）。
func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("httpresponse: write json response: %v", err)
	}
}

// WriteAPIError 写统一错误信封。
func WriteAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	WriteJSON(w, status, map[string]any{
		"code": status, "message": message, "msg": message, "errorCode": errorCode,
	})
}

// WriteMessage 写消息信封，4xx/5xx 附默认 errorCode。
func WriteMessage(w http.ResponseWriter, code int, message string) {
	status := http.StatusOK
	payload := map[string]any{"code": code, "message": message, "msg": message}
	if code >= http.StatusBadRequest && code <= 599 {
		status = code
		payload["errorCode"] = DefaultErrorCode(code)
	}
	WriteJSON(w, status, payload)
}

// DefaultErrorCode 状态码到默认错误码的映射。
func DefaultErrorCode(status int) string {
	return map[int]string{
		http.StatusBadRequest:          "VALIDATION_ERROR",
		http.StatusUnauthorized:        "AUTHENTICATION_REQUIRED",
		http.StatusForbidden:           "PERMISSION_DENIED",
		http.StatusNotFound:            "RESOURCE_NOT_FOUND",
		http.StatusMethodNotAllowed:    "METHOD_NOT_ALLOWED",
		http.StatusConflict:            "CONCURRENT_MODIFICATION",
		http.StatusServiceUnavailable:  "EXTERNAL_SYSTEM_UNAVAILABLE",
		http.StatusInternalServerError: "INTERNAL_ERROR",
		http.StatusNotImplemented:      "NOT_IMPLEMENTED",
	}[status]
}

// DecodeStrictJSON 严格解码请求体（限 1MiB、拒未知字段、只允许一个对象）。
func DecodeStrictJSON(r *http.Request, target any) error {
	return DecodeStrictJSONReader(io.LimitReader(r.Body, 1<<20), target)
}

// DecodeStrictJSONReader 同 DecodeStrictJSON，面向任意 Reader。
func DecodeStrictJSONReader(reader io.Reader, target any) error {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求 JSON 无效: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("请求体只能包含一个 JSON 对象")
	}
	return nil
}

// FirstValue 返回首个非空查询参数值。
func FirstValue(values url.Values, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(values.Get(key)); value != "" {
			return value
		}
	}
	return ""
}

// Int64Value 解析 int64，失败返回 0。
func Int64Value(value string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed
}

// OptionalPositiveInt64 空串返回 0，非空须为正整数。
func OptionalPositiveInt64(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return value, nil
}
