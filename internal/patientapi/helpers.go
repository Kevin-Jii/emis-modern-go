package patientapi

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

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/model"
)

// 与 internal/httpapi 同名 helper 保持一致（域拆分过渡期各包一份）。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("patientapi: write json response: %v", err)
	}
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	s.writeJSON(w, status, map[string]any{
		"code": status, "message": message, "msg": message, "errorCode": errorCode,
	})
}

func (s *Server) writeMessage(w http.ResponseWriter, code int, message string) {
	status := http.StatusOK
	payload := map[string]any{"code": code, "message": message, "msg": message}
	if code >= http.StatusBadRequest && code <= 599 {
		status = code
		payload["errorCode"] = defaultErrorCode(code)
	}
	s.writeJSON(w, status, payload)
}

func defaultErrorCode(status int) string {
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

func projectIDFromChi(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, false
	}
	return projectID, true
}

func decodeStrictJSON(r *http.Request, target any) error {
	return decodeStrictJSONReader(io.LimitReader(r.Body, 1<<20), target)
}

func decodeStrictJSONReader(reader io.Reader, target any) error {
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

func requiredVersion(r *http.Request) (int64, error) {
	return positivePathID(r.URL.Query().Get("version"))
}

func positivePathID(raw string) (int64, error) {
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive ID")
	}
	return value, nil
}

func userCanAccessProject(user model.User, projectID int64) bool {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	return len(user.ProjectRoles[projectID]) > 0 || len(user.ProjectMenuGrants[projectID]) > 0
}

func firstValue(values url.Values, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(values.Get(key)); value != "" {
			return value
		}
	}
	return ""
}

func int64Value(value string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed
}

func bearerToken(r *http.Request) string {
	if token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")); token != "" {
		return token
	}
	if token := strings.TrimSpace(r.URL.Query().Get("access_token")); token != "" {
		return token
	}
	if cookie, err := r.Cookie("emis_access_token"); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

func positiveRoomObservationPageValue(value string, fallback, maximum int) (int, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 || (maximum > 0 && parsed > maximum) {
		if maximum > 0 {
			return 0, fmt.Errorf("必须是 1-%d 的整数", maximum)
		}
		return 0, errors.New("必须是正整数")
	}
	return parsed, nil
}
