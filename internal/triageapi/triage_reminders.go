// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：triage_reminders.go
// 功能说明：负责分诊提醒相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triageapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/triage"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
)

// apiProjectTriageTimeoutReminders 处理分诊超时提醒接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectTriageTimeoutReminders(w http.ResponseWriter, r *http.Request) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireTriageReminderQueryPermission(w, user, projectID) {
		return
	}

	query := apihelper.PatientQueryFromValues(r.URL.Query())
	candidates, err := s.patientStore.ListTriageReminderPatients(r.Context(), projectID, user, query)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询候诊超时患者失败")
		return
	}
	rules, err := s.service.List(r.Context(), projectID)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询分诊超时规则失败")
		return
	}
	reminders := triage.BuildTimeoutReminders(candidates, rules, now())

	pageNum := int(int64Value(firstValue(r.URL.Query(), "pageNum", "page", "pageNo")))
	if pageNum <= 0 {
		pageNum = 1
	}
	pageSize := int(int64Value(firstValue(r.URL.Query(), "pageSize", "limit")))
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 100 {
		pageSize = 100
	}
	start := (pageNum - 1) * pageSize
	if start > len(reminders) {
		start = len(reminders)
	}
	end := start + pageSize
	if end > len(reminders) {
		end = len(reminders)
	}
	rows := reminders[start:end]
	response := map[string]any{
		"code":    200,
		"message": "success",
		"data": map[string]any{
			"rows": rows, "total": len(reminders), "pageNum": pageNum, "pageSize": pageSize,
		},
		"page":  map[string]any{"pageNum": pageNum, "pageSize": pageSize, "total": len(reminders)},
		"total": len(reminders),
	}
	s.writeJSON(w, http.StatusOK, response)
}

// requireTriageReminderQueryPermission 校验并取得分诊提醒查询权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireTriageReminderQueryPermission(w http.ResponseWriter, user model.User, projectID int64) bool {
	for _, module := range triageTimeoutPermissionModules {
		if authz.HasBusinessPermission(user, projectID, module, authz.PermQuery) {
			return true
		}
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有候诊超时提醒查询权限")
	return false
}
