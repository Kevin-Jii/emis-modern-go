// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：doctor_workstation.go
// 功能说明：负责医生工作站相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

var doctorResourceModules = map[string]map[string]bool{
	model.NurseResourceOrders:  modules(model.DoctorOrderModule, model.DoctorOrderRevocationModule),
	model.NurseResourceCharges: modules(model.DoctorFeeCancellationModule),
}

// apiProjectDoctorWorkstationStatus 处理医生工作站状态接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDoctorWorkstationStatus(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.doctorRequestContext(w, r)
	if !ok {
		return
	}
	if !s.requireDoctorWorkstationQueryPermission(w, user, projectID) {
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": model.DoctorWorkstationReady(projectID),
	})
}

// apiProjectDoctorWorkstationPatients 处理医生工作站患者接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDoctorWorkstationPatients(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.doctorRequestContext(w, r)
	if !ok {
		return
	}
	module, ok := s.requireDoctorModulePermission(w, r, user, projectID, "", authz.PermQuery)
	if !ok {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "医生工作站数据存储不可用")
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
			"permissions": doctorPermissions(user, projectID, module),
		},
	})
}

// apiProjectDoctorWorkstationRecords 处理医生工作站记录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDoctorWorkstationRecords(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.doctorRequestContext(w, r)
	if !ok {
		return
	}
	resource := strings.TrimSpace(chi.URLParam(r, "resource"))
	if resource != model.NurseResourceOrders && resource != model.NurseResourceCharges {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "医生工作站资源不存在")
		return
	}
	recordID, err := optionalPositiveID(chi.URLParam(r, "recordId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "记录 ID 无效")
		return
	}
	action := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "action")))
	if !doctorRecordMethodAllowed(resource, recordID, action, r.Method) {
		w.Header().Set("Allow", doctorRecordAllow(resource, recordID, action))
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	module, ok := s.requireDoctorModulePermission(w, r, user, projectID, resource, nurseMethodPermission(r.Method))
	if !ok || !doctorModuleAllowsOperation(module, resource, action, r.Method) {
		if ok {
			s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "当前医生工作站菜单不允许执行该操作")
		}
		return
	}

	switch {
	case recordID == 0 && r.Method == http.MethodGet:
		s.doctorListRecords(w, r, projectID, user, module, resource)
	case recordID > 0 && action == "" && r.Method == http.MethodGet:
		record, err := s.nurseWorkstationService.Get(r.Context(), projectID, resource, recordID, user)
		if err != nil {
			s.writeNurseWorkstationError(w, err, "查询医生工作站记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": record})
	case resource == model.NurseResourceOrders && recordID == 0 && r.Method == http.MethodPost:
		s.doctorCreateOrder(w, r, projectID, user, module)
	case resource == model.NurseResourceOrders && recordID > 0 && action == "" && r.Method == http.MethodPut:
		s.doctorUpdateOrder(w, r, projectID, recordID, user, module)
	case resource == model.NurseResourceOrders && recordID > 0 && action == "" && r.Method == http.MethodDelete:
		s.doctorDeleteOrder(w, r, projectID, recordID, user, module)
	case recordID > 0 && action != "" && r.Method == http.MethodPatch:
		s.doctorTransitionRecord(w, r, projectID, recordID, user, module, resource, action)
	}
}

// doctorListRecords 执行医生列表记录，并保持调用方约定的输入、输出和错误边界。
func (s *Server) doctorListRecords(w http.ResponseWriter, r *http.Request, projectID int64, user model.User, module, resource string) {
	query, err := nurseRecordQuery(r, resource)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.nurseWorkstationService.List(r.Context(), projectID, user, query)
	if err != nil {
		s.writeNurseWorkstationError(w, err, "查询医生工作站记录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": map[string]any{
			"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize,
			"permissions": doctorPermissions(user, projectID, module),
		},
	})
}

// doctorCreateOrder 执行医生新增医嘱，并保持调用方约定的输入、输出和错误边界。
func (s *Server) doctorCreateOrder(w http.ResponseWriter, r *http.Request, projectID int64, user model.User, module string) {
	if !authz.CanAccessRow(user, projectID, user.DeptID, user.ID) {
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前角色没有可写入的部门或本人数据范围")
		return
	}
	var input model.NurseRecordInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := s.prepareDoctorOrderCreateInput(r.Context(), projectID, user, &input); err != nil {
		s.writeDoctorOrderPreparationError(w, err)
		return
	}
	orderNo, err := newDoctorOrderNumber()
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "生成医嘱编号失败")
		return
	}
	input.BusinessNo = orderNo
	if input.Fields == nil {
		input.Fields = map[string]any{}
	}
	input.Fields["orderNo"] = orderNo
	input.Fields["physicianCode"] = user.EmployeeNo
	input.Fields["physicianName"] = doctorDisplayName(user)
	input.Fields["orderTime"] = valueOr(input.Fields["orderTime"], time.Now().Format("2006-01-02 15:04:05"))
	created, err := s.nurseWorkstationService.Create(r.Context(), projectID, model.NurseResourceOrders, user, input, nurseAuditEvent(r, module, "create", "医生开立医嘱"))
	if err != nil {
		s.writeNurseWorkstationError(w, err, "开立医嘱失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "医嘱开立成功", "data": created})
}

// doctorUpdateOrder 执行医生更新医嘱，并保持调用方约定的输入、输出和错误边界。
func (s *Server) doctorUpdateOrder(w http.ResponseWriter, r *http.Request, projectID, recordID int64, user model.User, module string) {
	current, err := s.nurseWorkstationService.Get(r.Context(), projectID, model.NurseResourceOrders, recordID, user)
	if err != nil {
		s.writeNurseWorkstationError(w, err, "查询医嘱失败")
		return
	}
	if current.State != "PENDING" && current.State != "ACTIVE" {
		s.writeAPIError(w, http.StatusConflict, "INVALID_STATE_TRANSITION", "只有待处理或进行中的医嘱可以修改")
		return
	}
	var input model.NurseRecordInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	input = mergeDoctorOrderInput(current, input, user)
	if err := s.prepareDoctorOrderFields(r.Context(), projectID, user, recordID, current.EmgSeq, input.Fields); err != nil {
		s.writeDoctorOrderPreparationError(w, err)
		return
	}
	updated, err := s.nurseWorkstationService.Update(r.Context(), projectID, model.NurseResourceOrders, recordID, user, input, nurseAuditEvent(r, module, "update", fmt.Sprintf("医生修改医嘱 %d", recordID)))
	if err != nil {
		s.writeNurseWorkstationError(w, err, "修改医嘱失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "医嘱保存成功", "data": updated})
}

// doctorDeleteOrder 执行医生医嘱，并保持调用方约定的输入、输出和错误边界。
func (s *Server) doctorDeleteOrder(w http.ResponseWriter, r *http.Request, projectID, recordID int64, user model.User, module string) {
	current, err := s.nurseWorkstationService.Get(r.Context(), projectID, model.NurseResourceOrders, recordID, user)
	if err != nil {
		s.writeNurseWorkstationError(w, err, "查询医嘱失败")
		return
	}
	if current.State != "PENDING" && current.State != "ACTIVE" {
		s.writeAPIError(w, http.StatusConflict, "INVALID_STATE_TRANSITION", "已执行、停止或撤销的医嘱不能删除")
		return
	}
	version, err := requiredVersion(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 version")
		return
	}
	if err := s.nurseWorkstationService.Delete(r.Context(), projectID, model.NurseResourceOrders, recordID, version, user, nurseAuditEvent(r, module, "delete", fmt.Sprintf("医生删除医嘱 %d", recordID))); err != nil {
		s.writeNurseWorkstationError(w, err, "删除医嘱失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// doctorTransitionRecord 执行医生记录，并保持调用方约定的输入、输出和错误边界。
func (s *Server) doctorTransitionRecord(w http.ResponseWriter, r *http.Request, projectID, recordID int64, user model.User, module, resource, action string) {
	var input model.NurseTransitionInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if input.Fields == nil {
		input.Fields = map[string]any{}
	}
	nowText := time.Now().Format("2006-01-02 15:04:05")
	transitionAction := action
	detail := ""
	switch action {
	case "confirm":
		input.Fields["confirmedAt"] = nowText
		input.Fields["confirmedBy"] = doctorDisplayName(user)
		detail = fmt.Sprintf("医生提交医嘱 %d", recordID)
	case "stop":
		input.Fields["stopTime"] = valueOr(input.Fields["stopTime"], nowText)
		detail = fmt.Sprintf("医生停止医嘱 %d", recordID)
	case "revoke":
		transitionAction = "cancel"
		input.Fields["revokedAt"] = nowText
		input.Fields["revokedBy"] = doctorDisplayName(user)
		detail = fmt.Sprintf("医生撤销医嘱 %d", recordID)
	case "cancel":
		current, err := s.nurseWorkstationService.Get(r.Context(), projectID, resource, recordID, user)
		if err != nil {
			s.writeNurseWorkstationError(w, err, "查询费用失败")
			return
		}
		if doctorNumber(current.Fields["fypb"]) > 0 || doctorNumber(current.Fields["sfbz"]) > 0 {
			s.writeAPIError(w, http.StatusConflict, "CHARGE_NOT_CANCELLABLE", "已发药或已收费的项目不能由医生工作站撤销")
			return
		}
		input.Fields["cancelledAt"] = nowText
		input.Fields["cancelledBy"] = doctorDisplayName(user)
		detail = fmt.Sprintf("医生撤销费用 %d", recordID)
	}
	updated, err := s.nurseWorkstationService.Transition(r.Context(), projectID, resource, recordID, transitionAction, user, input, nurseAuditEvent(r, module, action, detail))
	if err != nil {
		s.writeNurseWorkstationError(w, err, "更新医生工作站记录状态失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": doctorActionSuccess(action), "data": updated})
}

// doctorRequestContext 执行医生请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) doctorRequestContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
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

// requireDoctorWorkstationQueryPermission 校验并取得医生工作站查询权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireDoctorWorkstationQueryPermission(w http.ResponseWriter, user model.User, projectID int64) bool {
	for _, module := range model.DoctorWorkstationPermissionModules {
		if authz.HasBusinessPermission(user, projectID, module, authz.PermQuery) {
			return true
		}
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有医生工作站查询权限")
	return false
}

// requireDoctorModulePermission 校验并取得医生模块权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireDoctorModulePermission(w http.ResponseWriter, r *http.Request, user model.User, projectID int64, resource string, permission uint64) (string, bool) {
	module := authz.NormalizeBusinessCode(r.URL.Query().Get("moduleCode"))
	if module == "" {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "moduleCode 不能为空")
		return "", false
	}
	known := false
	for _, candidate := range model.DoctorWorkstationPermissionModules {
		if candidate == module {
			known = true
			break
		}
	}
	if !known || (resource != "" && !doctorResourceModules[resource][module]) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "moduleCode 与医生工作站资源不匹配")
		return "", false
	}
	if !authz.HasBusinessPermission(user, projectID, module, permission) {
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有当前医生工作站菜单的操作权限")
		return "", false
	}
	return module, true
}

// doctorModuleAllowsOperation 执行医生模块操作，并保持调用方约定的输入、输出和错误边界。
func doctorModuleAllowsOperation(module, resource, action, method string) bool {
	switch module {
	case model.DoctorOrderModule:
		return resource == model.NurseResourceOrders && (action == "" || action == "confirm" || action == "stop")
	case model.DoctorOrderRevocationModule:
		return resource == model.NurseResourceOrders && (method == http.MethodGet || action == "revoke")
	case model.DoctorFeeCancellationModule:
		return resource == model.NurseResourceCharges && (method == http.MethodGet || action == "cancel")
	default:
		return false
	}
}

// doctorRecordMethodAllowed 执行医生记录，并保持调用方约定的输入、输出和错误边界。
func doctorRecordMethodAllowed(resource string, recordID int64, action, method string) bool {
	if action != "" {
		if recordID <= 0 || method != http.MethodPatch {
			return false
		}
		return (resource == model.NurseResourceOrders && (action == "confirm" || action == "stop" || action == "revoke")) ||
			(resource == model.NurseResourceCharges && action == "cancel")
	}
	if recordID > 0 {
		if resource == model.NurseResourceCharges {
			return method == http.MethodGet
		}
		return method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete
	}
	if resource == model.NurseResourceCharges {
		return method == http.MethodGet
	}
	return method == http.MethodGet || method == http.MethodPost
}

// doctorRecordAllow 执行医生记录，并保持调用方约定的输入、输出和错误边界。
func doctorRecordAllow(resource string, recordID int64, action string) string {
	if action != "" {
		return http.MethodPatch
	}
	if resource == model.NurseResourceCharges {
		return http.MethodGet
	}
	if recordID > 0 {
		return "GET, PUT, DELETE"
	}
	return "GET, POST"
}

// doctorPermissions 执行医生权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func doctorPermissions(user model.User, projectID int64, module string) model.DoctorPermissionSet {
	return model.DoctorPermissionSet{
		Query:  authz.HasBusinessPermission(user, projectID, module, authz.PermQuery),
		Create: module == model.DoctorOrderModule && authz.HasBusinessPermission(user, projectID, module, authz.PermCreate),
		Update: authz.HasBusinessPermission(user, projectID, module, authz.PermUpdate),
		Delete: module == model.DoctorOrderModule && authz.HasBusinessPermission(user, projectID, module, authz.PermDelete),
		Export: authz.HasBusinessPermission(user, projectID, module, authz.PermExport),
	}
}

// newDoctorOrderNumber 创建医生医嘱，并保持调用方约定的输入、输出和错误边界。
func newDoctorOrderNumber() (string, error) {
	random := make([]byte, 4)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return "YZ" + time.Now().Format("20060102150405") + strings.ToUpper(hex.EncodeToString(random)), nil
}

// mergeDoctorOrderInput 合并医生医嘱输入，并保持调用方约定的输入、输出和错误边界。
func mergeDoctorOrderInput(current model.NurseRecord, input model.NurseRecordInput, user model.User) model.NurseRecordInput {
	fields := make(map[string]any, len(current.Fields)+len(input.Fields))
	for key, value := range current.Fields {
		fields[key] = value
	}
	for key, value := range input.Fields {
		fields[key] = value
	}
	fields["orderNo"] = current.Fields["orderNo"]
	fields["physicianCode"] = user.EmployeeNo
	fields["physicianName"] = doctorDisplayName(user)
	input.Fields = fields
	input.EmgSeq = current.EmgSeq
	input.PatientID = current.PatientID
	input.VstCad = current.VstCad
	input.PatientName = current.PatientName
	input.BusinessNo = current.BusinessNo
	if strings.TrimSpace(input.OccurredAt) == "" {
		input.OccurredAt = current.OccurredAt
	}
	return input
}

// doctorDisplayName 生成医生，并保持调用方约定的输入、输出和错误边界。
func doctorDisplayName(user model.User) string {
	if strings.TrimSpace(user.RealName) != "" {
		return strings.TrimSpace(user.RealName)
	}
	if strings.TrimSpace(user.NickName) != "" {
		return strings.TrimSpace(user.NickName)
	}
	return strings.TrimSpace(user.Username)
}

// doctorNumber 执行医生，并保持调用方约定的输入、输出和错误边界。
func doctorNumber(value any) float64 {
	switch typed := value.(type) {
	case float64:
		return typed
	case string:
		parsed, _ := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return parsed
	default:
		return 0
	}
}

// valueOr 在值为 nil 或空白文本时返回默认值，否则保留原始类型和值。
func valueOr(value any, fallback string) any {
	if value == nil || strings.TrimSpace(fmt.Sprint(value)) == "" {
		return fallback
	}
	return value
}

// doctorActionSuccess 执行医生操作，并保持调用方约定的输入、输出和错误边界。
func doctorActionSuccess(action string) string {
	switch action {
	case "confirm":
		return "医嘱提交成功"
	case "stop":
		return "医嘱停止成功"
	case "revoke":
		return "医嘱撤销成功"
	case "cancel":
		return "费用撤销成功"
	default:
		return "操作成功"
	}
}
