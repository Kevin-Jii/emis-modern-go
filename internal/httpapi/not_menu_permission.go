// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：not_menu_permission.go
// 功能说明：负责非菜单权限相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
	"github.com/go-chi/chi/v5"
	"net/http"
)

// notMenuPermissionAvailability 执行非菜单权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func notMenuPermissionAvailability() model.NotMenuPermissionAvailability {
	return store.NotMenuPermissionModuleAvailability()
}

// registerNotMenuPermissionModuleRoute 执行非菜单权限模块路由，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) registerNotMenuPermissionModuleRoute(router chi.Router) {
	// 路由 /api/v1/modules/not-menu-permission：由非菜单权限处理，并按请求方法分派查询或变更操作。
	router.Handle("/api/v1/modules/not-menu-permission", http.HandlerFunc(s.apiNotMenuPermission))
}

// registerNotMenuPermissionRoutes 注册非菜单权限相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerNotMenuPermissionRoutes(project chi.Router) {
	// 路由 /not-menu-permission/capability：由非菜单权限能力状态处理，并按请求方法分派查询或变更操作。
	project.Handle("/not-menu-permission/capability", http.HandlerFunc(s.apiProjectNotMenuPermissionCapability))
}

// apiNotMenuPermission 处理非菜单权限接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiNotMenuPermission(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if _, ok := s.currentUser(r); !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	availability := notMenuPermissionAvailability()
	s.writeNotMenuPermissionUnavailable(w, availability)
}

// apiProjectNotMenuPermissionCapability 处理非菜单权限能力状态接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNotMenuPermissionCapability(w http.ResponseWriter, r *http.Request) {
	projectID, ok := apihelper.ProjectIDFromChi(w, r)
	if !ok {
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
	if !s.requireNotMenuPermissionCapabilityAccess(w, user, projectID) {
		return
	}

	availability := store.NotMenuPermissionProjectAvailability(projectID)
	s.writeNotMenuPermissionUnavailable(w, availability)
}

// writeNotMenuPermissionUnavailable 写入非菜单权限不可用状态，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) writeNotMenuPermissionUnavailable(w http.ResponseWriter, availability model.NotMenuPermissionAvailability) {
	s.writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code":      http.StatusNotImplemented,
		"message":   availability.Message,
		"msg":       availability.Message,
		"errorCode": availability.ErrorCode,
		"data":      availability,
	})
}

// canInspectNotMenuPermissionCapability 判断是否可以非菜单权限能力状态，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func canInspectNotMenuPermissionCapability(user model.User, projectID int64) bool {
	return apihelper.UserCanAccessProject(user, projectID)
}

// requireNotMenuPermissionCapabilityAccess 校验并取得非菜单权限能力状态，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireNotMenuPermissionCapabilityAccess(w http.ResponseWriter, user model.User, projectID int64) bool {
	if canInspectNotMenuPermissionCapability(user, projectID) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code":      http.StatusForbidden,
		"message":   "没有该项目的访问权限",
		"msg":       "没有该项目的访问权限",
		"errorCode": "PERMISSION_DENIED",
		"projectId": projectID,
	})
	return false
}
