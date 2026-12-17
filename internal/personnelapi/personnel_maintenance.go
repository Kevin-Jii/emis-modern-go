// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：personnel_maintenance.go
// 功能说明：负责人员维护相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package personnelapi

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/personnelstore"
)

var personnelColorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// registerPersonnelMaintenanceRoutes 注册人员维护相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerPersonnelMaintenanceRoutes(project chi.Router) {
	// 路由 /personnel/jz-emp-list：由人员处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/jz-emp-list", http.HandlerFunc(s.apiProjectPersonnelStaff))
	// 路由 /personnel/empl-list：由人员候选人员处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/empl-list", http.HandlerFunc(s.apiProjectPersonnelCandidates))
	// 路由 /personnel/jz-emp-info：由人员变更处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/jz-emp-info", http.HandlerFunc(s.apiProjectPersonnelStaffMutation))
	// 路由 /personnel/jizhen-paiban-list：由人员班次处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/jizhen-paiban-list", http.HandlerFunc(s.apiProjectPersonnelShifts))
	// 路由 /personnel/banci-sort-num：由人员班次医嘱处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/banci-sort-num", http.HandlerFunc(s.apiProjectPersonnelShiftOrder))
	// 路由 /personnel/banci-use-flag：由人员班次状态处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/banci-use-flag", http.HandlerFunc(s.apiProjectPersonnelShiftState))
	// 路由 /personnel/banci：由人员班次变更处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/banci", http.HandlerFunc(s.apiProjectPersonnelShiftMutation))
	// 路由 /personnel/staff-paiban-sort-by-name-or-id：由人员医嘱处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/staff-paiban-sort-by-name-or-id", http.HandlerFunc(s.apiProjectPersonnelStaffOrder))
	// 路由 /personnel/or-update-staff-paiban-sort：由人员医嘱变更处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/or-update-staff-paiban-sort", http.HandlerFunc(s.apiProjectPersonnelStaffOrderMutation))
	// 路由 /personnel/pai-ban-by-date：由人员每周处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/pai-ban-by-date", http.HandlerFunc(s.apiProjectPersonnelWeeklySchedule))
	// 路由 /personnel/update-pai-ban-by-date：由人员每周变更处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/update-pai-ban-by-date", http.HandlerFunc(s.apiProjectPersonnelWeeklyScheduleMutation))

	// 路由 /personnel/emis-jj-ban-list：由人员护士交接班处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/emis-jj-ban-list", http.HandlerFunc(s.apiProjectPersonnelNurseHandovers))
	// 路由 /personnel/emis-jj-ban：由人员护士交接班变更处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/emis-jj-ban", http.HandlerFunc(s.apiProjectPersonnelNurseHandoverMutation))
	// 路由 /personnel/jian-jie-ban-mx-by-jjid：由人员护士交接班详情处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/jian-jie-ban-mx-by-jjid", http.HandlerFunc(s.apiProjectPersonnelNurseHandoverDetail))
	// 路由 /personnel/jin-yun-emis-jj-ban-list：由人员医生交接班处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/jin-yun-emis-jj-ban-list", http.HandlerFunc(s.apiProjectPersonnelDoctorHandovers))
	// 路由 /personnel/jin-yun-emis-jj-ban：由人员医生交接班变更处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/jin-yun-emis-jj-ban", http.HandlerFunc(s.apiProjectPersonnelDoctorHandoverMutation))
	// 路由 /personnel/jin-yun-jiao-jie-ban-mx-by-jjid：由人员医生交接班详情处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/jin-yun-jiao-jie-ban-mx-by-jjid", http.HandlerFunc(s.apiProjectPersonnelDoctorHandoverDetail))
	// 路由 /personnel/jiao-jie-search-ys：由人员医生检索处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/jiao-jie-search-ys", http.HandlerFunc(s.apiProjectPersonnelDoctorSearch))
	// 路由 /personnel/successor-affirm-time：由人员交接班处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/successor-affirm-time", http.HandlerFunc(s.apiProjectPersonnelHandoverAffirm))

	// 路由 /personnel/chjj-inf-by-time：由人员早会处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/chjj-inf-by-time", http.HandlerFunc(s.apiProjectPersonnelMorningMeetings))
	// 路由 /personnel/save-morning-meeting-api：由人员早会处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/save-morning-meeting-api", http.HandlerFunc(s.apiProjectPersonnelMorningMeetingSave))
	// 路由 /personnel/delete-morning-meeting-api：由人员早会处理，并按请求方法分派查询或变更操作。
	project.Handle("/personnel/delete-morning-meeting-api", http.HandlerFunc(s.apiProjectPersonnelMorningMeetingDelete))

	s.registerPersonnelExternalRoute(project, "/personnel/hzqk-list-by-bc-time-and-ys-of-ning-hai", model.PersonnelShiftDocumentModule, "HIS", "ListPatientConditionsForDocumentHandover")
	s.registerPersonnelExternalRoute(project, "/personnel/hzqk-list-by-bc-time", model.PersonnelShiftChangeModule, "HIS", "ListPatientConditionsForHandover")
	s.registerPersonnelExternalRoute(project, "/personnel/burglary-record", model.PersonnelDoctorHandoverModule, "EMR", "GetPatientBriefHistory")
	s.registerPersonnelExternalRoute(project, "/personnel/jiao-jie-ban-mx-by-jjid-of-jin-yun", model.PersonnelDoctorHandoverModule, "HIS", "ListDoctorHandoverCandidates")
	s.registerPersonnelExternalRoute(project, "/personnel/successor-list", model.PersonnelDoctorHandoverModule, "HIS", "ListSuccessorPatients")
	s.registerPersonnelExternalRoute(project, "/personnel/jian-cha-or-tsqk-info-by-emg-seq", model.PersonnelMeetingHandoverModule, "HIS/LIS/PACS", "GetMorningMeetingClinicalInformation")
	s.registerPersonnelExternalRoute(project, "/personnel/import-in-bed-emg", model.PersonnelMeetingHandoverModule, "HIS", "ImportInBedPatients")
}

// registerPersonnelExternalRoute 执行人员外部系统路由，并保持调用方约定的输入、输出和错误边界。
func (s *Server) registerPersonnelExternalRoute(project chi.Router, path, module, system, operation string) {
	// 动态人员外部路由：把具体路径绑定到统一依赖处理器，并携带模块、系统和操作名称用于权限与错误响应。
	project.Handle(path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectPersonnelExternalDependency(w, r, module, system, operation)
	}))
}

// apiProjectPersonnelStaff 处理人员接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelStaff(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelBasicInfoModule, authz.PermQuery) {
		return
	}
	query, err := personnelPageQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.store.ListPersonnelStaff(r.Context(), projectID, user, query)
	if err != nil {
		s.writePersonnelError(w, err, "查询人员基础信息失败")
		return
	}
	s.writePersonnelPage(w, page.Rows, page.Total, page.PageNum, page.PageSize, user, projectID, model.PersonnelBasicInfoModule)
}

// apiProjectPersonnelCandidates 处理人员候选人员接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelCandidates(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelBasicInfoModule, authz.PermQuery) {
		return
	}
	query, err := personnelPageQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.store.ListPersonnelCandidates(r.Context(), projectID, user, query)
	if err != nil {
		s.writePersonnelError(w, err, "查询待分配人员失败")
		return
	}
	s.writePersonnelPage(w, page.Rows, page.Total, page.PageNum, page.PageSize, user, projectID, model.PersonnelBasicInfoModule)
}

// apiProjectPersonnelStaffMutation 处理人员变更接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelStaffMutation(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPost:
		if !s.requirePersonnelPermission(w, user, projectID, model.PersonnelBasicInfoModule, authz.PermCreate) {
			return
		}
		var input model.PersonnelStaffAssignmentInput
		if err := decodeStrictJSON(r, &input); err != nil || len(personnelUniqueStrings(input.EmployeeNumbers)) == 0 || len(input.EmployeeNumbers) > 100 {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "employeeNumbers 必须包含 1 至 100 个有效工号")
			return
		}
		if err := s.store.AssignPersonnelStaffAudited(r.Context(), projectID, user, input.EmployeeNumbers,
			personnelAuditEvent(r, model.PersonnelBasicInfoModule, "create", "分配急诊人员")); err != nil {
			s.writePersonnelError(w, err, "分配急诊人员失败")
			return
		}
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success"})
	case http.MethodPut:
		if !s.requirePersonnelPermission(w, user, projectID, model.PersonnelBasicInfoModule, authz.PermUpdate) {
			return
		}
		var input model.PersonnelStaffUpdateInput
		if err := decodeStrictJSON(r, &input); err != nil || personnelStaffUpdateInvalid(input) {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "人员字段、日期或 version 无效")
			return
		}
		value, err := s.store.UpdatePersonnelStaffAudited(r.Context(), projectID, user, input,
			personnelAuditEvent(r, model.PersonnelBasicInfoModule, "update", fmt.Sprintf("更新人员 %d", input.StaffID)))
		if err != nil {
			s.writePersonnelError(w, err, "更新人员基础信息失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": value})
	case http.MethodDelete:
		if !s.requirePersonnelPermission(w, user, projectID, model.PersonnelBasicInfoModule, authz.PermDelete) {
			return
		}
		staffID, version, err := personnelDeleteIdentity(r, "staffId")
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 staffId 和 version")
			return
		}
		if err := s.store.DeletePersonnelStaffAudited(r.Context(), projectID, staffID, version, user,
			personnelAuditEvent(r, model.PersonnelBasicInfoModule, "delete", fmt.Sprintf("删除人员 %d", staffID))); err != nil {
			s.writePersonnelError(w, err, "删除人员失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		personnelMethodNotAllowed(w, s, "POST, PUT, DELETE")
	}
}

// apiProjectPersonnelStaffOrder 处理人员医嘱接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelStaffOrder(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelShiftMaintenanceModule, authz.PermQuery) {
		return
	}
	query, err := personnelPageQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.store.ListPersonnelStaff(r.Context(), projectID, user, query)
	if err != nil {
		s.writePersonnelError(w, err, "查询排班人员顺序失败")
		return
	}
	s.writePersonnelPage(w, page.Rows, page.Total, page.PageNum, page.PageSize, user, projectID, model.PersonnelShiftMaintenanceModule)
}

// apiProjectPersonnelStaffOrderMutation 处理人员医嘱变更接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelStaffOrderMutation(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodPut) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelShiftMaintenanceModule, authz.PermUpdate) {
		return
	}
	var input model.PersonnelStaffOrderBatchInput
	if err := decodeStrictJSON(r, &input); err != nil || personnelStaffOrderInvalid(input) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "rows 必须包含有效 staffId、sortNum 和 version")
		return
	}
	if err := s.store.ReorderPersonnelStaffAudited(r.Context(), projectID, user, input,
		personnelAuditEvent(r, model.PersonnelShiftMaintenanceModule, "reorder", "更新排班人员顺序")); err != nil {
		s.writePersonnelError(w, err, "更新排班人员顺序失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success"})
}

// apiProjectPersonnelShifts 处理人员班次接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelShifts(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelShiftMaintenanceModule, authz.PermQuery) {
		return
	}
	query, err := personnelShiftQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.store.ListPersonnelShifts(r.Context(), projectID, query)
	if err != nil {
		s.writePersonnelError(w, err, "查询班次失败")
		return
	}
	s.writePersonnelPage(w, page.Rows, page.Total, page.PageNum, page.PageSize, user, projectID, model.PersonnelShiftMaintenanceModule)
}

// apiProjectPersonnelShiftMutation 处理人员班次变更接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelShiftMutation(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPost, http.MethodPut:
		permission := authz.PermCreate
		action := "create"
		if r.Method == http.MethodPut {
			permission, action = authz.PermUpdate, "update"
		}
		if !s.requirePersonnelPermission(w, user, projectID, model.PersonnelShiftMaintenanceModule, permission) {
			return
		}
		var input model.PersonnelShiftInput
		if err := decodeStrictJSON(r, &input); err != nil || personnelShiftInputInvalid(&input, r.Method == http.MethodPut) {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "班次名称、时间、颜色、状态或 version 无效")
			return
		}
		var value model.PersonnelShift
		var err error
		if r.Method == http.MethodPost {
			value, err = s.store.CreatePersonnelShiftAudited(r.Context(), projectID, user, input,
				personnelAuditEvent(r, model.PersonnelShiftMaintenanceModule, action, "新增班次"))
		} else {
			value, err = s.store.UpdatePersonnelShiftAudited(r.Context(), projectID, user, input,
				personnelAuditEvent(r, model.PersonnelShiftMaintenanceModule, action, fmt.Sprintf("更新班次 %d", input.BanciID)))
		}
		if err != nil {
			s.writePersonnelError(w, err, "保存班次失败")
			return
		}
		status := http.StatusOK
		if r.Method == http.MethodPost {
			status = http.StatusCreated
		}
		s.writeJSON(w, status, map[string]any{"code": 200, "message": "success", "data": value})
	case http.MethodDelete:
		if !s.requirePersonnelPermission(w, user, projectID, model.PersonnelShiftMaintenanceModule, authz.PermDelete) {
			return
		}
		shiftID, version, err := personnelDeleteIdentity(r, "banciId")
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 banciId 和 version")
			return
		}
		if err := s.store.DeletePersonnelShiftAudited(r.Context(), projectID, shiftID, version, user,
			personnelAuditEvent(r, model.PersonnelShiftMaintenanceModule, "delete", fmt.Sprintf("删除班次 %d", shiftID))); err != nil {
			s.writePersonnelError(w, err, "删除班次失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		personnelMethodNotAllowed(w, s, "POST, PUT, DELETE")
	}
}

// apiProjectPersonnelShiftState 处理人员班次状态接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelShiftState(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodPut) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelShiftMaintenanceModule, authz.PermUpdate) {
		return
	}
	var input model.PersonnelShiftStateInput
	if err := decodeStrictJSON(r, &input); err != nil || input.BanciID <= 0 || input.Version <= 0 || (input.UseFlag != 0 && input.UseFlag != 1) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "banciId、useflag 或 version 无效")
		return
	}
	value, err := s.store.SetPersonnelShiftStateAudited(r.Context(), projectID, user, input,
		personnelAuditEvent(r, model.PersonnelShiftMaintenanceModule, "state", fmt.Sprintf("更新班次 %d 状态", input.BanciID)))
	if err != nil {
		s.writePersonnelError(w, err, "更新班次状态失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": value})
}

// apiProjectPersonnelShiftOrder 处理人员班次医嘱接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelShiftOrder(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodPut) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelShiftMaintenanceModule, authz.PermUpdate) {
		return
	}
	var input model.PersonnelShiftReorderInput
	if err := decodeStrictJSON(r, &input); err != nil || input.FirstShiftID <= 0 || input.SecondShiftID <= 0 ||
		input.FirstShiftID == input.SecondShiftID || input.FirstVersion <= 0 || input.SecondVersion <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "两个班次 ID 和 version 必须有效且不同")
		return
	}
	if err := s.store.ReorderPersonnelShiftsAudited(r.Context(), projectID, user, input,
		personnelAuditEvent(r, model.PersonnelShiftMaintenanceModule, "reorder", "调整班次顺序")); err != nil {
		s.writePersonnelError(w, err, "调整班次顺序失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success"})
}

// apiProjectPersonnelWeeklySchedule 处理人员每周接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelWeeklySchedule(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelScheduleModule, authz.PermQuery) {
		return
	}
	weekDates, err := personnelWeekDates(strings.Split(r.URL.Query().Get("weekDate"), ","))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	value, err := s.store.ListPersonnelWeeklySchedule(r.Context(), projectID, user, weekDates)
	if err != nil {
		s.writePersonnelError(w, err, "查询周排班失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"weekDates": value.WeekDates, "rows": value.Rows, "permissions": personnelPermissions(user, projectID, model.PersonnelScheduleModule),
	}})
}

// apiProjectPersonnelWeeklyScheduleMutation 处理人员每周变更接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelWeeklyScheduleMutation(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodPut) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelScheduleModule, authz.PermUpdate) {
		return
	}
	var input model.PersonnelWeeklyScheduleInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	weekDates, err := personnelWeekDates(input.WeekDates)
	if err != nil || personnelScheduleInputInvalid(input, weekDates) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "排班周期必须是连续一周、两周或完整自然月，并包含有效人员、班次和 version")
		return
	}
	input.WeekDates = weekDates
	value, err := s.store.SavePersonnelWeeklyScheduleAudited(r.Context(), projectID, user, input,
		personnelAuditEvent(r, model.PersonnelScheduleModule, "update", "保存周排班"))
	if err != nil {
		s.writePersonnelError(w, err, "保存周排班失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": value})
}

// apiProjectPersonnelNurseHandovers 处理人员护士交接班接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelNurseHandovers(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandovers(w, r, 1, model.PersonnelShiftChangeModule)
}

// apiProjectPersonnelDoctorHandovers 处理人员医生交接班接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelDoctorHandovers(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandovers(w, r, 0, model.PersonnelDoctorHandoverModule)
}

// apiProjectPersonnelHandovers 处理人员交接班接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelHandovers(w http.ResponseWriter, r *http.Request, jobFlag int, module string) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) || !s.requirePersonnelPermission(w, user, projectID, module, authz.PermQuery) {
		return
	}
	query, err := personnelHandoverQuery(r, jobFlag)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.store.ListPersonnelHandovers(r.Context(), projectID, user, query)
	if err != nil {
		s.writePersonnelError(w, err, "查询交接记录失败")
		return
	}
	s.writePersonnelPage(w, page.Rows, page.Total, page.PageNum, page.PageSize, user, projectID, module)
}

// apiProjectPersonnelNurseHandoverMutation 处理人员护士交接班变更接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelNurseHandoverMutation(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandoverMutation(w, r, 1, model.PersonnelShiftChangeModule)
}

// apiProjectPersonnelDoctorHandoverMutation 处理人员医生交接班变更接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelDoctorHandoverMutation(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandoverMutation(w, r, 0, model.PersonnelDoctorHandoverModule)
}

// apiProjectPersonnelHandoverMutation 处理人员交接班变更接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelHandoverMutation(w http.ResponseWriter, r *http.Request, jobFlag int, module string) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodPost, http.MethodPut:
		permission, action := authz.PermCreate, "create"
		if r.Method == http.MethodPut {
			permission, action = authz.PermUpdate, "update"
		}
		if !s.requirePersonnelPermission(w, user, projectID, module, permission) {
			return
		}
		var input model.PersonnelHandoverInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		input.JobFlag = jobFlag
		if personnelHandoverInputInvalid(input, r.Method == http.MethodPut) {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "交接人员、班次、明细或 version 无效")
			return
		}
		var value model.PersonnelHandover
		var err error
		if r.Method == http.MethodPost {
			value, err = s.store.CreatePersonnelHandoverAudited(r.Context(), projectID, user, input,
				personnelAuditEvent(r, module, action, "新增交接记录"))
		} else {
			value, err = s.store.UpdatePersonnelHandoverAudited(r.Context(), projectID, user, input,
				personnelAuditEvent(r, module, action, fmt.Sprintf("更新交接记录 %d", input.JJID)))
		}
		if err != nil {
			s.writePersonnelError(w, err, "保存交接记录失败")
			return
		}
		status := http.StatusOK
		if r.Method == http.MethodPost {
			status = http.StatusCreated
		}
		s.writeJSON(w, status, map[string]any{"code": 200, "message": "success", "data": value})
	case http.MethodDelete:
		if !s.requirePersonnelPermission(w, user, projectID, module, authz.PermDelete) {
			return
		}
		handoverID, version, err := personnelDeleteIdentity(r, "jjid")
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 jjid 和 version")
			return
		}
		if err := s.store.DeletePersonnelHandoverAudited(r.Context(), projectID, handoverID, version, user,
			personnelAuditEvent(r, module, "delete", fmt.Sprintf("删除交接记录 %d", handoverID))); err != nil {
			s.writePersonnelError(w, err, "删除交接记录失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		personnelMethodNotAllowed(w, s, "POST, PUT, DELETE")
	}
}

// apiProjectPersonnelNurseHandoverDetail 处理人员护士交接班详情接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelNurseHandoverDetail(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandoverDetail(w, r, 1, model.PersonnelShiftChangeModule)
}

// apiProjectPersonnelDoctorHandoverDetail 处理人员医生交接班详情接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelDoctorHandoverDetail(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPersonnelHandoverDetail(w, r, 0, model.PersonnelDoctorHandoverModule)
}

// apiProjectPersonnelHandoverDetail 处理人员交接班详情接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelHandoverDetail(w http.ResponseWriter, r *http.Request, jobFlag int, module string) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) || !s.requirePersonnelPermission(w, user, projectID, module, authz.PermQuery) {
		return
	}
	handoverID, err := positivePathID(r.URL.Query().Get("jjid"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "jjid 无效")
		return
	}
	value, err := s.store.GetPersonnelHandover(r.Context(), projectID, handoverID, user)
	if err != nil {
		s.writePersonnelError(w, err, "查询交接详情失败")
		return
	}
	if value.JobFlag != jobFlag {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "交接记录不存在")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"jiaoJieBan": value, "jieBanMxList": value.Details,
	}})
}

// apiProjectPersonnelDoctorSearch 处理人员医生检索接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelDoctorSearch(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodGet) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelDoctorHandoverModule, authz.PermQuery) {
		return
	}
	values, err := s.store.SearchPersonnelDoctors(r.Context(), projectID, user, r.URL.Query().Get("condition"))
	if err != nil {
		s.writePersonnelError(w, err, "查询医生列表失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": values})
}

// apiProjectPersonnelHandoverAffirm 处理人员交接班接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPersonnelHandoverAffirm(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.personnelRequestContext(w, r)
	if !ok || !s.personnelRequireMethod(w, r, http.MethodPost) ||
		!s.requirePersonnelPermission(w, user, projectID, model.PersonnelDoctorHandoverModule, authz.PermUpdate) {
		return
	}
	var input struct {
		JJID    int64 `json:"jjid"`
		Version int64 `json:"version"`
	}
	if err := decodeStrictJSON(r, &input); err != nil || input.JJID <= 0 || input.Version <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "jjid 和 version 无效")
		return
	}
	value, err := s.store.AffirmPersonnelHandoverAudited(r.Context(), projectID, input.JJID, input.Version, user,
		personnelAuditEvent(r, model.PersonnelDoctorHandoverModule, "affirm", fmt.Sprintf("确认接班 %d", input.JJID)))
	if err != nil {
		s.writePersonnelError(w, err, "确认接班失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": value})
}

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

// personnelRequestContext 执行人员请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) personnelRequestContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "人员维护数据存储不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requirePersonnelPermission 校验并取得人员权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requirePersonnelPermission(w http.ResponseWriter, user model.User, projectID int64, module string, permission uint64) bool {
	if authz.HasBusinessPermission(user, projectID, module, permission) {
		return true
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区人员维护资源的操作权限")
	return false
}

// personnelRequireMethod 执行人员，并保持调用方约定的输入、输出和错误边界。
func (s *Server) personnelRequireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	personnelMethodNotAllowed(w, s, method)
	return false
}

// writePersonnelPage 写入人员页面，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writePersonnelPage(w http.ResponseWriter, rows any, total, pageNum, pageSize int, user model.User, projectID int64, module string) {
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"rows": rows, "total": total, "pageNum": pageNum, "pageSize": pageSize,
		"permissions": personnelPermissions(user, projectID, module),
	}})
}

// writePersonnelError 写入人员错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writePersonnelError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, personnelstore.ErrPersonnelInvalid):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "人员维护字段或项目人员引用无效")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他用户修改，请刷新后重试")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "人员维护记录不存在")
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "记录不在当前角色的数据范围内")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}

// personnelPageQuery 执行人员页面查询，并保持调用方约定的输入、输出和错误边界。
func personnelPageQuery(r *http.Request) (model.PersonnelPageQuery, error) {
	pageNum, pageSize, err := equipmentPageQuery(r, 20)
	if err != nil || pageSize > 200 {
		return model.PersonnelPageQuery{}, errors.New("pageNum 或 pageSize 无效")
	}
	return model.PersonnelPageQuery{Condition: strings.TrimSpace(r.URL.Query().Get("condition")), PageNum: pageNum, PageSize: pageSize}, nil
}

// personnelShiftQuery 执行人员班次查询，并保持调用方约定的输入、输出和错误边界。
func personnelShiftQuery(r *http.Request) (model.PersonnelShiftQuery, error) {
	pageNum, pageSize, err := equipmentPageQuery(r, 20)
	if err != nil || pageSize > 200 {
		return model.PersonnelShiftQuery{}, errors.New("pageNum 或 pageSize 无效")
	}
	query := model.PersonnelShiftQuery{Name: strings.TrimSpace(r.URL.Query().Get("banciName")), PageNum: pageNum, PageSize: pageSize}
	if raw := strings.TrimSpace(r.URL.Query().Get("useflag")); raw != "" {
		value, parseErr := strconv.Atoi(raw)
		if parseErr != nil || (value != 0 && value != 1) {
			return model.PersonnelShiftQuery{}, errors.New("useflag 必须是 0 或 1")
		}
		query.UseFlag = &value
	}
	return query, nil
}

// personnelHandoverQuery 执行人员交接班查询，并保持调用方约定的输入、输出和错误边界。
func personnelHandoverQuery(r *http.Request, jobFlag int) (model.PersonnelHandoverQuery, error) {
	pageNum, pageSize, err := equipmentPageQuery(r, 20)
	if err != nil || pageSize > 200 {
		return model.PersonnelHandoverQuery{}, errors.New("pageNum 或 pageSize 无效")
	}
	query := model.PersonnelHandoverQuery{JobFlag: jobFlag, StartDate: r.URL.Query().Get("startDate"), EndDate: r.URL.Query().Get("endDate"), PageNum: pageNum, PageSize: pageSize}
	if (query.StartDate == "") != (query.EndDate == "") || (query.StartDate != "" && (!personnelDateValid(query.StartDate) || !personnelDateValid(query.EndDate) || query.StartDate > query.EndDate)) {
		return model.PersonnelHandoverQuery{}, errors.New("startDate 和 endDate 必须是有效日期范围")
	}
	return query, nil
}

// personnelMorningMeetingQuery 执行人员早会查询，并保持调用方约定的输入、输出和错误边界。
func personnelMorningMeetingQuery(r *http.Request) (model.PersonnelMorningMeetingQuery, error) {
	pageNum, pageSize, err := equipmentPageQuery(r, 20)
	if err != nil || pageSize > 200 {
		return model.PersonnelMorningMeetingQuery{}, errors.New("pageNum 或 pageSize 无效")
	}
	query := model.PersonnelMorningMeetingQuery{BeginDate: strings.TrimSpace(r.URL.Query().Get("beginDate")), PatientName: strings.TrimSpace(r.URL.Query().Get("cstNam")), BedPlace: strings.TrimSpace(r.URL.Query().Get("bedPlace")), PageNum: pageNum, PageSize: pageSize}
	if query.BeginDate != "" && !personnelDateValid(query.BeginDate) {
		return model.PersonnelMorningMeetingQuery{}, errors.New("beginDate 必须是有效日期")
	}
	return query, nil
}

// personnelStaffUpdateInvalid 执行人员更新，并保持调用方约定的输入、输出和错误边界。
func personnelStaffUpdateInvalid(input model.PersonnelStaffUpdateInput) bool {
	return input.StaffID <= 0 || input.Version <= 0 || len(strings.TrimSpace(input.DisplayName)) > 100 ||
		len(input.Sex) > 16 || len(input.Phone) > 32 || len(input.Position) > 100 || len(input.IdentityNo) > 100 ||
		len(input.Hierarchy) > 100 || len(input.Education) > 100 || len(input.WorkHistory) > 10000 ||
		(input.EmploymentDate != "" && !personnelDateValid(input.EmploymentDate)) ||
		(input.EmergencyDate != "" && !personnelDateValid(input.EmergencyDate))
}

// personnelStaffOrderInvalid 执行人员医嘱，并保持调用方约定的输入、输出和错误边界。
func personnelStaffOrderInvalid(input model.PersonnelStaffOrderBatchInput) bool {
	if len(input.Rows) == 0 || len(input.Rows) > 500 {
		return true
	}
	seen := make(map[int64]bool, len(input.Rows))
	for _, row := range input.Rows {
		if row.StaffID <= 0 || row.SortNumber <= 0 || row.Version <= 0 || seen[row.StaffID] {
			return true
		}
		seen[row.StaffID] = true
	}
	return false
}

// personnelShiftInputInvalid 执行人员班次输入，并保持调用方约定的输入、输出和错误边界。
func personnelShiftInputInvalid(input *model.PersonnelShiftInput, updating bool) bool {
	input.BanciName = strings.TrimSpace(input.BanciName)
	input.Foreground = strings.ToUpper(strings.TrimSpace(input.Foreground))
	input.Background = strings.ToUpper(strings.TrimSpace(input.Background))
	if input.Foreground == "" {
		input.Foreground = "#000000"
	}
	if input.Background == "" {
		input.Background = "#FFFFFF"
	}
	if input.FontSize == 0 {
		input.FontSize = 14
	}
	_, startErr := time.Parse("15:04", input.StartTime)
	_, endErr := time.Parse("15:04", input.EndTime)
	return input.BanciName == "" || len(input.BanciName) > 100 || startErr != nil || endErr != nil ||
		input.StartTime == input.EndTime || !personnelColorPattern.MatchString(input.Foreground) ||
		!personnelColorPattern.MatchString(input.Background) || input.FontSize < 8 || input.FontSize > 72 ||
		(input.UseFlag != 0 && input.UseFlag != 1) || (updating && (input.BanciID <= 0 || input.Version <= 0))
}

// personnelScheduleInputInvalid 执行人员输入，并保持调用方约定的输入、输出和错误边界。
func personnelScheduleInputInvalid(input model.PersonnelWeeklyScheduleInput, dates []string) bool {
	if len(input.Rows) == 0 || len(input.Rows) > 1000 {
		return true
	}
	seen := make(map[int64]bool, len(input.Rows))
	for _, row := range input.Rows {
		if row.StaffID <= 0 || seen[row.StaffID] || len(row.Paiban) != len(dates) || len(row.Versions) != len(dates) {
			return true
		}
		seen[row.StaffID] = true
		for _, date := range dates {
			shiftID, shiftExists := row.Paiban[date]
			version, versionExists := row.Versions[date]
			if !shiftExists || !versionExists || version < 0 || (shiftID != nil && *shiftID <= 0) {
				return true
			}
		}
	}
	return false
}

// personnelHandoverInputInvalid 执行人员交接班输入，并保持调用方约定的输入、输出和错误边界。
func personnelHandoverInputInvalid(input model.PersonnelHandoverInput, updating bool) bool {
	if updating && (input.JJID <= 0 || input.Version <= 0) {
		return true
	}
	if input.ShiftID != nil && *input.ShiftID <= 0 || len(input.OutgoingEmployeeNos) > 50 || len(input.SuccessorEmployeeNos) > 50 || len(input.Details) > 500 || len(input.Summary) > 20000 || len(input.Announcements) > 20000 {
		return true
	}
	for _, item := range input.Details {
		if len(item.PatientName) > 150 || len(item.Diagnosis) > 20000 || len(item.BriefHistory) > 20000 || len(item.Recommendation) > 20000 {
			return true
		}
	}
	return false
}

// personnelMorningMeetingInputInvalid 执行人员早会输入，并保持调用方约定的输入、输出和错误边界。
func personnelMorningMeetingInputInvalid(input model.PersonnelMorningMeetingInput) bool {
	if input.ID > 0 {
		return input.Version <= 0 || len(input.SpecialItems) > 20000 || len(input.ConditionChange) > 20000 || len(input.EmergencyMeasures) > 20000 || len(input.NursingContent) > 20000
	}
	return !personnelDateValid(input.MeetingDate) || strings.TrimSpace(input.SourceReference) == "" ||
		len(input.SourceReference) > 128 || strings.TrimSpace(input.PatientName) == "" || len(input.PatientName) > 150 ||
		len(input.VisitCard) > 100 || len(input.BedNumber) > 64 || len(input.BedPlace) > 64
}

// personnelWeekDates 执行人员日期，并保持调用方约定的输入、输出和错误边界。
func personnelWeekDates(values []string) ([]string, error) {
	if len(values) != 7 && len(values) != 14 && (len(values) < 28 || len(values) > 31) {
		return nil, errors.New("weekDate 必须包含连续一周、两周或完整自然月")
	}
	result := make([]string, len(values))
	var previous time.Time
	var first time.Time
	for index, value := range values {
		value = strings.TrimSpace(value)
		parsed, err := time.Parse("2006-01-02", value)
		if err != nil || index > 0 && !parsed.Equal(previous.AddDate(0, 0, 1)) {
			return nil, errors.New("weekDate 必须包含连续一周、两周或完整自然月")
		}
		if index == 0 {
			first = parsed
		}
		result[index], previous = value, parsed
	}
	if len(values) >= 28 && (first.Day() != 1 || !previous.AddDate(0, 0, 1).Equal(time.Date(first.Year(), first.Month()+1, 1, 0, 0, 0, 0, time.UTC))) {
		return nil, errors.New("月排班必须覆盖完整自然月")
	}
	return result, nil
}

// personnelDateValid 执行人员日期，并保持调用方约定的输入、输出和错误边界。
func personnelDateValid(value string) bool {
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

// personnelDeleteIdentity 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelDeleteIdentity(r *http.Request, key string) (int64, int64, error) {
	id, err := positivePathID(r.URL.Query().Get(key))
	if err != nil {
		return 0, 0, err
	}
	version, err := requiredVersion(r)
	return id, version, err
}

// personnelAuditEvent 执行人员审计事件，并保持调用方约定的输入、输出和错误边界。
func personnelAuditEvent(r *http.Request, module, action, detail string) model.PersonnelAuditEvent {
	return model.PersonnelAuditEvent{Module: module, Action: action, Method: r.Method, Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail}
}

// personnelPermissions 执行人员权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func personnelPermissions(user model.User, projectID int64, module string) map[string]bool {
	return map[string]bool{
		"query":  authz.HasBusinessPermission(user, projectID, module, authz.PermQuery),
		"create": authz.HasBusinessPermission(user, projectID, module, authz.PermCreate),
		"update": authz.HasBusinessPermission(user, projectID, module, authz.PermUpdate),
		"delete": authz.HasBusinessPermission(user, projectID, module, authz.PermDelete),
	}
}

// personnelMethodPermission 执行人员权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func personnelMethodPermission(method string) uint64 {
	switch method {
	case http.MethodGet:
		return authz.PermQuery
	case http.MethodPost:
		return authz.PermCreate
	case http.MethodPut:
		return authz.PermUpdate
	case http.MethodDelete:
		return authz.PermDelete
	default:
		return 0
	}
}

// personnelUniqueStrings 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelUniqueStrings(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && len(value) <= 64 && !seen[value] {
			seen[value], result = true, append(result, value)
		}
	}
	return result
}

// personnelMethodNotAllowed 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelMethodNotAllowed(w http.ResponseWriter, s *Server, allow string) {
	w.Header().Set("Allow", allow)
	s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
}
