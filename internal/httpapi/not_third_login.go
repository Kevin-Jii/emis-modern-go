// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：not_third_login.go
// 功能说明：负责第三方登录相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

const (
	notThirdLoginModule          = store.NotThirdLoginModuleCode
	notThirdLoginAction          = "ENTRY"
	notThirdLoginMaxRequestBytes = 1024
)

type notThirdLoginBackend interface {
	NotThirdLoginAvailability(context.Context, int64) (model.NotThirdLoginContractStatus, error)
	WriteNotThirdLoginAudit(context.Context, model.User, model.NotThirdLoginAuditEvent, string, string, string) error
}

// registerNotThirdLoginRoutes 注册第三方登录相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerNotThirdLoginRoutes(project chi.Router) {
	// 路由 /not-third-login/entry：由第三方登录处理，并按请求方法分派查询或变更操作。
	project.Handle("/not-third-login/entry", http.HandlerFunc(s.apiProjectNotThirdLogin))
}

// apiProjectNotThirdLogin 处理第三方登录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNotThirdLogin(w http.ResponseWriter, r *http.Request) {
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
	token, ok := notThirdLoginAccessToken(r)
	if !ok {
		s.auditNotThirdLogin(r, model.User{}, projectID, model.NotThirdLoginOutcomeAuthenticationDenied, "none")
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "NOT_THIRD_LOGIN_RUNTIME_UNAVAILABLE", "第三方登录入口运行依赖不可用")
		return
	}
	user, ok := s.currentUserFromToken(r.Context(), token)
	if !ok {
		if !s.auditNotThirdLoginOrReject(w, r, s.store, model.User{}, projectID, model.NotThirdLoginOutcomeAuthenticationDenied, "none") {
			return
		}
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	s.serveAuthenticatedNotThirdLogin(w, r, s.store, projectID, user)
}

// serveAuthenticatedNotThirdLogin 处理第三方登录，并保持调用方约定的输入、输出和错误边界。
func (s *Server) serveAuthenticatedNotThirdLogin(w http.ResponseWriter, r *http.Request, backend notThirdLoginBackend, projectID int64, user model.User) {
	if !canEnterNotThirdLogin(user, projectID) {
		if !s.auditNotThirdLoginOrReject(w, r, backend, user, projectID, model.NotThirdLoginOutcomePermissionDenied, "authenticated_session") {
			return
		}
		requireNotThirdLoginPermission(s, w, user, projectID)
		return
	}
	if backend == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "NOT_THIRD_LOGIN_RUNTIME_UNAVAILABLE", "第三方登录入口运行依赖不可用")
		return
	}
	if err := validateNotThirdLoginRequest(w, r); err != nil {
		if !s.auditNotThirdLoginOrReject(w, r, backend, user, projectID, model.NotThirdLoginOutcomeValidationRejected, "authenticated_session") {
			return
		}
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	availability, err := backend.NotThirdLoginAvailability(r.Context(), projectID)
	if err != nil {
		if !s.auditNotThirdLoginOrReject(w, r, backend, user, projectID, model.NotThirdLoginOutcomeRuntimeUnavailable, "authenticated_session") {
			return
		}
		s.writeAPIError(w, http.StatusServiceUnavailable, "NOT_THIRD_LOGIN_RUNTIME_UNAVAILABLE", "第三方登录入口运行依赖不可用")
		return
	}
	if !s.auditNotThirdLoginOrReject(w, r, backend, user, projectID, model.NotThirdLoginOutcomeContractUnavailable, "authenticated_session") {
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

// notThirdLoginAccessToken 执行第三方登录令牌，并保持调用方约定的输入、输出和错误边界。
func notThirdLoginAccessToken(r *http.Request) (string, bool) {
	if authorization := strings.TrimSpace(r.Header.Get("Authorization")); authorization != "" {
		parts := strings.Fields(authorization)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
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

// validateNotThirdLoginRequest 校验第三方登录请求，并保持调用方约定的输入、输出和错误边界。
func validateNotThirdLoginRequest(w http.ResponseWriter, r *http.Request) error {
	if r.URL.RawQuery != "" {
		return fmt.Errorf("请求不得通过查询参数提供身份、凭据或跳转目标")
	}
	if r.Body == nil || r.ContentLength == 0 {
		return nil
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return fmt.Errorf("请求体仅支持 application/json")
	}
	if r.ContentLength > notThirdLoginMaxRequestBytes {
		return fmt.Errorf("请求体过大")
	}
	r.Body = http.MaxBytesReader(w, r.Body, notThirdLoginMaxRequestBytes)
	decoder := json.NewDecoder(r.Body)
	var fields map[string]json.RawMessage
	if err := decoder.Decode(&fields); err != nil {
		if err == io.EOF {
			return nil
		}
		return fmt.Errorf("请求参数格式错误")
	}
	if fields == nil {
		return fmt.Errorf("请求体必须是 JSON 对象")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("请求体只能包含一个 JSON 对象")
	}
	fieldNames := make([]string, 0, len(fields))
	for field := range fields {
		fieldNames = append(fieldNames, field)
	}
	return model.ValidateNotThirdLoginClientFields(fieldNames)
}

// canEnterNotThirdLogin 判断是否可以第三方登录，并保持调用方约定的输入、输出和错误边界。
func canEnterNotThirdLogin(user model.User, projectID int64) bool {
	return apihelper.UserCanAccessProject(user, projectID) &&
		authz.HasCustomBusinessPermission(user, projectID, notThirdLoginModule, notThirdLoginAction)
}

// requireNotThirdLoginPermission 校验并取得第三方登录权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func requireNotThirdLoginPermission(s *Server, w http.ResponseWriter, user model.User, projectID int64) bool {
	if canEnterNotThirdLogin(user, projectID) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code":       http.StatusForbidden,
		"message":    "没有该项目的第三方登录入口权限",
		"msg":        "没有该项目的第三方登录入口权限",
		"errorCode":  "PERMISSION_DENIED",
		"projectId":  projectID,
		"permission": authz.BusinessCode(projectID, notThirdLoginModule, notThirdLoginAction),
	})
	return false
}

// auditNotThirdLogin 执行审计第三方登录，并保持调用方约定的输入、输出和错误边界。
func (s *Server) auditNotThirdLogin(r *http.Request, user model.User, projectID int64, outcome, identitySource string) {
	if s.store == nil {
		return
	}
	if err := writeNotThirdLoginAudit(r, s.store, user, projectID, outcome, identitySource); err != nil {
		s.requestLogger(r).Error("write not-third-login audit",
			zap.Error(err),
			zap.Int64("project_id", projectID),
			zap.String("outcome", outcome),
			zap.String("identity_source", identitySource),
		)
	}
}

// auditNotThirdLoginOrReject 执行审计第三方登录，并保持调用方约定的输入、输出和错误边界。
func (s *Server) auditNotThirdLoginOrReject(w http.ResponseWriter, r *http.Request, backend notThirdLoginBackend, user model.User, projectID int64, outcome, identitySource string) bool {
	if backend == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE", "安全审计不可用，入口请求已拒绝")
		return false
	}
	if err := writeNotThirdLoginAudit(r, backend, user, projectID, outcome, identitySource); err != nil {
		s.requestLogger(r).Error("write not-third-login audit",
			zap.Error(err),
			zap.Int64("project_id", projectID),
			zap.String("outcome", outcome),
			zap.String("identity_source", identitySource),
		)
		s.writeAPIError(w, http.StatusServiceUnavailable, "AUDIT_UNAVAILABLE", "安全审计不可用，入口请求已拒绝")
		return false
	}
	return true
}

// writeNotThirdLoginAudit 写入第三方登录审计，并保持调用方约定的输入、输出和错误边界。
func writeNotThirdLoginAudit(r *http.Request, backend notThirdLoginBackend, user model.User, projectID int64, outcome, identitySource string) error {
	event := model.NotThirdLoginAuditEvent{
		ProjectID:      projectID,
		Outcome:        outcome,
		IdentitySource: identitySource,
	}
	return backend.WriteNotThirdLoginAudit(r.Context(), user, event, r.Method, r.URL.Path, strings.TrimSpace(r.RemoteAddr))
}
