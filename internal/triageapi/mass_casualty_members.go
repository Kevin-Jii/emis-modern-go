// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：mass_casualty_members.go
// 功能说明：负责群伤成员相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triageapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/triage"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
)

// apiProjectMassCasualtyMembers 处理群伤成员接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectMassCasualtyMembers(w http.ResponseWriter, r *http.Request) {
	projectID, eventID, memberID, user, ok := s.massCasualtyMemberRequestContext(w, r)
	if !ok {
		return
	}
	if !massCasualtyMemberPathAllowsMethod(memberID, r.Method) {
		massCasualtyMemberMethodNotAllowed(w, s, memberID > 0)
		return
	}
	if !s.requireMassCasualtyPermission(w, user, projectID, r.Method) {
		return
	}

	switch {
	case memberID == 0 && r.Method == http.MethodGet:
		query, err := massCasualtyMemberQuery(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		page, err := s.massCasualtyMemberService.List(r.Context(), projectID, eventID, user, query)
		if err != nil {
			s.writeMassCasualtyMemberError(w, err, "查询群伤人员失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
	case memberID > 0 && r.Method == http.MethodPatch:
		var input triage.MassCasualtyMemberPrincipalInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		updated, err := s.massCasualtyMemberService.UpdatePrincipal(r.Context(), projectID, eventID, memberID, user, input, massCasualtyMemberAuditEvent(r, "update_principal", eventID, memberID))
		if err != nil {
			s.writeMassCasualtyMemberError(w, err, "更新群伤负责人失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
	case memberID > 0 && r.Method == http.MethodDelete:
		version, err := apihelper.RequiredVersionWithIfMatch(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 version")
			return
		}
		if err := s.massCasualtyMemberService.Delete(r.Context(), projectID, eventID, memberID, version, user, massCasualtyMemberAuditEvent(r, "delete", eventID, memberID)); err != nil {
			s.writeMassCasualtyMemberError(w, err, "删除群伤人员失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// apiProjectMassCasualtyEmergencyRegistration 处理群伤急诊登记接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectMassCasualtyEmergencyRegistration(w http.ResponseWriter, r *http.Request) {
	projectID, eventID, _, user, ok := s.massCasualtyMemberRequestContext(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireMassCasualtyPermission(w, user, projectID, r.Method) {
		return
	}
	if !authz.CanAccessRow(user, projectID, user.DeptID, user.ID) {
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前角色没有可写入的部门或本人数据范围")
		return
	}
	var input triage.MassCasualtyEmergencyInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.massCasualtyMemberService.RegisterEmergencyMember(r.Context(), projectID, eventID, user, input, massCasualtyMemberAuditEvent(r, "emergency_register", eventID, 0))
	if err != nil {
		s.writeMassCasualtyMemberError(w, err, "群伤患者急诊建档失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
}

// apiProjectMassCasualtyStatistics 处理群伤统计接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectMassCasualtyStatistics(w http.ResponseWriter, r *http.Request) {
	projectID, _, _, user, ok := s.massCasualtyMemberRequestContext(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireMassCasualtyPermission(w, user, projectID, r.Method) {
		return
	}
	query, err := massCasualtyStatisticsQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.massCasualtyMemberService.Statistics(r.Context(), projectID, user, query)
	if err != nil {
		s.writeMassCasualtyMemberError(w, err, "查询群伤统计失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
}

// massCasualtyMemberRequestContext 执行群伤成员请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) massCasualtyMemberRequestContext(w http.ResponseWriter, r *http.Request) (int64, int64, int64, model.User, bool) {
	projectID, projectErr := apihelper.PositivePathIDTrimmed(chi.URLParam(r, "projectId"))
	eventID, eventErr := optionalPositiveInt64(chi.URLParam(r, "eventId"))
	memberID, memberErr := optionalPositiveInt64(chi.URLParam(r, "memberId"))
	if projectErr != nil || eventErr != nil || memberErr != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目、群伤事件或人员 ID 无效")
		return 0, 0, 0, model.User{}, false
	}
	if chi.URLParam(r, "eventId") != "" && eventID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "群伤事件 ID 无效")
		return 0, 0, 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, 0, 0, model.User{}, false
	}
	return projectID, eventID, memberID, user, true
}

// massCasualtyMemberQuery 执行群伤成员查询，并保持调用方约定的输入、输出和错误边界。
func massCasualtyMemberQuery(r *http.Request) (triage.MassCasualtyMemberQuery, error) {
	pageNum, pageSize, err := apihelper.PageQueryCapped(r, 100)
	return triage.MassCasualtyMemberQuery{PageNum: pageNum, PageSize: pageSize}, err
}

// massCasualtyStatisticsQuery 执行群伤统计查询，并保持调用方约定的输入、输出和错误边界。
func massCasualtyStatisticsQuery(r *http.Request) (triage.MassCasualtyStatisticsQuery, error) {
	pageNum, pageSize, err := apihelper.PageQueryCapped(r, 100)
	if err != nil {
		return triage.MassCasualtyStatisticsQuery{}, err
	}
	eventID, err := optionalPositiveInt64(r.URL.Query().Get("eventId"))
	if err != nil {
		return triage.MassCasualtyStatisticsQuery{}, fmt.Errorf("eventId 无效")
	}
	return triage.MassCasualtyStatisticsQuery{
		EventID: eventID, StartDate: r.URL.Query().Get("startDate"), EndDate: r.URL.Query().Get("endDate"),
		PageNum: pageNum, PageSize: pageSize,
	}, nil
}

// massCasualtyMemberPathAllowsMethod 执行群伤成员，并保持调用方约定的输入、输出和错误边界。
func massCasualtyMemberPathAllowsMethod(memberID int64, method string) bool {
	if memberID > 0 {
		return method == http.MethodPatch || method == http.MethodDelete
	}
	return method == http.MethodGet
}

// massCasualtyMemberMethodNotAllowed 执行群伤成员，并保持调用方约定的输入、输出和错误边界。
func massCasualtyMemberMethodNotAllowed(w http.ResponseWriter, s *Server, detail bool) {
	if detail {
		w.Header().Set("Allow", "PATCH, DELETE")
	} else {
		w.Header().Set("Allow", "GET")
	}
	s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
}

// massCasualtyMemberAuditEvent 执行群伤成员审计事件，并保持调用方约定的输入、输出和错误边界。
func massCasualtyMemberAuditEvent(r *http.Request, action string, eventID, memberID int64) triage.AuditEvent {
	detail := fmt.Sprintf("%s 群伤事件 %d 的人员", action, eventID)
	if memberID > 0 {
		detail = fmt.Sprintf("%s 群伤人员 %d", action, memberID)
	}
	return triage.AuditEvent{Module: "MASS_CASUALTY_MEMBERS", Action: action, Method: r.Method, Path: r.URL.Path, Detail: detail, IP: r.RemoteAddr}
}

// writeMassCasualtyMemberError 写入群伤成员错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeMassCasualtyMemberError(w http.ResponseWriter, err error, fallback string) {
	var externalErr *integration.Error
	switch {
	case errors.As(err, &externalErr):
		apihelper.WriteExternalError(w, err)
	case errors.Is(err, triage.ErrInvalidMassCasualtyMember), errors.Is(err, triage.ErrInvalidMassCasualtyMemberVersion):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "群伤人员字段、筛选条件或 version 无效")
	case errors.Is(err, triage.ErrMassCasualtyPatientMismatch):
		s.writeAPIError(w, http.StatusConflict, "PATIENT_IDENTITY_MISMATCH", "就诊卡对应患者与表单姓名或性别不一致，请核对后重试")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "群伤人员已被其他用户修改或该急诊记录已关联，请刷新后重试")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "群伤事件或人员不存在")
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "群伤事件或人员不在当前数据权限范围内")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
