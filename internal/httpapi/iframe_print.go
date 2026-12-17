// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：iframe_print.go
// 功能说明：负责内嵌页面打印相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"net/http"
)

const iframePrintPermissionModule = "NOT_MENU_IFRAME_PRINT"

// apiProjectIframePrintCapability 处理内嵌页面打印能力状态接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectIframePrintCapability(w http.ResponseWriter, r *http.Request) {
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
	if !s.requireIframePrintPermission(w, user, projectID) {
		return
	}

	capability := model.IframePrintCapability{
		ModuleCode:         iframePrintPermissionModule,
		SourcePrefix:       "not-menu-iframe-print",
		TableName:          "emis_not_menu_iframe_print",
		Status:             "MODULE_UNAVAILABLE",
		PayloadSource:      "parent_window_dom",
		ServerDataContract: false,
		Message:            "旧版仅支持父页面注入 DOM 后的浏览器打印，服务端打印数据契约尚未验证",
	}
	if s.store != nil {
		capability = s.store.IframePrintCapability(r.Context(), projectID)
	}
	s.writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code": http.StatusNotImplemented, "message": capability.Message,
		"msg": capability.Message, "errorCode": "MODULE_UNAVAILABLE", "data": capability,
	})
}

// requireIframePrintPermission 校验并取得内嵌页面打印权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireIframePrintPermission(w http.ResponseWriter, user model.User, projectID int64) bool {
	if authz.HasBusinessPermission(user, projectID, iframePrintPermissionModule, authz.PermQuery) {
		return true
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有嵌入页面打印查询权限")
	return false
}
