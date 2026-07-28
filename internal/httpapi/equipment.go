// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：equipment.go
// 功能说明：负责设备相关的路由注册、请求校验、权限检查和响应输出。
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
	"emis-unified-go/internal/equipment"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

const (
	equipmentInventoryModule = "BASIC_DEVICE"
	equipmentLeaseModule     = "PRE_TRIAGE_LEASE"
)

// apiProjectEquipmentDevices 处理设备接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEquipmentDevices(w http.ResponseWriter, r *http.Request) {
	projectID, deviceID, user, ok := s.equipmentRequestContext(w, r, "deviceId")
	if !ok {
		return
	}
	if !equipmentDevicePathAllowsMethod(deviceID, r.Method) {
		equipmentMethodNotAllowed(w, s, deviceID > 0, "GET, POST", "PUT, DELETE")
		return
	}
	if !s.requireEquipmentDevicePermission(w, user, projectID, r.Method) {
		return
	}

	switch {
	case deviceID == 0 && r.Method == http.MethodGet:
		query, err := equipmentDeviceQuery(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		page, err := s.equipmentService.ListDevices(r.Context(), projectID, user, query)
		if err != nil {
			s.writeEquipmentError(w, err, "查询设备列表失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
	case deviceID == 0 && r.Method == http.MethodPost:
		if !authz.CanAccessRow(user, projectID, user.DeptID, user.ID) {
			s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前角色没有可写入的部门或本人数据范围")
			return
		}
		var input equipment.DeviceInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		created, err := s.equipmentService.CreateDevice(r.Context(), projectID, user, input, equipmentAuditEvent(r, "EQUIPMENT_DEVICES", "create", "创建设备"))
		if err != nil {
			s.writeEquipmentError(w, err, "创建设备失败")
			return
		}
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
	case deviceID > 0 && r.Method == http.MethodPut:
		var input equipment.DeviceInput
		if err := decodeStrictJSON(r, &input); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		updated, err := s.equipmentService.UpdateDevice(r.Context(), projectID, deviceID, user, input, equipmentAuditEvent(r, "EQUIPMENT_DEVICES", "update", fmt.Sprintf("更新设备 %d", deviceID)))
		if err != nil {
			s.writeEquipmentError(w, err, "更新设备失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
	case deviceID > 0 && r.Method == http.MethodDelete:
		version, err := requiredVersion(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 version")
			return
		}
		if err := s.equipmentService.DeleteDevice(r.Context(), projectID, deviceID, version, user, equipmentAuditEvent(r, "EQUIPMENT_DEVICES", "delete", fmt.Sprintf("删除设备 %d", deviceID))); err != nil {
			s.writeEquipmentError(w, err, "删除设备失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// apiProjectEquipmentDeviceLoans 处理设备借用接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEquipmentDeviceLoans(w http.ResponseWriter, r *http.Request) {
	projectID, deviceID, user, ok := s.equipmentRequestContext(w, r, "deviceId")
	if !ok {
		return
	}
	if deviceID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "设备 ID 无效")
		return
	}
	if r.Method != http.MethodPost {
		equipmentMethodNotAllowed(w, s, false, "POST", "")
		return
	}
	if !s.requireEquipmentPermission(w, user, projectID, equipmentLeaseModule, authz.PermCreate) {
		return
	}
	if !authz.CanAccessRow(user, projectID, user.DeptID, user.ID) {
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前角色没有可写入的部门或本人数据范围")
		return
	}
	var input equipment.LoanInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.equipmentService.CreateLoan(r.Context(), projectID, deviceID, user, input, equipmentAuditEvent(r, "EQUIPMENT_LOANS", "create", fmt.Sprintf("借出设备 %d", deviceID)))
	if err != nil {
		s.writeEquipmentError(w, err, "借出设备失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
}

// apiProjectEquipmentLoanReturn 处理设备借用接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEquipmentLoanReturn(w http.ResponseWriter, r *http.Request) {
	projectID, deviceID, user, ok := s.equipmentRequestContext(w, r, "deviceId")
	if !ok {
		return
	}
	loanID, err := positivePathID(chi.URLParam(r, "loanId"))
	if deviceID <= 0 || err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "设备或租借记录 ID 无效")
		return
	}
	if r.Method != http.MethodPatch {
		equipmentMethodNotAllowed(w, s, false, "PATCH", "")
		return
	}
	if !s.requireEquipmentPermission(w, user, projectID, equipmentLeaseModule, authz.PermUpdate) {
		return
	}
	var input equipment.LoanReturnInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	returned, err := s.equipmentService.ReturnLoan(r.Context(), projectID, deviceID, loanID, user, input, equipmentAuditEvent(r, "EQUIPMENT_LOANS", "return", fmt.Sprintf("归还设备 %d 的租借记录 %d", deviceID, loanID)))
	if err != nil {
		s.writeEquipmentError(w, err, "归还设备失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": returned})
}

// apiProjectEquipmentLoans 处理设备借用接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEquipmentLoans(w http.ResponseWriter, r *http.Request) {
	projectID, _, user, ok := s.equipmentRequestContext(w, r, "")
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		equipmentMethodNotAllowed(w, s, false, "GET", "")
		return
	}
	if !s.requireEquipmentPermission(w, user, projectID, equipmentLeaseModule, authz.PermQuery) {
		return
	}
	query, err := equipmentLoanQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.equipmentService.ListLoans(r.Context(), projectID, user, query)
	if err != nil {
		s.writeEquipmentError(w, err, "查询设备租借记录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
}

// apiProjectEquipmentDeviceRepairs 处理设备维修接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEquipmentDeviceRepairs(w http.ResponseWriter, r *http.Request) {
	projectID, deviceID, user, ok := s.equipmentRequestContext(w, r, "deviceId")
	if !ok {
		return
	}
	if deviceID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "设备 ID 无效")
		return
	}
	if r.Method != http.MethodPost {
		equipmentMethodNotAllowed(w, s, false, "POST", "")
		return
	}
	if !s.requireEquipmentPermission(w, user, projectID, equipmentLeaseModule, authz.PermCreate) {
		return
	}
	if !authz.CanAccessRow(user, projectID, user.DeptID, user.ID) {
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前角色没有可写入的部门或本人数据范围")
		return
	}
	var input equipment.RepairInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.equipmentService.CreateRepair(r.Context(), projectID, deviceID, user, input, equipmentAuditEvent(r, "EQUIPMENT_REPAIRS", "create", fmt.Sprintf("送修设备 %d", deviceID)))
	if err != nil {
		s.writeEquipmentError(w, err, "送修设备失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
}

// apiProjectEquipmentRepairComplete 处理设备维修接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEquipmentRepairComplete(w http.ResponseWriter, r *http.Request) {
	projectID, deviceID, user, ok := s.equipmentRequestContext(w, r, "deviceId")
	if !ok {
		return
	}
	repairID, err := positivePathID(chi.URLParam(r, "repairId"))
	if deviceID <= 0 || err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "设备或维修记录 ID 无效")
		return
	}
	if r.Method != http.MethodPatch {
		equipmentMethodNotAllowed(w, s, false, "PATCH", "")
		return
	}
	if !s.requireEquipmentPermission(w, user, projectID, equipmentLeaseModule, authz.PermUpdate) {
		return
	}
	var input equipment.RepairCompleteInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	completed, err := s.equipmentService.CompleteRepair(r.Context(), projectID, deviceID, repairID, user, input, equipmentAuditEvent(r, "EQUIPMENT_REPAIRS", "complete", fmt.Sprintf("完成设备 %d 的维修记录 %d", deviceID, repairID)))
	if err != nil {
		s.writeEquipmentError(w, err, "完成设备维修失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": completed})
}

// apiProjectEquipmentRepairs 处理设备维修接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEquipmentRepairs(w http.ResponseWriter, r *http.Request) {
	projectID, _, user, ok := s.equipmentRequestContext(w, r, "")
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		equipmentMethodNotAllowed(w, s, false, "GET", "")
		return
	}
	if !s.requireEquipmentPermission(w, user, projectID, equipmentLeaseModule, authz.PermQuery) {
		return
	}
	query, err := equipmentRepairQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.equipmentService.ListRepairs(r.Context(), projectID, user, query)
	if err != nil {
		s.writeEquipmentError(w, err, "查询设备维修记录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
}

// apiProjectEquipmentBorrowerLookup 处理设备借用人接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectEquipmentBorrowerLookup(w http.ResponseWriter, r *http.Request) {
	projectID, _, user, ok := s.equipmentRequestContext(w, r, "")
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		equipmentMethodNotAllowed(w, s, false, "GET", "")
		return
	}
	if !s.requireEquipmentPermission(w, user, projectID, equipmentLeaseModule, authz.PermQuery) {
		return
	}
	borrower, err := s.equipmentService.LookupBorrower(r.Context(), user, r.URL.Query().Get("visitCard"), equipmentAuditEvent(r, "EQUIPMENT_BORROWER_LOOKUP", "query", "通过 MPI 查询设备租借人"))
	if err != nil {
		var externalError *integration.Error
		if errors.As(err, &externalError) {
			s.writeExternalError(w, err)
			return
		}
		s.writeEquipmentError(w, err, "查询设备租借人失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": borrower})
}

// equipmentRequestContext 执行设备请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) equipmentRequestContext(w http.ResponseWriter, r *http.Request, idParam string) (int64, int64, model.User, bool) {
	projectID, err := positivePathID(chi.URLParam(r, "projectId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, 0, model.User{}, false
	}
	var resourceID int64
	if idParam != "" && chi.URLParam(r, idParam) != "" {
		resourceID, err = positivePathID(chi.URLParam(r, idParam))
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "资源 ID 无效")
			return 0, 0, model.User{}, false
		}
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, 0, model.User{}, false
	}
	return projectID, resourceID, user, true
}

// requireEquipmentDevicePermission 校验并取得设备权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireEquipmentDevicePermission(w http.ResponseWriter, user model.User, projectID int64, method string) bool {
	bit := equipmentMethodPermission(method)
	if method == http.MethodGet {
		if authz.HasBusinessPermission(user, projectID, equipmentInventoryModule, bit) || authz.HasBusinessPermission(user, projectID, equipmentLeaseModule, bit) {
			return true
		}
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区设备列表权限")
		return false
	}
	return s.requireEquipmentPermission(w, user, projectID, equipmentInventoryModule, bit)
}

// requireEquipmentPermission 校验并取得设备权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireEquipmentPermission(w http.ResponseWriter, user model.User, projectID int64, module string, bit uint64) bool {
	if bit != 0 && authz.HasBusinessPermission(user, projectID, module, bit) {
		return true
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区设备资源的操作权限")
	return false
}

// equipmentMethodPermission 执行设备权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func equipmentMethodPermission(method string) uint64 {
	switch method {
	case http.MethodGet:
		return authz.PermQuery
	case http.MethodPost:
		return authz.PermCreate
	case http.MethodPut, http.MethodPatch:
		return authz.PermUpdate
	case http.MethodDelete:
		return authz.PermDelete
	default:
		return 0
	}
}

// equipmentDevicePathAllowsMethod 执行设备，并保持调用方约定的输入、输出和错误边界。
func equipmentDevicePathAllowsMethod(deviceID int64, method string) bool {
	if deviceID > 0 {
		return method == http.MethodPut || method == http.MethodDelete
	}
	return method == http.MethodGet || method == http.MethodPost
}

// equipmentMethodNotAllowed 执行设备，并保持调用方约定的输入、输出和错误边界。
func equipmentMethodNotAllowed(w http.ResponseWriter, s *Server, detail bool, collectionAllow, detailAllow string) {
	allow := collectionAllow
	if detail {
		allow = detailAllow
	}
	if allow != "" {
		w.Header().Set("Allow", allow)
	}
	s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
}

// equipmentDeviceQuery 执行设备查询，并保持调用方约定的输入、输出和错误边界。
func equipmentDeviceQuery(r *http.Request) (equipment.DeviceQuery, error) {
	pageNum, pageSize, err := equipmentPageQuery(r, 20)
	if err != nil {
		return equipment.DeviceQuery{}, err
	}
	return equipment.DeviceQuery{
		DeviceTypeCode: r.URL.Query().Get("deviceTypeCode"),
		DeviceState:    r.URL.Query().Get("deviceState"),
		PageNum:        pageNum,
		PageSize:       pageSize,
	}, nil
}

// equipmentLoanQuery 执行设备借用查询，并保持调用方约定的输入、输出和错误边界。
func equipmentLoanQuery(r *http.Request) (equipment.LoanQuery, error) {
	pageNum, pageSize, err := equipmentPageQuery(r, 20)
	if err != nil {
		return equipment.LoanQuery{}, err
	}
	return equipment.LoanQuery{
		StartDate:      r.URL.Query().Get("startDate"),
		EndDate:        r.URL.Query().Get("endDate"),
		LoanState:      r.URL.Query().Get("loanState"),
		DeviceTypeCode: r.URL.Query().Get("deviceTypeCode"),
		PageNum:        pageNum,
		PageSize:       pageSize,
	}, nil
}

// equipmentRepairQuery 执行设备维修查询，并保持调用方约定的输入、输出和错误边界。
func equipmentRepairQuery(r *http.Request) (equipment.RepairQuery, error) {
	pageNum, pageSize, err := equipmentPageQuery(r, 20)
	if err != nil {
		return equipment.RepairQuery{}, err
	}
	return equipment.RepairQuery{
		DeviceTypeCode: r.URL.Query().Get("deviceTypeCode"),
		RepairState:    r.URL.Query().Get("repairState"),
		PageNum:        pageNum,
		PageSize:       pageSize,
	}, nil
}

// equipmentPageQuery 执行设备页面查询，并保持调用方约定的输入、输出和错误边界。
func equipmentPageQuery(r *http.Request, defaultSize int) (int, int, error) {
	pageNum, err := positiveIntWithDefault(r.URL.Query().Get("pageNum"), 1)
	if err != nil {
		return 0, 0, fmt.Errorf("pageNum 无效")
	}
	pageSize, err := positiveIntWithDefault(r.URL.Query().Get("pageSize"), defaultSize)
	if err != nil {
		return 0, 0, fmt.Errorf("pageSize 无效")
	}
	return pageNum, pageSize, nil
}

// positivePathID 执行标识，并保持调用方约定的输入、输出和错误边界。
func positivePathID(raw string) (int64, error) {
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive ID")
	}
	return value, nil
}

// requiredVersion 执行版本，并保持调用方约定的输入、输出和错误边界。
func requiredVersion(r *http.Request) (int64, error) {
	return positivePathID(r.URL.Query().Get("version"))
}

// equipmentAuditEvent 执行设备审计事件，并保持调用方约定的输入、输出和错误边界。
func equipmentAuditEvent(r *http.Request, module, action, detail string) equipment.AuditEvent {
	return equipment.AuditEvent{Module: module, Action: action, Method: r.Method, Path: r.URL.Path, Detail: detail, IP: r.RemoteAddr}
}

// writeEquipmentError 写入设备错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeEquipmentError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, equipment.ErrInvalidDevice), errors.Is(err, equipment.ErrInvalidLoan), errors.Is(err, equipment.ErrInvalidRepair):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "设备字段、筛选条件或 version 无效")
	case errors.Is(err, equipment.ErrDeviceUnavailable):
		s.writeAPIError(w, http.StatusConflict, "EQUIPMENT_STATE_CONFLICT", "设备当前状态不允许该操作，请刷新后重试")
	case errors.Is(err, store.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "设备或业务记录已被其他用户修改，请刷新后重试")
	case errors.Is(err, store.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "设备或业务记录不存在")
	case errors.Is(err, store.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "设备或业务记录不在当前数据权限范围内")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
