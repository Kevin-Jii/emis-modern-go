package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

func notMenuPermissionAvailability() model.NotMenuPermissionAvailability {
	return store.NotMenuPermissionModuleAvailability()
}

// registerNotMenuPermissionModuleRoute keeps the existing global endpoint
// independently mountable without changing the shared router.
func (s *Server) registerNotMenuPermissionModuleRoute(router chi.Router) {
	router.Handle("/api/v1/modules/not-menu-permission", http.HandlerFunc(s.apiNotMenuPermission))
}

// registerNotMenuPermissionRoutes declares the project-scoped capability
// boundary. A coordinating router can mount it below /projects/{projectId}.
func (s *Server) registerNotMenuPermissionRoutes(project chi.Router) {
	project.Handle("/not-menu-permission/capability", http.HandlerFunc(s.apiProjectNotMenuPermissionCapability))
}

// apiNotMenuPermission is an authenticated capability boundary for the
// legacy hidden route. The old Vue page only bootstrapped platform state and
// did not define a business resource that this service can safely implement.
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

// apiProjectNotMenuPermissionCapability verifies only project access. The old
// page had no server business action, so this endpoint cannot grant one and
// deliberately returns 501 after the project boundary succeeds.
func (s *Server) apiProjectNotMenuPermissionCapability(w http.ResponseWriter, r *http.Request) {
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
	if !s.requireNotMenuPermissionCapabilityAccess(w, user, projectID) {
		return
	}

	availability := store.NotMenuPermissionProjectAvailability(projectID)
	s.writeNotMenuPermissionUnavailable(w, availability)
}

func (s *Server) writeNotMenuPermissionUnavailable(w http.ResponseWriter, availability model.NotMenuPermissionAvailability) {
	s.writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code":      http.StatusNotImplemented,
		"message":   availability.Message,
		"msg":       availability.Message,
		"errorCode": availability.ErrorCode,
		"data":      availability,
	})
}

func canInspectNotMenuPermissionCapability(user model.User, projectID int64) bool {
	return userCanAccessProject(user, projectID)
}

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
