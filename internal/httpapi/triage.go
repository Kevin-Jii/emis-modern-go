package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
	"emis-unified-go/internal/triage"
)

var triageTimeoutPermissionModules = []string{"PRE_TRIAGE_REMINDER", "TRIAGE_ROOM_REMINDER"}

type triageTimeoutRulesRequest struct {
	Rules []triage.TimeoutRuleInput `json:"rules"`
}

// apiProjectTriageTimeoutRules lists or atomically updates project-wide triage
// timeout rules. It requires Query for GET or Update for PUT in either triage
// reminder module; PUT writes its audit event in the repository transaction.
func (s *Server) apiProjectTriageTimeoutRules(w http.ResponseWriter, r *http.Request) {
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
	if !s.requireTriageTimeoutPermission(w, user, projectID, r.Method) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		rules, listErr := s.triageService.List(r.Context(), projectID)
		if listErr != nil {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询分诊超时规则失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rules})
	case http.MethodPut:
		var payload triageTimeoutRulesRequest
		if decodeErr := decodeStrictJSON(r, &payload); decodeErr != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", decodeErr.Error())
			return
		}
		event := triage.AuditEvent{
			Module: "TRIAGE_TIMEOUT_RULES",
			Action: "update",
			Method: r.Method,
			Path:   r.URL.Path,
			Detail: fmt.Sprintf("更新 %d 条分诊超时规则", len(payload.Rules)),
			IP:     r.RemoteAddr,
		}
		rules, putErr := s.triageService.Put(r.Context(), projectID, user, payload.Rules, event)
		if errors.Is(putErr, triage.ErrInvalidTimeoutRules) {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "规则必须包含唯一的分诊等级、有效版本，并至少配置一个 1 至 1440 分钟的超时时间")
			return
		}
		if errors.Is(putErr, store.ErrConflict) {
			s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "规则已被其他用户修改，请刷新后重试")
			return
		}
		if putErr != nil {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "保存分诊超时规则失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rules})
	default:
		w.Header().Set("Allow", "GET, PUT")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
	}
}

func (s *Server) requireTriageTimeoutPermission(w http.ResponseWriter, user model.User, projectID int64, method string) bool {
	var requiredBit uint64
	switch method {
	case http.MethodGet:
		requiredBit = authz.PermQuery
	case http.MethodPut:
		requiredBit = authz.PermUpdate
	default:
		w.Header().Set("Allow", "GET, PUT")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return false
	}
	for _, module := range triageTimeoutPermissionModules {
		if authz.HasBusinessPermission(user, projectID, module, requiredBit) {
			return true
		}
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区分诊超时规则的操作权限")
	return false
}
