package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/store"
	"emis-unified-go/internal/triage"
)

// apiProjectMassCasualtyCoordinations serves nested coordination CRUD. Parent
// event access establishes project and row scope; writes use optimistic locking
// and commit the nested change with audit in one repository transaction.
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

func coordinationPathAllowsMethod(coordinationID int64, method string) bool {
	if coordinationID > 0 {
		return method == http.MethodPut || method == http.MethodDelete
	}
	return method == http.MethodGet || method == http.MethodPost
}

func coordinationMethodNotAllowed(w http.ResponseWriter, detail bool, s *Server) {
	if detail {
		w.Header().Set("Allow", "PUT, DELETE")
	} else {
		w.Header().Set("Allow", "GET, POST")
	}
	s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
}

func coordinationAuditEvent(r *http.Request, action string, eventID, coordinationID int64) triage.AuditEvent {
	detail := fmt.Sprintf("%s 群伤事件 %d 的协调记录", action, eventID)
	if coordinationID > 0 {
		detail = fmt.Sprintf("%s 群伤协调记录 %d", action, coordinationID)
	}
	return triage.AuditEvent{Module: "MASS_CASUALTY_COORDINATIONS", Action: action, Method: r.Method, Path: r.URL.Path, Detail: detail, IP: r.RemoteAddr}
}

func (s *Server) writeCoordinationError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, triage.ErrInvalidCoordination):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "协调记录字段或 version 无效")
	case errors.Is(err, store.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "协调记录已被其他用户修改，请刷新后重试")
	case errors.Is(err, store.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "群伤事件或协调记录不存在")
	case errors.Is(err, store.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "群伤事件不在当前数据权限范围内")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
