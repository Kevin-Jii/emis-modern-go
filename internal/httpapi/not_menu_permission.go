package httpapi

import (
	"net/http"

	"emis-unified-go/internal/model"
)

const notMenuPermissionUnavailableMessage = "旧版权限中转页没有可验证的后端业务契约"

func notMenuPermissionAvailability() model.NotMenuPermissionAvailability {
	return model.NotMenuPermissionAvailability{
		ModuleCode:   "not_menu_permission",
		SourcePrefix: "not-menu-permission",
		TableName:    "emis_not_menu_permission",
		LegacyRoute:  "/permission",
		Status:       "unavailable",
		ErrorCode:    "MODULE_UNAVAILABLE",
		Message:      notMenuPermissionUnavailableMessage,
	}
}

// apiNotMenuPermission is an authenticated capability boundary for the
// legacy hidden route. The old Vue page only bootstrapped platform state and
// did not define a business resource that this service can safely implement.
func (s *Server) apiNotMenuPermission(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	if _, ok := s.currentUser(r); !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	availability := notMenuPermissionAvailability()
	s.writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code":      http.StatusNotImplemented,
		"message":   availability.Message,
		"msg":       availability.Message,
		"errorCode": availability.ErrorCode,
		"data":      availability,
	})
}
