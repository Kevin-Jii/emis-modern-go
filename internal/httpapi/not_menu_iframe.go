// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：not_menu_iframe.go
// 功能说明：负责非菜单内嵌页面相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
)

const notMenuIframePermissionModule = store.NotMenuIframeModuleCode

// registerNotMenuIframeRoutes 注册非菜单内嵌页面相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerNotMenuIframeRoutes(project chi.Router) {
	// GET /not-menu-iframe：查询非菜单内嵌页面。
	project.Get("/not-menu-iframe", s.apiProjectNotMenuIframe)
}

// apiProjectNotMenuIframe 处理非菜单内嵌页面接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNotMenuIframe(w http.ResponseWriter, r *http.Request) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !canQueryNotMenuIframe(user, projectID) {
		s.auditNotMenuIframe(r, user, projectID, "query_denied")
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有嵌入页面查询权限", "errorCode": "PERMISSION_DENIED",
			"projectId":  projectID,
			"permission": authz.BusinessCode(projectID, notMenuIframePermissionModule, authz.PermissionMaskCode(authz.PermQuery)),
		})
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "嵌入页面契约存储不可用")
		return
	}
	availability, err := s.store.NotMenuIframeAvailability(r.Context(), projectID)
	if err != nil {
		s.auditNotMenuIframe(r, user, projectID, "query_failed")
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询嵌入页面能力失败")
		return
	}
	s.auditNotMenuIframe(r, user, projectID, "query_unavailable")
	s.writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code":      http.StatusNotImplemented,
		"message":   "旧版 iframe 目标地址尚未形成可验证的后端契约",
		"errorCode": "NOT_IMPLEMENTED",
		"data":      availability,
	})
}

// canQueryNotMenuIframe 判断是否可以查询非菜单内嵌页面，并保持调用方约定的输入、输出和错误边界。
func canQueryNotMenuIframe(user model.User, projectID int64) bool {
	return apihelper.UserCanAccessProject(user, projectID) &&
		authz.HasBusinessPermission(user, projectID, notMenuIframePermissionModule, authz.PermQuery)
}

// auditNotMenuIframe 执行审计非菜单内嵌页面，并保持调用方约定的输入、输出和错误边界。
func (s *Server) auditNotMenuIframe(r *http.Request, user model.User, projectID int64, outcome string) {
	if s.store == nil {
		return
	}
	s.audit(
		r,
		user,
		notMenuIframePermissionModule,
		outcome,
		fmt.Sprintf("projectId=%d; outcome=%s; targetUrlReturned=false", projectID, outcome),
	)
}
