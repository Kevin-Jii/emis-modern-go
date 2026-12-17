// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：mass_casualty.go
// 功能说明：负责群伤相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triageapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/triage"
)

var massCasualtyPermissionModules = []string{"PRE_TRIAGE_INJURY", "TRIAGE_ROOM_INJURY"}

// apiProjectMassCasualtyEvents 处理群伤事件接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectMassCasualtyEvents(w http.ResponseWriter, r *http.Request) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return
	}
	eventID, err := optionalPositiveInt64(chi.URLParam(r, "eventId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "群伤事件 ID 无效")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !massCasualtyPathAllowsMethod(eventID, r.Method) {
		massCasualtyMethodNotAllowed(w, eventID > 0, s)
		return
	}
	if !s.requireMassCasualtyPermission(w, user, projectID, r.Method) {
		return
	}

	switch {
	case eventID == 0 && r.Method == http.MethodGet:
		query, queryErr := massCasualtyQuery(r)
		if queryErr != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", queryErr.Error())
			return
		}
		page, listErr := s.massCasualtyService.List(r.Context(), projectID, user, query)
		if errors.Is(listErr, triage.ErrInvalidMassCasualtyEvent) {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "分页或检索条件无效")
			return
		}
		if listErr != nil {
			s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询群伤事件失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
	case eventID == 0 && r.Method == http.MethodPost:
		if !authz.CanAccessRow(user, projectID, user.DeptID, user.ID) {
			s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前角色没有可写入的部门或本人数据范围")
			return
		}
		var input triage.MassCasualtyEventInput
		if decodeErr := decodeStrictJSON(r, &input); decodeErr != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", decodeErr.Error())
			return
		}
		created, createErr := s.massCasualtyService.Create(r.Context(), projectID, user, input, massCasualtyAuditEvent(r, "create", "创建群伤事件"))
		if createErr != nil {
			s.writeMassCasualtyError(w, createErr, "创建群伤事件失败")
			return
		}
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
	case eventID > 0 && r.Method == http.MethodPut:
		var input triage.MassCasualtyEventInput
		if decodeErr := decodeStrictJSON(r, &input); decodeErr != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", decodeErr.Error())
			return
		}
		updated, updateErr := s.massCasualtyService.Update(r.Context(), projectID, eventID, user, input, massCasualtyAuditEvent(r, "update", fmt.Sprintf("更新群伤事件 %d", eventID)))
		if updateErr != nil {
			s.writeMassCasualtyError(w, updateErr, "更新群伤事件失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
	case eventID > 0 && r.Method == http.MethodDelete:
		version, versionErr := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64)
		if versionErr != nil || version <= 0 {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 version")
			return
		}
		deleteErr := s.massCasualtyService.Delete(r.Context(), projectID, eventID, version, user, massCasualtyAuditEvent(r, "delete", fmt.Sprintf("删除群伤事件 %d", eventID)))
		if deleteErr != nil {
			s.writeMassCasualtyError(w, deleteErr, "删除群伤事件失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// massCasualtyQuery 执行群伤查询，并保持调用方约定的输入、输出和错误边界。
func massCasualtyQuery(r *http.Request) (triage.MassCasualtyEventQuery, error) {
	pageNum, err := positiveIntWithDefault(r.URL.Query().Get("pageNum"), 1)
	if err != nil {
		return triage.MassCasualtyEventQuery{}, fmt.Errorf("pageNum 无效")
	}
	pageSize, err := positiveIntWithDefault(r.URL.Query().Get("pageSize"), 20)
	if err != nil {
		return triage.MassCasualtyEventQuery{}, fmt.Errorf("pageSize 无效")
	}
	return triage.MassCasualtyEventQuery{Condition: r.URL.Query().Get("condition"), PageNum: pageNum, PageSize: pageSize}, nil
}

// optionalPositiveInt64 解析可选正整数参数，空值返回零，非正数或格式错误返回校验错误。
func optionalPositiveInt64(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return value, nil
}

// positiveIntWithDefault 解析正整数分页参数，空值使用默认值，非法输入返回校验错误。
func positiveIntWithDefault(raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return value, nil
}

// massCasualtyPathAllowsMethod 执行群伤，并保持调用方约定的输入、输出和错误边界。
func massCasualtyPathAllowsMethod(eventID int64, method string) bool {
	if eventID > 0 {
		return method == http.MethodPut || method == http.MethodDelete
	}
	return method == http.MethodGet || method == http.MethodPost
}

// massCasualtyMethodNotAllowed 执行群伤，并保持调用方约定的输入、输出和错误边界。
func massCasualtyMethodNotAllowed(w http.ResponseWriter, detail bool, s *Server) {
	if detail {
		w.Header().Set("Allow", "PUT, DELETE")
	} else {
		w.Header().Set("Allow", "GET, POST")
	}
	s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
}

// requireMassCasualtyPermission 校验并取得群伤权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireMassCasualtyPermission(w http.ResponseWriter, user model.User, projectID int64, method string) bool {
	bit := registrationPermissionBit(method)
	for _, module := range massCasualtyPermissionModules {
		if authz.HasBusinessPermission(user, projectID, module, bit) {
			return true
		}
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区群伤事件的操作权限")
	return false
}

// massCasualtyAuditEvent 执行群伤审计事件，并保持调用方约定的输入、输出和错误边界。
func massCasualtyAuditEvent(r *http.Request, action, detail string) triage.AuditEvent {
	return triage.AuditEvent{Module: "MASS_CASUALTY_EVENTS", Action: action, Method: r.Method, Path: r.URL.Path, Detail: detail, IP: r.RemoteAddr}
}

// writeMassCasualtyError 写入群伤错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeMassCasualtyError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, triage.ErrInvalidMassCasualtyEvent), errors.Is(err, triage.ErrInvalidMassCasualtyVersion):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "群伤事件字段或 version 无效")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "群伤事件已被其他用户修改，请刷新后重试")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "群伤事件不存在")
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "群伤事件不在当前数据权限范围内")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
