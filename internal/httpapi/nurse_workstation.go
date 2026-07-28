// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：nurse_workstation.go
// 功能说明：负责护士工作站相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nurseworkstation"
)

var nurseResourceModules = map[string]map[string]bool{
	model.NurseResourceOrders:         modules("NURSE_ORDER_EXECUTION", "NURSE_ORDER_SPLIT", "NURSE_LONG_TERM_ORDER"),
	model.NurseResourceExecutions:     modules("NURSE_ORDER_RECORD", "NURSE_ORDER_EXECUTION"),
	model.NurseResourceCharges:        modules("NURSE_FEE_CANCELLATION", "NURSE_BILLING_CHECK", "NURSE_COST_ENTRY", "NURSE_EXPENSE_INQUIRY"),
	model.NurseResourceShifts:         modules("NURSE_SHIFT_CHANGE"),
	model.NurseResourceShiftTemplates: modules("NURSE_SHIFT_CHANGE"),
	model.NurseResourceInspections:    modules("NURSE_INSPECTION_INQUIRY"),
	model.NurseResourceConsultations:  modules("NURSE_STATISTICS", "NURSE_CONSULTATION"),
	model.NurseResourceHandovers:      modules("NURSE_DRUG_HANDOVER", "NURSE_HANDOVER_STATISTICS"),
	model.NurseResourceDocuments:      modules("NURSE_DOCUMENT_PRINT"),
	model.NurseResourceAdviceGroups:   modules("NURSE_INFUSION_FORMULA"),
}

// apiProjectNurseWorkstationStatus 处理护士工作站状态接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNurseWorkstationStatus(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.nurseRequestContext(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireNurseWorkstationQueryPermission(w, user, projectID) {
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": model.NurseWorkstationReady(projectID),
	})
}

// apiProjectNurseWorkstationPatients 处理护士工作站患者接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNurseWorkstationPatients(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.nurseRequestContext(w, r)
	if !ok {
		return
	}
	module, ok := s.requireNurseModulePermission(w, r, user, projectID, "", authz.PermQuery)
	if !ok {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "护士工作站数据存储不可用")
		return
	}
	query := patientQueryFromValues(r.URL.Query())
	query.UsingBed = "true"
	page, err := s.store.ListPatients(r.Context(), projectID, user, query)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询在床患者失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": map[string]any{
			"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize,
			"permissions": nursePermissions(user, projectID, module),
		},
	})
}

// apiProjectNurseWorkstationDepartmentStatistics 处理护士工作站部门统计接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNurseWorkstationDepartmentStatistics(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.nurseRequestContext(w, r)
	if !ok {
		return
	}
	if authz.NormalizeBusinessCode(r.URL.Query().Get("moduleCode")) != "NURSE_DEPARTMENT_STATISTICS" {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "科室统计必须使用 NURSE_DEPARTMENT_STATISTICS 模块")
		return
	}
	module, ok := s.requireNurseModulePermission(w, r, user, projectID, "", authz.PermQuery)
	if !ok {
		return
	}
	rows, err := s.nurseWorkstationService.DepartmentStatistics(r.Context(), projectID, user, r.URL.Query().Get("startDate"), r.URL.Query().Get("endDate"))
	if err != nil {
		s.writeNurseWorkstationError(w, err, "查询科室统计失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": map[string]any{
			"rows": rows, "total": len(rows), "pageNum": 1, "pageSize": len(rows),
			"permissions": nursePermissions(user, projectID, module),
		},
	})
}

// apiProjectNurseWorkstationRecords 处理护士工作站记录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNurseWorkstationRecords(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.nurseRequestContext(w, r)
	if !ok {
		return
	}
	resource := strings.TrimSpace(chi.URLParam(r, "resource"))
	if !nurseworkstation.ValidResource(resource) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "护士工作站资源不存在")
		return
	}
	recordID, err := optionalPositiveID(chi.URLParam(r, "recordId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "记录 ID 无效")
		return
	}
	action := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "action")))
	if action == "stop" {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "停止医嘱必须使用医生工作站权限接口")
		return
	}
	if !nurseRecordMethodAllowed(recordID, action, r.Method) {
		w.Header().Set("Allow", nurseRecordAllow(recordID, action))
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	permission := nurseMethodPermission(r.Method)
	module, ok := s.requireNurseModulePermission(w, r, user, projectID, resource, permission)
	if !ok {
		return
	}

	switch {
	case recordID == 0 && r.Method == http.MethodGet:
		query, err := nurseRecordQuery(r, resource)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		page, err := s.nurseWorkstationService.List(r.Context(), projectID, user, query)
		if err != nil {
			s.writeNurseWorkstationError(w, err, "查询护士工作站记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{
			"code": 200, "message": "success", "data": map[string]any{
				"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize,
				"permissions": nursePermissions(user, projectID, module),
			},
		})
	case recordID > 0 && action == "" && r.Method == http.MethodGet:
		record, err := s.nurseWorkstationService.Get(r.Context(), projectID, resource, recordID, user)
		if err != nil {
			s.writeNurseWorkstationError(w, err, "查询护士工作站记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": record})
	case recordID == 0 && r.Method == http.MethodPost:
		if !authz.CanAccessRow(user, projectID, user.DeptID, user.ID) {
			s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前角色没有可写入的部门或本人数据范围")
			return
		}
		var input model.NurseRecordInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		created, err := s.nurseWorkstationService.Create(r.Context(), projectID, resource, user, input, nurseAuditEvent(r, module, "create", "创建护士工作站记录"))
		if err != nil {
			s.writeNurseWorkstationError(w, err, "创建护士工作站记录失败")
			return
		}
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
	case recordID > 0 && action == "" && r.Method == http.MethodPut:
		var input model.NurseRecordInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		updated, err := s.nurseWorkstationService.Update(r.Context(), projectID, resource, recordID, user, input, nurseAuditEvent(r, module, "update", fmt.Sprintf("更新护士工作站记录 %d", recordID)))
		if err != nil {
			s.writeNurseWorkstationError(w, err, "更新护士工作站记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
	case recordID > 0 && action == "" && r.Method == http.MethodDelete:
		version, err := requiredVersion(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 version")
			return
		}
		if err := s.nurseWorkstationService.Delete(r.Context(), projectID, resource, recordID, version, user, nurseAuditEvent(r, module, "delete", fmt.Sprintf("删除护士工作站记录 %d", recordID))); err != nil {
			s.writeNurseWorkstationError(w, err, "删除护士工作站记录失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case recordID > 0 && action != "" && r.Method == http.MethodPatch:
		var input model.NurseTransitionInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		updated, err := s.nurseWorkstationService.Transition(r.Context(), projectID, resource, recordID, action, user, input, nurseAuditEvent(r, module, action, fmt.Sprintf("护士工作站记录 %d 执行 %s", recordID, action)))
		if err != nil {
			s.writeNurseWorkstationError(w, err, "更新护士工作站记录状态失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
	}
}

// nurseRequestContext 执行护士请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) nurseRequestContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requireNurseWorkstationQueryPermission 校验并取得护士工作站查询权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireNurseWorkstationQueryPermission(w http.ResponseWriter, user model.User, projectID int64) bool {
	for _, module := range model.NurseWorkstationPermissionModules {
		if authz.HasBusinessPermission(user, projectID, module, authz.PermQuery) {
			return true
		}
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有护士工作站查询权限")
	return false
}

// requireNurseModulePermission 校验并取得护士模块权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireNurseModulePermission(w http.ResponseWriter, r *http.Request, user model.User, projectID int64, resource string, permission uint64) (string, bool) {
	module := authz.NormalizeBusinessCode(r.URL.Query().Get("moduleCode"))
	if module == "" {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "moduleCode 不能为空")
		return "", false
	}
	known := false
	for _, candidate := range model.NurseWorkstationPermissionModules {
		if candidate == module {
			known = true
			break
		}
	}
	if !known || (resource != "" && !nurseResourceModules[resource][module]) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "moduleCode 与护士工作站资源不匹配")
		return "", false
	}
	if !authz.HasBusinessPermission(user, projectID, module, permission) {
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有当前护士工作站菜单的操作权限")
		return "", false
	}
	return module, true
}

// nurseRecordQuery 执行护士记录查询，并保持调用方约定的输入、输出和错误边界。
func nurseRecordQuery(r *http.Request, resource string) (model.NurseRecordQuery, error) {
	values := r.URL.Query()
	query := model.NurseRecordQuery{
		Resource: resource, Condition: values.Get("condition"), VstCad: values.Get("vstCad"),
		PatientName: values.Get("patientName"), BusinessNo: values.Get("businessNo"),
		StartDate: values.Get("startDate"), EndDate: values.Get("endDate"), State: values.Get("state"),
	}
	var err error
	if value := values.Get("emgSeq"); value != "" {
		query.EmgSeq, err = strconv.ParseInt(value, 10, 64)
		if err != nil || query.EmgSeq <= 0 {
			return model.NurseRecordQuery{}, errors.New("emgSeq 无效")
		}
	}
	query.PageNum, err = optionalPositiveQuery(values.Get("pageNum"), 1)
	if err != nil {
		return model.NurseRecordQuery{}, errors.New("pageNum 无效")
	}
	query.PageSize, err = optionalPositiveQuery(values.Get("pageSize"), 20)
	if err != nil || query.PageSize > 100 {
		return model.NurseRecordQuery{}, errors.New("pageSize 必须在 1 至 100 之间")
	}
	return query, nil
}

// nursePermissions 执行护士权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func nursePermissions(user model.User, projectID int64, module string) model.NursePermissionSet {
	return model.NursePermissionSet{
		Query:  authz.HasBusinessPermission(user, projectID, module, authz.PermQuery),
		Create: authz.HasBusinessPermission(user, projectID, module, authz.PermCreate),
		Update: authz.HasBusinessPermission(user, projectID, module, authz.PermUpdate),
		Delete: authz.HasBusinessPermission(user, projectID, module, authz.PermDelete),
		Export: authz.HasBusinessPermission(user, projectID, module, authz.PermExport),
	}
}

// nurseMethodPermission 执行护士权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func nurseMethodPermission(method string) uint64 {
	switch method {
	case http.MethodPost:
		return authz.PermCreate
	case http.MethodPut, http.MethodPatch:
		return authz.PermUpdate
	case http.MethodDelete:
		return authz.PermDelete
	default:
		return authz.PermQuery
	}
}

// nurseRecordMethodAllowed 执行护士记录，并保持调用方约定的输入、输出和错误边界。
func nurseRecordMethodAllowed(recordID int64, action, method string) bool {
	if action != "" {
		return recordID > 0 && method == http.MethodPatch
	}
	if recordID > 0 {
		return method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete
	}
	return method == http.MethodGet || method == http.MethodPost
}

// nurseRecordAllow 执行护士记录，并保持调用方约定的输入、输出和错误边界。
func nurseRecordAllow(recordID int64, action string) string {
	if action != "" {
		return http.MethodPatch
	}
	if recordID > 0 {
		return "GET, PUT, DELETE"
	}
	return "GET, POST"
}

// optionalPositiveID 执行标识，并保持调用方约定的输入、输出和错误边界。
func optionalPositiveID(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid id")
	}
	return parsed, nil
}

// optionalPositiveQuery 执行查询，并保持调用方约定的输入、输出和错误边界。
func optionalPositiveQuery(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return parsed, nil
}

// nurseAuditEvent 执行护士审计事件，并保持调用方约定的输入、输出和错误边界。
func nurseAuditEvent(r *http.Request, module, action, detail string) nurseworkstation.AuditEvent {
	return nurseworkstation.AuditEvent{Module: module, Action: action, Method: r.Method, Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail}
}

// writeNurseWorkstationError 写入护士工作站错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeNurseWorkstationError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, nurseworkstation.ErrInvalid):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, nurseworkstation.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他用户修改，请刷新后重试")
	case errors.Is(err, nurseworkstation.ErrTransition):
		s.writeAPIError(w, http.StatusConflict, "INVALID_STATE_TRANSITION", "当前记录状态不允许执行该操作")
	case errors.Is(err, nurseworkstation.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "记录不存在或不在当前数据权限范围内")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}

// modules 执行模块，并保持调用方约定的输入、输出和错误边界。
func modules(values ...string) map[string]bool {
	result := make(map[string]bool, len(values))
	for _, value := range values {
		result[value] = true
	}
	return result
}
