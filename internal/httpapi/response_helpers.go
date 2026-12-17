// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：response_helpers.go
// 功能说明：装配 HTTP 服务依赖，并处理认证、兼容接口、请求解析、权限过滤和统一响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
	"encoding/json"
	"go.uber.org/zap"
	"net/http"
	"strings"
)

// requirePermission 校验并取得权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requirePermission(w http.ResponseWriter, r *http.Request, user model.User, resource, action string) bool {
	if action == "" {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return false
	}
	object := authorizationObject(resource, 0)
	if resource == "campuses" {
		if isSuperAdmin(user) {
			return true
		}
		s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": "院区配置仅限超级管理员操作", "permission": authz.ScopedPermission("system", resource, action)})
		return false
	}
	allowed, err := authz.Authorize(user, object, action)
	if err != nil {
		s.requestLogger(r).Error("authorize request",
			zap.Error(err),
			zap.String("resource", resource),
			zap.String("action", action),
		)
		s.writeMessage(w, http.StatusInternalServerError, "权限检查失败")
		return false
	}
	if !allowed {
		s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": "没有执行该操作的权限", "permission": authz.ScopedPermission(strings.SplitN(object, ":", 2)[0], resource, action)})
		return false
	}
	return true
}

// requirePermissionForProject 校验并取得权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requirePermissionForProject(w http.ResponseWriter, r *http.Request, user model.User, resource, action string, projectID int64) bool {
	if action == "" {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return false
	}
	object := authorizationObject(resource, projectID)
	allowed, err := authz.AuthorizeForProject(user, projectID, object, action)
	if err != nil {
		s.requestLogger(r).Error("authorize project request",
			zap.Error(err),
			zap.Int64("project_id", projectID),
			zap.String("resource", resource),
			zap.String("action", action),
		)
		s.writeMessage(w, http.StatusInternalServerError, "权限检查失败")
		return false
	}
	if !allowed {
		parts := strings.SplitN(object, ":", 2)
		s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": "没有执行该项目操作的权限", "projectId": projectID, "permission": authz.ScopedPermission(parts[0], parts[1], action)})
		return false
	}
	return true
}

// audit 执行审计，并保持调用方约定的输入、输出和错误边界。
func (s *Server) audit(r *http.Request, user model.User, module, action, detail string) {
	if s == nil || s.store == nil {
		return
	}
	if err := s.store.WriteAuditLog(r.Context(), user, module, action, r.Method, r.URL.Path, detail, r.RemoteAddr); err != nil {
		s.requestLogger(r).Error("write audit log",
			zap.Error(err),
			zap.String("module", module),
			zap.String("action", action),
		)
	}
}

// bearerToken 执行令牌，并保持调用方约定的输入、输出和错误边界。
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

// writeCORS 写入跨域访问，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeCORS(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	for _, allowed := range s.config.CORS.AllowedOrigins {
		if allowed == origin && origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			break
		}
	}
	w.Header().Set("Vary", "Origin")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, If-Match, X-Upload-Token, X-Request-ID")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
}

// writeMessage 写入消息，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeMessage(w http.ResponseWriter, code int, message string) {
	status := http.StatusOK
	payload := map[string]any{"code": code, "message": message, "msg": message}
	if code >= http.StatusBadRequest && code <= 599 {
		status = code
		payload["errorCode"] = defaultErrorCode(code)
	}
	s.writeJSON(w, status, payload)
}

// writeAPIError 写入错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	s.writeJSON(w, status, map[string]any{
		"code": status, "message": message, "msg": message, "errorCode": errorCode,
	})
}

// writeExternalError 写入外部系统错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeExternalError(w http.ResponseWriter, err error) {
	status := integration.HTTPStatus(err)
	s.writeAPIError(w, status, integration.PublicErrorCode(err), "外部系统暂时不可用")
}

// normalizedAdapters 执行适配器，并保持调用方约定的输入、输出和错误边界。
func normalizedAdapters(adapters integration.Adapters) integration.Adapters {
	disabled := integration.NewDisabledAdapters()
	if adapters.MPI == nil {
		adapters.MPI = disabled.MPI
	}
	if adapters.HIS == nil {
		adapters.HIS = disabled.HIS
	}
	if adapters.LIS == nil {
		adapters.LIS = disabled.LIS
	}
	if adapters.PACS == nil {
		adapters.PACS = disabled.PACS
	}
	if adapters.CA == nil {
		adapters.CA = disabled.CA
	}
	if adapters.Print == nil {
		adapters.Print = disabled.Print
	}
	if adapters.ThirdParty == nil {
		adapters.ThirdParty = disabled.ThirdParty
	}
	return adapters
}

// defaultErrorCode 生成错误编码，并保持调用方约定的输入、输出和错误边界。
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

// writeJSON 写入JSON，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.zapLogger().Error("write HTTP response", zap.Error(err), zap.Int("status", status))
	}
}
