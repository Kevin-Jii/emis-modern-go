// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：nursing_management.go
// 功能说明：负责护理管理相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package nursingapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nursingstore"
)

type nursingManagementResource struct {
	Name       string
	Kind       model.NursingManagementRecordKind
	ModuleCode string
}

var (
	nursingConditionResource = nursingManagementResource{
		Name: "condition-records", Kind: model.NursingKindCondition, ModuleCode: model.NursingConditionPermissionModule,
	}
	nursingHandoverResource = nursingManagementResource{
		Name: "handover-records", Kind: model.NursingKindHandover, ModuleCode: model.NursingHandoverPermissionModule,
	}
	nursingDrugResource = nursingManagementResource{
		Name: "drug-registrations", Kind: model.NursingKindDrugRegistration, ModuleCode: model.NursingDrugRegistrationPermissionModule,
	}
	nursingSystemAssessmentResource = nursingManagementResource{
		Name: "system-assessments", Kind: model.NursingKindSystemAssessment, ModuleCode: model.NursingSystemAssessmentPermissionModule,
	}
	nursingAdmissionAssessmentResource = nursingManagementResource{
		Name: "admission-assessments", Kind: model.NursingKindAdmissionAssessment, ModuleCode: model.NursingSheetAssessmentPermissionModule,
	}
)

// registerNursingManagementRoutes 注册护理管理相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerNursingManagementRoutes(project chi.Router) {
	// GET /nursing-management/admission-assessment：查询护理入院评估。
	project.Get("/nursing-management/admission-assessment", s.apiProjectNursingAdmissionAssessment)
	// GET /nursing-management/admission-assessments：查询护理管理入院评估。
	project.Get("/nursing-management/admission-assessments", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementList(w, r, nursingAdmissionAssessmentResource)
	})
	// POST /nursing-management/admission-assessments：创建护理入院评估。
	project.Post("/nursing-management/admission-assessments", s.apiProjectNursingAdmissionAssessmentCreate)
	// PUT /nursing-management/admission-assessments/{recordId}：更新护理管理入院评估。
	project.Put("/nursing-management/admission-assessments/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementUpdate(w, r, nursingAdmissionAssessmentResource)
	})
	// DELETE /nursing-management/admission-assessments/{recordId}：删除护理管理入院评估记录标识。
	project.Delete("/nursing-management/admission-assessments/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementDelete(w, r, nursingAdmissionAssessmentResource)
	})
	// GET /nursing-management/system-assessments：查询护理管理系统评估。
	project.Get("/nursing-management/system-assessments", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementList(w, r, nursingSystemAssessmentResource)
	})
	// POST /nursing-management/system-assessments：创建护理管理系统评估。
	project.Post("/nursing-management/system-assessments", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementCreate(w, r, nursingSystemAssessmentResource)
	})
	// PUT /nursing-management/system-assessments/{recordId}：更新护理管理系统评估。
	project.Put("/nursing-management/system-assessments/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementUpdate(w, r, nursingSystemAssessmentResource)
	})
	// DELETE /nursing-management/system-assessments/{recordId}：删除护理管理系统评估记录标识。
	project.Delete("/nursing-management/system-assessments/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementDelete(w, r, nursingSystemAssessmentResource)
	})
	// GET /nursing-management/condition-records：查询护理管理记录。
	project.Get("/nursing-management/condition-records", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementList(w, r, nursingConditionResource)
	})
	// POST /nursing-management/condition-records：创建护理管理病情记录。
	project.Post("/nursing-management/condition-records", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementCreate(w, r, nursingConditionResource)
	})
	// PUT /nursing-management/condition-records/{recordId}：更新护理管理病情记录。
	project.Put("/nursing-management/condition-records/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementUpdate(w, r, nursingConditionResource)
	})
	// DELETE /nursing-management/condition-records/{recordId}：删除护理管理记录标识。
	project.Delete("/nursing-management/condition-records/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementDelete(w, r, nursingConditionResource)
	})
	// GET /nursing-management/handover-records：查询护理管理交接班记录。
	project.Get("/nursing-management/handover-records", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementList(w, r, nursingHandoverResource)
	})
	// POST /nursing-management/handover-records：创建护理管理交接班记录。
	project.Post("/nursing-management/handover-records", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementCreate(w, r, nursingHandoverResource)
	})
	// PUT /nursing-management/handover-records/{recordId}：更新护理管理交接班记录。
	project.Put("/nursing-management/handover-records/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementUpdate(w, r, nursingHandoverResource)
	})
	// DELETE /nursing-management/handover-records/{recordId}：删除护理管理交接班记录标识。
	project.Delete("/nursing-management/handover-records/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementDelete(w, r, nursingHandoverResource)
	})
	// GET /nursing-management/drug-registrations：查询护理管理用药登记。
	project.Get("/nursing-management/drug-registrations", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementList(w, r, nursingDrugResource)
	})
	// POST /nursing-management/drug-registrations：创建护理管理用药登记。
	project.Post("/nursing-management/drug-registrations", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementCreate(w, r, nursingDrugResource)
	})
	// PUT /nursing-management/drug-registrations/{recordId}：更新护理管理用药登记。
	project.Put("/nursing-management/drug-registrations/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementUpdate(w, r, nursingDrugResource)
	})
	// DELETE /nursing-management/drug-registrations/{recordId}：删除护理管理用药登记记录标识。
	project.Delete("/nursing-management/drug-registrations/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementDelete(w, r, nursingDrugResource)
	})
	// GET /nursing-management/external-forms：查询护理外部系统表单。
	project.Get("/nursing-management/external-forms", s.apiProjectNursingExternalForms)
}

// apiProjectNursingAdmissionAssessment 处理护理入院评估接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNursingAdmissionAssessment(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.nursingManagementRequestContext(w, r)
	if !ok {
		return
	}
	if !s.requireNursingManagementPermission(w, user, projectID, model.NursingSheetAssessmentPermissionModule, authz.PermQuery) {
		return
	}
	emgSeq, err := requiredNursingEmgSeq(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "护理管理数据存储不可用")
		return
	}
	record, err := s.store.GetNursingAdmissionAssessment(r.Context(), projectID, user, emgSeq)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询入院护理评估失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": record})
}

// apiProjectNursingAdmissionAssessmentCreate 处理护理入院评估接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNursingAdmissionAssessmentCreate(w http.ResponseWriter, r *http.Request) {
	s.apiProjectNursingManagementCreate(w, r, nursingAdmissionAssessmentResource)
}

// apiProjectNursingManagementCreate 处理护理管理记录创建，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNursingManagementCreate(w http.ResponseWriter, r *http.Request, resource nursingManagementResource) {
	projectID, user, ok := s.nursingManagementRequestContext(w, r)
	if !ok {
		return
	}
	if !s.requireNursingManagementPermission(w, user, projectID, resource.ModuleCode, authz.PermCreate) {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "护理管理数据存储不可用")
		return
	}
	var input model.NursingManagementRecordInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	if err := decoder.Decode(&input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	if input.EmgSeq <= 0 || input.Fields == nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "emgSeq 和 fields 不能为空")
		return
	}
	event := model.NursingManagementAuditEvent{
		Module: resource.ModuleCode, Action: "create", Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: fmt.Sprintf("新增患者 %d 的护理管理 %s 记录", input.EmgSeq, resource.Name),
	}
	record, err := s.store.CreateNursingManagementRecord(r.Context(), projectID, user, resource.Kind, input, event)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": record})
}

// apiProjectNursingManagementUpdate 处理护理管理记录更新，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNursingManagementUpdate(w http.ResponseWriter, r *http.Request, resource nursingManagementResource) {
	projectID, user, ok := s.nursingManagementRequestContext(w, r)
	if !ok {
		return
	}
	if !s.requireNursingManagementPermission(w, user, projectID, resource.ModuleCode, authz.PermUpdate) {
		return
	}
	recordID, err := strconv.ParseInt(chi.URLParam(r, "recordId"), 10, 64)
	if err != nil || recordID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "记录 ID 无效")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "护理管理数据存储不可用")
		return
	}
	var input model.NursingManagementRecordInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	if err := decoder.Decode(&input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	if input.Version <= 0 || input.Fields == nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "version 和 fields 不能为空")
		return
	}
	event := model.NursingManagementAuditEvent{
		Module: resource.ModuleCode, Action: "update", Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: fmt.Sprintf("更新护理管理 %s 记录 %d", resource.Name, recordID),
	}
	record, err := s.store.UpdateNursingManagementRecord(r.Context(), projectID, user, resource.Kind, recordID, input, event)
	if err != nil {
		if errors.Is(err, nursingstore.ErrNursingManagementRecordNotFound) {
			s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "记录不存在或不在当前数据权限范围内")
			return
		}
		if errors.Is(err, nursingstore.ErrConflict) {
			s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他人修改，请刷新后重试")
			return
		}
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": record})
}

// apiProjectNursingManagementList 处理护理管理接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNursingManagementList(w http.ResponseWriter, r *http.Request, resource nursingManagementResource) {
	projectID, user, ok := s.nursingManagementRequestContext(w, r)
	if !ok {
		return
	}
	if !s.requireNursingManagementPermission(w, user, projectID, resource.ModuleCode, authz.PermQuery) {
		return
	}
	query, err := nursingManagementQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "护理管理数据存储不可用")
		return
	}
	page, err := s.store.ListNursingManagementRecords(r.Context(), projectID, user, resource.Kind, query)
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询护理管理记录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
}

// apiProjectNursingManagementDelete 处理护理管理接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNursingManagementDelete(w http.ResponseWriter, r *http.Request, resource nursingManagementResource) {
	projectID, user, ok := s.nursingManagementRequestContext(w, r)
	if !ok {
		return
	}
	if !s.requireNursingManagementPermission(w, user, projectID, resource.ModuleCode, authz.PermDelete) {
		return
	}
	recordID, err := strconv.ParseInt(chi.URLParam(r, "recordId"), 10, 64)
	if err != nil || recordID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "记录 ID 无效")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "护理管理数据存储不可用")
		return
	}
	event := model.NursingManagementAuditEvent{
		Module: resource.ModuleCode, Action: "delete", Method: r.Method, Path: r.URL.Path,
		IP: r.RemoteAddr, Detail: fmt.Sprintf("删除护理管理 %s 记录 %d", resource.Name, recordID),
	}
	if err := s.store.DeleteNursingManagementRecord(r.Context(), projectID, user, resource.Kind, recordID, event); err != nil {
		if errors.Is(err, nursingstore.ErrNursingManagementRecordNotFound) {
			s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "记录不存在或不在当前数据权限范围内")
			return
		}
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "删除护理管理记录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success"})
}

// apiProjectNursingExternalForms 处理护理外部系统表单接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectNursingExternalForms(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.nursingManagementRequestContext(w, r)
	if !ok {
		return
	}
	if !s.requireNursingManagementPermission(w, user, projectID, model.NursingExternalLinkPermissionModule, authz.PermQuery) {
		return
	}
	dependency := model.NursingExternalUnavailable(projectID)
	s.writeJSON(w, http.StatusServiceUnavailable, map[string]any{
		"code": http.StatusServiceUnavailable, "message": dependency.Message,
		"errorCode": dependency.ErrorCode, "data": dependency,
	})
}

// nursingManagementRequestContext 执行护理管理请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) nursingManagementRequestContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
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

// requireNursingManagementPermission 校验并取得护理管理权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireNursingManagementPermission(w http.ResponseWriter, user model.User, projectID int64, moduleCode string, requiredBit uint64) bool {
	if authz.HasBusinessPermission(user, projectID, moduleCode, requiredBit) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有当前护理管理资源的操作权限", "errorCode": "PERMISSION_DENIED",
		"permission": authz.BusinessCode(projectID, moduleCode, authz.PermissionMaskCode(requiredBit)),
	})
	return false
}

// nursingManagementQuery 执行护理管理查询，并保持调用方约定的输入、输出和错误边界。
func nursingManagementQuery(r *http.Request) (model.NursingManagementQuery, error) {
	values := r.URL.Query()
	emgSeq, err := requiredNursingEmgSeq(r)
	if err != nil {
		return model.NursingManagementQuery{}, err
	}
	pageNum, err := nursingPositiveQuery(values.Get("pageNum"), 1)
	if err != nil {
		return model.NursingManagementQuery{}, errors.New("pageNum 无效")
	}
	pageSize, err := nursingPositiveQuery(values.Get("pageSize"), 50)
	if err != nil || pageSize > 100 {
		return model.NursingManagementQuery{}, errors.New("pageSize 必须在 1 至 100 之间")
	}
	startTime := strings.TrimSpace(values.Get("startTime"))
	endTime := strings.TrimSpace(values.Get("endTime"))
	if err := validateNursingDateRange(startTime, endTime); err != nil {
		return model.NursingManagementQuery{}, err
	}
	return model.NursingManagementQuery{
		EmgSeq: emgSeq, TempNo: strings.TrimSpace(values.Get("tempno")),
		StartTime: startTime, EndTime: endTime,
		PatientName: strings.TrimSpace(values.Get("patientName")), DrugName: strings.TrimSpace(values.Get("drugName")),
		PageNum: pageNum, PageSize: pageSize,
	}, nil
}

// requiredNursingEmgSeq 执行护理，并保持调用方约定的输入、输出和错误边界。
func requiredNursingEmgSeq(r *http.Request) (int64, error) {
	emgSeq, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("emgSeq")), 10, 64)
	if err != nil || emgSeq <= 0 {
		return 0, errors.New("emgSeq 必须是正整数")
	}
	return emgSeq, nil
}

// nursingPositiveQuery 执行护理查询，并保持调用方约定的输入、输出和错误边界。
func nursingPositiveQuery(value string, fallback int) (int, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return parsed, nil
}

// validateNursingDateRange 校验护理日期，并保持调用方约定的输入、输出和错误边界。
func validateNursingDateRange(start, end string) error {
	var startDate, endDate time.Time
	var err error
	if start != "" {
		startDate, err = time.Parse("2006-01-02", start)
		if err != nil {
			return errors.New("startTime 必须使用 YYYY-MM-DD 格式")
		}
	}
	if end != "" {
		endDate, err = time.Parse("2006-01-02", end)
		if err != nil {
			return errors.New("endTime 必须使用 YYYY-MM-DD 格式")
		}
	}
	if !startDate.IsZero() && !endDate.IsZero() && startDate.After(endDate) {
		return errors.New("startTime 不能晚于 endTime")
	}
	return nil
}
