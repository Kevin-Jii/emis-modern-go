package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

const notMenuIframePermissionModule = store.NotMenuIframeModuleCode

// registerNotMenuIframeRoutes keeps this module independently mountable. The
// shared router already mounts the same placeholder route, so integration does
// not require changing router.go.
func (s *Server) registerNotMenuIframeRoutes(project chi.Router) {
	project.Get("/not-menu-iframe", s.apiProjectNotMenuIframe)
}

// apiProjectNotMenuIframe is an explicit boundary for the legacy embedded
// page. Authentication and project permission are real; the 501 response is
// intentional until the legacy dynamic-menu target is given a stable schema.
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

func canQueryNotMenuIframe(user model.User, projectID int64) bool {
	return userCanAccessProject(user, projectID) &&
		authz.HasBusinessPermission(user, projectID, notMenuIframePermissionModule, authz.PermQuery)
}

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
