package httpapi

import (
	"net/http"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

const iframePrintPermissionModule = "NOT_MENU_IFRAME_PRINT"

// apiProjectIframePrintCapability exposes the only verified server boundary
// for the legacy hidden iframe route. It intentionally returns 501 after
// authorization because the old page never defined a server print payload.
func (s *Server) apiProjectIframePrintCapability(w http.ResponseWriter, r *http.Request) {
	projectID, ok := projectIDFromChi(w, r, s)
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

func (s *Server) requireIframePrintPermission(w http.ResponseWriter, user model.User, projectID int64) bool {
	if authz.HasBusinessPermission(user, projectID, iframePrintPermissionModule, authz.PermQuery) {
		return true
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有嵌入页面打印查询权限")
	return false
}
