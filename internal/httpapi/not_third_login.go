package httpapi

import (
	"net/http"
	"strings"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

const (
	notThirdLoginModule = "NOT_THIRD_LOGIN"
	notThirdLoginAction = "ENTRY"
)

// apiProjectNotThirdLogin validates the legacy context and deliberately stops
// at the unavailable boundary. The old free-login provider and its SSO
// contract are not available to this service, so no secret or token is made.
func (s *Server) apiProjectNotThirdLogin(w http.ResponseWriter, r *http.Request) {
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !requireNotThirdLoginPermission(s, w, user, projectID) {
		return
	}
	values, err := parsePayload(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求参数格式错误")
		return
	}
	entry := model.NotThirdLoginEntry{
		EmployeeNo:           strings.TrimSpace(firstValue(values, "employeeNo", "ygdm", "empid")),
		SystemID:             strings.TrimSpace(firstValue(values, "systemId", "systemid")),
		HospitalCode:         strings.TrimSpace(firstValue(values, "hospitalCode", "hospital_code")),
		LegacyContextPresent: firstValue(values, "legacyContextPresent") == "true" || firstValue(values, "CanShuZ", "canShuZ") != "",
	}
	if err := entry.Validate(); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	s.writeAPIError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "第三方免密身份提供方、令牌签发和动态菜单契约尚未接入正式服务")
}

func requireNotThirdLoginPermission(s *Server, w http.ResponseWriter, user model.User, projectID int64) bool {
	if authz.HasCustomBusinessPermission(user, projectID, notThirdLoginModule, notThirdLoginAction) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有该项目的第三方登录入口权限", "msg": "没有该项目的第三方登录入口权限",
		"errorCode": "PERMISSION_DENIED", "permission": authz.BusinessCode(projectID, notThirdLoginModule, notThirdLoginAction),
	})
	return false
}
