package httpapi

import (
	"net/http"
	"strings"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

const (
	imitateLoginModule = "IMITATE_LOGIN"
	imitateLoginAction = "ENTRY"
)

// apiProjectImitateLogin validates the legacy entry context and deliberately
// stops at the unavailable boundary until external contracts are verified.
func (s *Server) apiProjectImitateLogin(w http.ResponseWriter, r *http.Request) {
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !requireImitateLoginPermission(s, w, user, projectID) {
		return
	}
	values, err := parsePayload(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求参数格式错误")
		return
	}
	entry := model.ImitateLoginEntry{
		EmployeeNo:    strings.TrimSpace(firstValue(values, "employeeNo", "empid")),
		VisitCard:     strings.TrimSpace(firstValue(values, "visitCard", "vstCad")),
		Mode:          strings.TrimSpace(firstValue(values, "mode", "type")),
		SystemID:      strings.TrimSpace(firstValue(values, "systemId", "systemid")),
		PatientNumber: strings.TrimSpace(firstValue(values, "patientNumber", "mzhm")),
	}
	if err := entry.Validate(); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	s.writeAPIError(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "模拟登录依赖的外部身份、患者查询和目标业务路由契约尚未具备")
}

func requireImitateLoginPermission(s *Server, w http.ResponseWriter, user model.User, projectID int64) bool {
	if authz.HasCustomBusinessPermission(user, projectID, imitateLoginModule, imitateLoginAction) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有该项目的模拟登录入口权限", "msg": "没有该项目的模拟登录入口权限",
		"errorCode": "PERMISSION_DENIED", "permission": authz.BusinessCode(projectID, imitateLoginModule, imitateLoginAction),
	})
	return false
}
