package httpapi

import (
	"net/http"
	"strings"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

const (
	thirdLoginForSzyyyPermissionModule = store.ThirdLoginForSzyyyModuleCode
	thirdLoginForSzyyyPermissionAction = "ENTRY"
)

// apiProjectThirdLoginForSzyyy validates the legacy entry context and stops at
// an explicit unavailable boundary. No upstream credentials or token are
// accepted, generated, persisted, or returned by this endpoint.
func (s *Server) apiProjectThirdLoginForSzyyy(w http.ResponseWriter, r *http.Request) {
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
	if !authz.HasCustomBusinessPermission(user, projectID, thirdLoginForSzyyyPermissionModule, thirdLoginForSzyyyPermissionAction) {
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有该项目的第三方登录入口权限", "msg": "没有该项目的第三方登录入口权限",
			"errorCode": "PERMISSION_DENIED", "permission": authz.BusinessCode(projectID, thirdLoginForSzyyyPermissionModule, thirdLoginForSzyyyPermissionAction),
		})
		return
	}
	values, err := parsePayload(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求参数格式错误")
		return
	}
	entry := model.ThirdLoginForSzyyyEntry{
		EmployeeNo:    strings.TrimSpace(firstValue(values, "employeeNo", "ygdm", "empid")),
		SystemID:      strings.TrimSpace(firstValue(values, "systemId", "systemid")),
		HospitalCode:  strings.TrimSpace(firstValue(values, "hospitalCode", "hospitalcode")),
		ContextSource: strings.TrimSpace(firstValue(values, "contextSource")),
	}
	if err := entry.Validate(); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	availability, err := s.store.ThirdLoginForSzyyyAvailability(r.Context(), projectID)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询第三方登录迁移能力失败")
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
