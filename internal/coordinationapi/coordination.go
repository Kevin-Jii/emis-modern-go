// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：coordination.go
// 功能说明：负责协同相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package coordinationapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/triage"
)

// apiProjectMassCasualtyCoordinations 处理群伤协同接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectMassCasualtyCoordinations(w http.ResponseWriter, r *http.Request) {
	projectID, projectErr := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	eventID, eventErr := strconv.ParseInt(chi.URLParam(r, "eventId"), 10, 64)
	coordinationID, coordinationErr := optionalPositiveInt64(chi.URLParam(r, "coordinationId"))
	if projectErr != nil || projectID <= 0 || eventErr != nil || eventID <= 0 || coordinationErr != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目、群伤事件或协调记录 ID 无效")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !coordinationPathAllowsMethod(coordinationID, r.Method) {
		coordinationMethodNotAllowed(w, coordinationID > 0, s)
		return
	}
	if !s.requireMassCasualtyPermission(w, user, projectID, r.Method) {
		return
	}

	switch {
	case coordinationID == 0 && r.Method == http.MethodGet:
		values, err := s.coordinationService.List(r.Context(), projectID, eventID, user)
		if err != nil {
			s.writeCoordinationError(w, err, "查询群伤协调记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": values})
	case coordinationID == 0 && r.Method == http.MethodPost:
		var input triage.MassCasualtyCoordinationInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		created, err := s.coordinationService.Create(r.Context(), projectID, eventID, user, input, coordinationAuditEvent(r, "create", eventID, 0))
		if err != nil {
			s.writeCoordinationError(w, err, "创建群伤协调记录失败")
			return
		}
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
	case coordinationID > 0 && r.Method == http.MethodPut:
		var input triage.MassCasualtyCoordinationInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		updated, err := s.coordinationService.Update(r.Context(), projectID, eventID, coordinationID, user, input, coordinationAuditEvent(r, "update", eventID, coordinationID))
		if err != nil {
			s.writeCoordinationError(w, err, "更新群伤协调记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
	case coordinationID > 0 && r.Method == http.MethodDelete:
		version, err := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64)
		if err != nil || version <= 0 {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 version")
			return
		}
		if err := s.coordinationService.Delete(r.Context(), projectID, eventID, coordinationID, version, user, coordinationAuditEvent(r, "delete", eventID, coordinationID)); err != nil {
			s.writeCoordinationError(w, err, "删除群伤协调记录失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// coordinationPathAllowsMethod 执行协同，并保持调用方约定的输入、输出和错误边界。
func coordinationPathAllowsMethod(coordinationID int64, method string) bool {
	if coordinationID > 0 {
		return method == http.MethodPut || method == http.MethodDelete
	}
	return method == http.MethodGet || method == http.MethodPost
}

// coordinationMethodNotAllowed 执行协同，并保持调用方约定的输入、输出和错误边界。
func coordinationMethodNotAllowed(w http.ResponseWriter, detail bool, s *Server) {
	if detail {
		w.Header().Set("Allow", "PUT, DELETE")
	} else {
		w.Header().Set("Allow", "GET, POST")
	}
	s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
}

// coordinationAuditEvent 执行协同审计事件，并保持调用方约定的输入、输出和错误边界。
func coordinationAuditEvent(r *http.Request, action string, eventID, coordinationID int64) triage.AuditEvent {
	detail := fmt.Sprintf("%s 群伤事件 %d 的协调记录", action, eventID)
	if coordinationID > 0 {
		detail = fmt.Sprintf("%s 群伤协调记录 %d", action, coordinationID)
	}
	return triage.AuditEvent{Module: "MASS_CASUALTY_COORDINATIONS", Action: action, Method: r.Method, Path: r.URL.Path, Detail: detail, IP: r.RemoteAddr}
}

// writeCoordinationError 写入协同错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeCoordinationError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, triage.ErrInvalidCoordination):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "协调记录字段或 version 无效")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "协调记录已被其他用户修改，请刷新后重试")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "群伤事件或协调记录不存在")
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "群伤事件不在当前数据权限范围内")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
