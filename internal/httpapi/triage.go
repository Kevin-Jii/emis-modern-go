// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：triage.go
// 功能说明：负责分诊相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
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

// apiProjectTriageTimeoutRules 处理分诊超时规则接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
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

// requireTriageTimeoutPermission 校验并取得分诊超时权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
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
