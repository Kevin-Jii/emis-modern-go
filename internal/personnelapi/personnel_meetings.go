package personnelapi

import (
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"fmt"
	"net/http"
)

// apiProjectPersonnelMorningMeetings 处理人员早会接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelMorningMeetings(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelMeetingHandoverModule, authz.PermQuery) {
		return
	}
	query, err := personnelMorningMeetingQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.store.ListPersonnelMorningMeetings(r.Context(), projectID, user, query)
	if err != nil {
		s.writePersonnelError(w, err, "查询晨会交接失败")
		return
	}
	s.writePersonnelPage(w, page.Rows, page.Total, page.PageNum, page.PageSize, user, projectID, model.PersonnelMeetingHandoverModule)
}

// apiProjectPersonnelMorningMeetingSave 处理人员早会接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelMorningMeetingSave(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodPost) {
		return
	}
	var input model.PersonnelMorningMeetingInput
	if err := decodeStrictJSON(r, &input); err != nil || personnelMorningMeetingInputInvalid(input) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "晨会记录字段、日期或 version 无效")
		return
	}
	permission, action := authz.PermCreate, "create"
	if input.ID > 0 {
		permission, action = authz.PermUpdate, "update"
	}
	if !s.requirePersonnelPermission(w, user, projectID, model.PersonnelMeetingHandoverModule, permission) {
		return
	}
	value, err := s.store.SavePersonnelMorningMeetingAudited(r.Context(), projectID, user, input,
		personnelAuditEvent(r, model.PersonnelMeetingHandoverModule, action, "保存晨会交接记录"))
	if err != nil {
		s.writePersonnelError(w, err, "保存晨会交接失败")
		return
	}
	status := http.StatusOK
	if input.ID == 0 {
		status = http.StatusCreated
	}
	s.writeJSON(w, status, map[string]any{"code": 200, "message": "success", "data": value})
}

// apiProjectPersonnelMorningMeetingDelete 处理人员早会接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelMorningMeetingDelete(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodDelete) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelMeetingHandoverModule, authz.PermDelete) {
		return
	}
	meetingID, version, err := personnelDeleteIdentity(r, "id")
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 id 和 version")
		return
	}
	if err := s.store.DeletePersonnelMorningMeetingAudited(r.Context(), projectID, meetingID, version, user,
		personnelAuditEvent(r, model.PersonnelMeetingHandoverModule, "delete", fmt.Sprintf("删除晨会记录 %d", meetingID))); err != nil {
		s.writePersonnelError(w, err, "删除晨会交接失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiProjectPersonnelExternalDependency 处理人员外部系统接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelExternalDependency(w http.ResponseWriter, r *http.Request, module, system, operation string) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) || !s.requirePersonnelPermission(w, user, projectID, module, authz.PermQuery) {
		return
	}
	s.writeAPIError(w, http.StatusServiceUnavailable, "EXTERNAL_SYSTEM_UNAVAILABLE",
		fmt.Sprintf("%s 外部依赖未配置，无法执行 %s", system, operation))
}
