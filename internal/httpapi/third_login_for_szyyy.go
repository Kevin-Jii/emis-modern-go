// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：third_login_for_szyyy.go
// 功能说明：负责第三方登录相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"bytes"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

const (
	thirdLoginForSzyyyPermissionModule = store.ThirdLoginForSzyyyModuleCode
	thirdLoginForSzyyyPermissionAction = store.ThirdLoginForSzyyyActionCode
	thirdLoginForSzyyyMaxBodyBytes     = 4 << 10
)

var (
	errThirdLoginForSzyyyUnsupportedMediaType = errors.New("third login for szyyy requires application/json")
	errThirdLoginForSzyyyPayloadTooLarge      = errors.New("third login for szyyy payload too large")
)

// registerThirdLoginForSzyyyRoutes 注册第三方登录相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerThirdLoginForSzyyyRoutes(project chi.Router) {
	// 路由 /third-login-for-szyyy/entry：由第三方登录处理，并按请求方法分派查询或变更操作。
	project.Handle("/third-login-for-szyyy/entry", http.HandlerFunc(s.apiProjectThirdLoginForSzyyy))
}

// apiProjectThirdLoginForSzyyy 处理第三方登录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectThirdLoginForSzyyy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	projectID, ok := apihelper.ProjectIDFromChi(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if r.URL.RawQuery != "" {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "入口接口不接受 URL 查询参数")
		return
	}
	token, ok := thirdLoginForSzyyyAccessToken(r)
	if !ok {
		s.auditUnauthenticatedThirdLoginForSzyyy(r, projectID)
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "认证和审计存储不可用")
		return
	}
	user, ok := s.currentUserFromToken(r.Context(), token)
	if !ok {
		if !s.auditThirdLoginForSzyyyOrReject(w, r, model.User{}, projectID, store.ThirdLoginForSzyyyAuditAuthenticationDenied) {
			return
		}
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !apihelper.UserCanAccessProject(user, projectID) {
		if !s.auditThirdLoginForSzyyyOrReject(w, r, user, projectID, store.ThirdLoginForSzyyyAuditProjectDenied) {
			return
		}
		s.writeThirdLoginForSzyyyPermissionDenied(w, projectID)
		return
	}
	if !authz.HasCustomBusinessPermission(user, projectID, thirdLoginForSzyyyPermissionModule, thirdLoginForSzyyyPermissionAction) {
		if !s.auditThirdLoginForSzyyyOrReject(w, r, user, projectID, store.ThirdLoginForSzyyyAuditPermissionDenied) {
			return
		}
		s.writeThirdLoginForSzyyyPermissionDenied(w, projectID)
		return
	}
	if _, err := decodeThirdLoginForSzyyyEntry(r); err != nil {
		if !s.auditThirdLoginForSzyyyOrReject(w, r, user, projectID, store.ThirdLoginForSzyyyAuditPayloadRejected) {
			return
		}
		switch {
		case errors.Is(err, errThirdLoginForSzyyyUnsupportedMediaType):
			s.writeAPIError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Content-Type 必须是 application/json")
		case errors.Is(err, errThirdLoginForSzyyyPayloadTooLarge):
			s.writeAPIError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "请求体过大")
		default:
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求体必须是空 JSON 对象，身份、医院和目标均由服务端确定")
		}
		return
	}
	availability, err := s.store.ThirdLoginForSzyyyAvailability(r.Context(), projectID)
	if err != nil {
		if !s.auditThirdLoginForSzyyyOrReject(w, r, user, projectID, store.ThirdLoginForSzyyyAuditAvailabilityFailed) {
			return
		}
		s.writeAPIError(w, http.StatusServiceUnavailable, "DEPENDENCY_UNAVAILABLE", "第三方登录契约状态暂时不可用")
		return
	}
	if !s.auditThirdLoginForSzyyyOrReject(w, r, user, projectID, store.ThirdLoginForSzyyyAuditContractUnavailable) {
		return
	}
	s.writeThirdLoginForSzyyyUnavailable(w, availability)
}

// decodeThirdLoginForSzyyyEntry 解码第三方登录条目，并保持调用方约定的输入、输出和错误边界。
func decodeThirdLoginForSzyyyEntry(r *http.Request) (model.ThirdLoginForSzyyyEntry, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return model.ThirdLoginForSzyyyEntry{}, errThirdLoginForSzyyyUnsupportedMediaType
	}
	if r.ContentLength > thirdLoginForSzyyyMaxBodyBytes {
		return model.ThirdLoginForSzyyyEntry{}, errThirdLoginForSzyyyPayloadTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, thirdLoginForSzyyyMaxBodyBytes+1))
	if err != nil {
		return model.ThirdLoginForSzyyyEntry{}, fmt.Errorf("read payload: %w", err)
	}
	if len(body) > thirdLoginForSzyyyMaxBodyBytes {
		return model.ThirdLoginForSzyyyEntry{}, errThirdLoginForSzyyyPayloadTooLarge
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	opening, err := decoder.Token()
	if err != nil || opening != json.Delim('{') {
		return model.ThirdLoginForSzyyyEntry{}, errors.New("payload must be an object")
	}
	if decoder.More() {
		return model.ThirdLoginForSzyyyEntry{}, errors.New("client supplied context is forbidden")
	}
	closing, err := decoder.Token()
	if err != nil || closing != json.Delim('}') {
		return model.ThirdLoginForSzyyyEntry{}, errors.New("payload object is incomplete")
	}
	if token, err := decoder.Token(); err != io.EOF || token != nil {
		return model.ThirdLoginForSzyyyEntry{}, errors.New("payload contains trailing data")
	}
	return model.ThirdLoginForSzyyyEntry{}, nil
}

// thirdLoginForSzyyyAccessToken 执行第三方登录令牌，并保持调用方约定的输入、输出和错误边界。
func thirdLoginForSzyyyAccessToken(r *http.Request) (string, bool) {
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

// canEnterThirdLoginForSzyyy 判断是否可以第三方登录，并保持调用方约定的输入、输出和错误边界。
func canEnterThirdLoginForSzyyy(user model.User, projectID int64) bool {
	return apihelper.UserCanAccessProject(user, projectID) &&
		authz.HasCustomBusinessPermission(user, projectID, thirdLoginForSzyyyPermissionModule, thirdLoginForSzyyyPermissionAction)
}

// auditUnauthenticatedThirdLoginForSzyyy 执行审计第三方登录，并保持调用方约定的输入、输出和错误边界。
func (s *Server) auditUnauthenticatedThirdLoginForSzyyy(r *http.Request, projectID int64) {
	if s.store == nil {
		return
	}
	if err := s.store.WriteThirdLoginForSzyyyAudit(r.Context(), model.User{}, store.ThirdLoginForSzyyyAuditEvent{
		ProjectID: projectID,
		Outcome:   store.ThirdLoginForSzyyyAuditAuthenticationDenied,
		Method:    r.Method,
		Path:      r.URL.Path,
		IP:        r.RemoteAddr,
	}); err != nil {
		s.requestLogger(r).Error("write third-login authentication audit",
			zap.Error(err),
			zap.Int64("project_id", projectID),
		)
	}
}

// auditThirdLoginForSzyyyOrReject 执行审计第三方登录，并保持调用方约定的输入、输出和错误边界。
func (s *Server) auditThirdLoginForSzyyyOrReject(w http.ResponseWriter, r *http.Request, user model.User, projectID int64, outcome string) bool {
	err := s.store.WriteThirdLoginForSzyyyAudit(r.Context(), user, store.ThirdLoginForSzyyyAuditEvent{
		ProjectID: projectID,
		Outcome:   outcome,
		Method:    r.Method,
		Path:      r.URL.Path,
		IP:        r.RemoteAddr,
	})
	if err == nil {
		return true
	}
	s.requestLogger(r).Error("write third-login audit",
		zap.Error(err),
		zap.Int64("project_id", projectID),
		zap.String("outcome", outcome),
	)
	s.writeAPIError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE", "安全审计不可用，入口请求已拒绝")
	return false
}

// writeThirdLoginForSzyyyPermissionDenied 写入第三方登录权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) writeThirdLoginForSzyyyPermissionDenied(w http.ResponseWriter, projectID int64) {
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有该项目的第三方登录入口权限", "msg": "没有该项目的第三方登录入口权限",
		"errorCode": "PERMISSION_DENIED", "permission": authz.BusinessCode(projectID, thirdLoginForSzyyyPermissionModule, thirdLoginForSzyyyPermissionAction),
	})
}

// writeThirdLoginForSzyyyUnavailable 写入第三方登录不可用状态，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeThirdLoginForSzyyyUnavailable(w http.ResponseWriter, availability model.ThirdLoginForSzyyyAvailability) {
	s.writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code":      http.StatusNotImplemented,
		"message":   availability.Reason,
		"msg":       availability.Reason,
		"errorCode": availability.ErrorCode,
		"data":      availability,
	})
}
