package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

const (
	imitateLoginModule       = store.ImitateLoginModuleCode
	imitateLoginAction       = store.ImitateLoginActionCode
	imitateLoginMaxBodyBytes = 4 << 10
)

var (
	errImitateLoginUnsupportedMediaType = errors.New("imitate login requires application/json")
	errImitateLoginPayloadTooLarge      = errors.New("imitate login payload too large")
)

// registerImitateLoginRoutes keeps the module independently mountable. Shared
// router integration is intentionally owned by a separate integration change.
func (s *Server) registerImitateLoginRoutes(project chi.Router) {
	project.Post("/not-menu-imitate-login/entry", s.apiProjectImitateLogin)
}

// apiProjectImitateLogin validates the legacy entry context and deliberately
// stops at the unavailable boundary until external contracts are verified.
func (s *Server) apiProjectImitateLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	token, ok := imitateLoginAccessToken(r)
	if !ok {
		if !s.auditUnauthenticatedImitateLogin(w, r, projectID) {
			return
		}
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "认证和审计存储不可用")
		return
	}
	user, ok := s.currentUserFromToken(r.Context(), token)
	if !ok {
		if !s.auditImitateLoginOrReject(w, r, model.User{}, projectID, store.ImitateLoginAuditAuthenticationDenied) {
			return
		}
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !userCanAccessProject(user, projectID) {
		if !s.auditImitateLoginOrReject(w, r, user, projectID, store.ImitateLoginAuditProjectDenied) {
			return
		}
		s.writeImitateLoginPermissionDenied(w, projectID)
		return
	}
	if !authz.HasCustomBusinessPermission(user, projectID, imitateLoginModule, imitateLoginAction) {
		if !s.auditImitateLoginOrReject(w, r, user, projectID, store.ImitateLoginAuditPermissionDenied) {
			return
		}
		s.writeImitateLoginPermissionDenied(w, projectID)
		return
	}
	if r.URL.RawQuery != "" {
		if !s.auditImitateLoginOrReject(w, r, user, projectID, store.ImitateLoginAuditPayloadRejected) {
			return
		}
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "入口接口不接受 URL 查询参数")
		return
	}
	entry, err := decodeImitateLoginEntry(r)
	if err != nil {
		if !s.auditImitateLoginOrReject(w, r, user, projectID, store.ImitateLoginAuditPayloadRejected) {
			return
		}
		switch {
		case errors.Is(err, errImitateLoginUnsupportedMediaType):
			s.writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Content-Type 必须是 application/json")
		case errors.Is(err, errImitateLoginPayloadTooLarge):
			s.writeAPIError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求体过大")
		default:
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求参数格式错误")
		}
		return
	}
	if err := entry.Validate(); err != nil {
		if !s.auditImitateLoginOrReject(w, r, user, projectID, store.ImitateLoginAuditPayloadRejected) {
			return
		}
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if !imitateLoginEmployeeMatches(user, entry) {
		if !s.auditImitateLoginOrReject(w, r, user, projectID, store.ImitateLoginAuditIdentityMismatch) {
			return
		}
		s.writeAPIError(w, http.StatusForbidden, "IDENTITY_MISMATCH", "入口身份与当前登录身份不一致")
		return
	}
	availability, err := s.store.ImitateLoginAvailability(r.Context(), projectID)
	if err != nil {
		if !s.auditImitateLoginOrReject(w, r, user, projectID, store.ImitateLoginAuditAvailabilityFailed) {
			return
		}
		s.writeAPIError(w, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "模拟登录契约状态暂时不可用")
		return
	}
	if !s.auditImitateLoginOrReject(w, r, user, projectID, store.ImitateLoginAuditContractUnavailable) {
		return
	}
	s.writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code":      http.StatusNotImplemented,
		"message":   availability.Reason,
		"msg":       availability.Reason,
		"errorCode": availability.ErrorCode,
		"data":      availability,
	})
}

func decodeImitateLoginEntry(r *http.Request) (model.ImitateLoginEntry, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return model.ImitateLoginEntry{}, errImitateLoginUnsupportedMediaType
	}
	if r.ContentLength > imitateLoginMaxBodyBytes {
		return model.ImitateLoginEntry{}, errImitateLoginPayloadTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, imitateLoginMaxBodyBytes+1))
	if err != nil {
		return model.ImitateLoginEntry{}, fmt.Errorf("read payload: %w", err)
	}
	if len(body) > imitateLoginMaxBodyBytes {
		return model.ImitateLoginEntry{}, errImitateLoginPayloadTooLarge
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	opening, err := decoder.Token()
	if err != nil || opening != json.Delim('{') {
		return model.ImitateLoginEntry{}, errors.New("payload must be an object")
	}
	entry := model.ImitateLoginEntry{}
	seen := make(map[string]struct{}, 5)
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return model.ImitateLoginEntry{}, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return model.ImitateLoginEntry{}, errors.New("payload key must be a string")
		}
		if _, duplicate := seen[key]; duplicate {
			return model.ImitateLoginEntry{}, errors.New("duplicate payload field")
		}
		seen[key] = struct{}{}
		var destination *string
		switch key {
		case "employeeNo":
			destination = &entry.EmployeeNo
		case "visitCard":
			destination = &entry.VisitCard
		case "mode":
			destination = &entry.Mode
		case "systemId":
			destination = &entry.SystemID
		case "patientNumber":
			destination = &entry.PatientNumber
		default:
			return model.ImitateLoginEntry{}, errors.New("unknown payload field")
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil || len(raw) == 0 || raw[0] != '"' {
			return model.ImitateLoginEntry{}, errors.New("payload values must be strings")
		}
		if err := json.Unmarshal(raw, destination); err != nil {
			return model.ImitateLoginEntry{}, err
		}
	}
	closing, err := decoder.Token()
	if err != nil || closing != json.Delim('}') {
		return model.ImitateLoginEntry{}, errors.New("payload object is incomplete")
	}
	if token, err := decoder.Token(); err != io.EOF || token != nil {
		return model.ImitateLoginEntry{}, errors.New("payload contains trailing data")
	}
	return entry, nil
}

func imitateLoginAccessToken(r *http.Request) (string, bool) {
	if authorization := strings.TrimSpace(r.Header.Get("Authorization")); authorization != "" {
		parts := strings.Fields(authorization)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			return "", false
		}
		return parts[1], true
	}
	cookie, err := r.Cookie("emis_access_token")
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return "", false
	}
	return strings.TrimSpace(cookie.Value), true
}

func canEnterImitateLogin(user model.User, projectID int64) bool {
	return userCanAccessProject(user, projectID) &&
		authz.HasCustomBusinessPermission(user, projectID, imitateLoginModule, imitateLoginAction)
}

func imitateLoginEmployeeMatches(user model.User, entry model.ImitateLoginEntry) bool {
	return user.EmployeeNo != "" && user.EmployeeNo == entry.EmployeeNo
}

func (s *Server) auditUnauthenticatedImitateLogin(w http.ResponseWriter, r *http.Request, projectID int64) bool {
	if s.store == nil {
		return true
	}
	if err := s.store.WriteImitateLoginAudit(r.Context(), model.User{}, store.ImitateLoginAuditEvent{
		ProjectID: projectID,
		Outcome:   store.ImitateLoginAuditAuthenticationDenied,
		Method:    r.Method,
		Path:      r.URL.Path,
		IP:        r.RemoteAddr,
	}); err != nil {
		log.Printf("write imitate login authentication audit: %v", err)
		s.writeAPIError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE", "安全审计不可用，入口请求已拒绝")
		return false
	}
	return true
}

func (s *Server) auditImitateLoginOrReject(w http.ResponseWriter, r *http.Request, user model.User, projectID int64, outcome string) bool {
	err := s.store.WriteImitateLoginAudit(r.Context(), user, store.ImitateLoginAuditEvent{
		ProjectID: projectID,
		Outcome:   outcome,
		Method:    r.Method,
		Path:      r.URL.Path,
		IP:        r.RemoteAddr,
	})
	if err == nil {
		return true
	}
	log.Printf("write imitate login audit: %v", err)
	s.writeAPIError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE", "安全审计不可用，入口请求已拒绝")
	return false
}

func (s *Server) writeImitateLoginPermissionDenied(w http.ResponseWriter, projectID int64) {
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有该项目的模拟登录入口权限", "msg": "没有该项目的模拟登录入口权限",
		"errorCode": "PERMISSION_DENIED", "permission": authz.BusinessCode(projectID, imitateLoginModule, imitateLoginAction),
	})
}
