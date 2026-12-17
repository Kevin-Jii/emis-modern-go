// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：personnel_maintenance.go
// 功能说明：负责人员维护相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package personnelapi

import (
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"regexp"
	"strings"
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
