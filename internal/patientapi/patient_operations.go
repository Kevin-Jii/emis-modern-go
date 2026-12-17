// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：patient_operations.go
// 功能说明：负责患者操作相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package patientapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nurseworkstation"
	"emis-unified-go/internal/patientstore"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// registerPatientOperationRoutes 注册患者操作相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerPatientOperationRoutes(project chi.Router) {
	// GET /patients/statistics：查询患者统计。
	project.Get("/patients/statistics", s.apiProjectPatientStatistics)
	// GET /patients/health-education/catalog：查询患者健康宣教。
	project.Get("/patients/health-education/catalog", s.apiProjectPatientHealthEducationCatalog)
	// DELETE /patients/{emgSeq}：删除患者。
	project.Delete("/patients/{emgSeq}", s.apiProjectPatientDelete)
	// PUT /patients/{emgSeq}/signature：完整更新患者签名。
	project.Put("/patients/{emgSeq}/signature", s.apiProjectPatientSignature)
	// PUT /patients/{emgSeq}/green-channel：完整更新患者绿色通道。
	project.Put("/patients/{emgSeq}/green-channel", s.apiProjectPatientGreenChannel)
	// GET /patients/{emgSeq}/outcomes：查询患者去向。
	project.Get("/patients/{emgSeq}/outcomes", s.apiProjectPatientOutcomes)
	// POST /patients/{emgSeq}/outcomes：创建或提交患者去向。
	project.Post("/patients/{emgSeq}/outcomes", s.apiProjectPatientOutcomes)
	// GET /patients/{emgSeq}/orders：查询患者医嘱。
	project.Get("/patients/{emgSeq}/orders", s.apiProjectPatientOrders)
	// GET /patients/{emgSeq}/temperature：查询患者体温。
	project.Get("/patients/{emgSeq}/temperature", s.apiProjectPatientTemperature)
	// GET /patients/{emgSeq}/health-education：查询患者健康宣教。
	project.Get("/patients/{emgSeq}/health-education", s.apiProjectPatientHealthEducation)
	// POST /patients/{emgSeq}/health-education：创建或提交患者健康宣教。
	project.Post("/patients/{emgSeq}/health-education", s.apiProjectPatientHealthEducation)
	// DELETE /patients/{emgSeq}/health-education/{educationId}：删除患者健康宣教。
	project.Delete("/patients/{emgSeq}/health-education/{educationId}", s.apiProjectPatientHealthEducationDelete)
	// GET /patients/{emgSeq}/history：查询患者。
	project.Get("/patients/{emgSeq}/history", s.apiProjectPatientHistory)
	// GET /patients/{emgSeq}/exam-results：查询患者检查。
	project.Get("/patients/{emgSeq}/exam-results", s.apiProjectPatientExamResults)
	// GET /patients/{emgSeq}/consultations：查询患者会诊。
	project.Get("/patients/{emgSeq}/consultations", s.apiProjectPatientConsultations)
	// POST /patients/{emgSeq}/consultations：创建或提交患者会诊。
	project.Post("/patients/{emgSeq}/consultations", s.apiProjectPatientConsultations)
	// POST /patients/{emgSeq}/print-jobs：创建或提交患者打印任务。
	project.Post("/patients/{emgSeq}/print-jobs", s.apiProjectPatientPrintJobs)
}

// apiProjectPatientHealthEducationCatalog 处理患者健康宣教接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientHealthEducationCatalog(w http.ResponseWriter, r *http.Request) {
	projectID, _, ok := s.patientOperationProjectContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	catalog, err := s.store.ListPatientHealthEducationCatalog(r.Context(), projectID)
	if err != nil {
		s.writePatientOperationError(w, err, "查询健康宣教配置失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": catalog})
}

// apiProjectPatientStatistics 处理患者统计接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientStatistics(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.patientOperationProjectContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	statistics, err := s.store.ListPatientStatistics(r.Context(), projectID, user, apihelper.PatientQueryFromValues(r.URL.Query()))
	if err != nil {
		s.writePatientOperationError(w, err, "查询患者统计失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": statistics})
}

// apiProjectPatientDelete 处理患者接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientDelete(w http.ResponseWriter, r *http.Request) {
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, authz.PermDelete)
	if !ok {
		return
	}
	version, err := apihelper.RequiredVersion(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除患者必须携带有效 version")
		return
	}
	err = s.store.DeletePatientAudited(r.Context(), projectID, emgSeq, version, user,
		patientOperationAuditEvent(r, "delete", fmt.Sprintf("删除患者就诊记录 %d", emgSeq)))
	if err != nil {
		s.writePatientOperationError(w, err, "删除患者失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiProjectPatientSignature 处理患者签名接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientSignature(w http.ResponseWriter, r *http.Request) {
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, authz.PermApprove)
	if !ok {
		return
	}
	var input model.PatientSignatureInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := model.ValidatePatientSignatureInput(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	patient, err := s.store.SignPatientAudited(r.Context(), projectID, emgSeq, input, user,
		patientOperationAuditEvent(r, "approve", fmt.Sprintf("审签患者就诊记录 %d", emgSeq)))
	if err != nil {
		s.writePatientOperationError(w, err, "患者审签失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "审签成功", "data": patient})
}

// apiProjectPatientGreenChannel 处理患者绿色通道接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientGreenChannel(w http.ResponseWriter, r *http.Request) {
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, authz.PermUpdate)
	if !ok {
		return
	}
	var input model.PatientGreenChannelInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := model.ValidatePatientGreenChannelInput(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	patient, err := s.store.UpdatePatientGreenChannelAudited(r.Context(), projectID, emgSeq, input, user,
		patientOperationAuditEvent(r, "update_green_channel", fmt.Sprintf("更新患者 %d 绿色通道状态", emgSeq)))
	if err != nil {
		s.writePatientOperationError(w, err, "更新绿色通道失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": patient})
}

// apiProjectPatientOutcomes 处理患者去向接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientOutcomes(w http.ResponseWriter, r *http.Request) {
	permission := authz.PermQuery
	if r.Method == http.MethodPost {
		permission = authz.PermCreate
	}
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, permission)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		outcomes, err := s.registrationStore.ListRegistrationEditOutcomes(r.Context(), projectID, emgSeq, user)
		if err != nil {
			s.writePatientOperationError(w, err, "查询转归记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": outcomes})
		return
	}
	var input model.PatientOutcomeCreateInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := model.ValidatePatientOutcomeCreateInput(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	outcome, err := s.store.CreatePatientOutcomeAudited(r.Context(), projectID, emgSeq, user, input,
		patientOperationAuditEvent(r, "create_outcome", fmt.Sprintf("登记患者 %d 转归", emgSeq)))
	if err != nil {
		s.writePatientOperationError(w, err, "转归登记失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "转归登记成功", "data": outcome})
}

// apiProjectPatientOrders 处理患者医嘱接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientOrders(w http.ResponseWriter, r *http.Request) {
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	pageNum, pageSize, ok := patientOperationPage(w, r, s)
	if !ok {
		return
	}
	orderType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	switch orderType {
	case "", "all":
		orderType = ""
	case "temporary", "2":
		orderType = "2"
	case "long", "long-term", "1":
		orderType = "1"
	default:
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "type 仅支持 temporary 或 long")
		return
	}
	page, err := s.nurseWorkstationService.List(r.Context(), projectID, user, model.NurseRecordQuery{
		Resource: model.NurseResourceOrders, EmgSeq: emgSeq, OrderType: orderType,
		PageNum: pageNum, PageSize: pageSize,
	})
	if err != nil {
		s.writePatientOperationError(w, err, "查询患者医嘱失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
}

// apiProjectPatientTemperature 处理患者体温接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientTemperature(w http.ResponseWriter, r *http.Request) {
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	startDate, endDate := strings.TrimSpace(r.URL.Query().Get("startTime")), strings.TrimSpace(r.URL.Query().Get("endTime"))
	if !validPatientOperationDateRange(startDate, endDate) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "日期必须使用 YYYY-MM-DD 格式且结束日期不能早于开始日期")
		return
	}
	rows, err := s.store.ListPatientVitalSigns(r.Context(), projectID, emgSeq, user, startDate, endDate)
	if err != nil {
		s.writePatientOperationError(w, err, "查询体温单失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rows})
}

// apiProjectPatientHealthEducation 处理患者健康宣教接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientHealthEducation(w http.ResponseWriter, r *http.Request) {
	permission := authz.PermQuery
	if r.Method == http.MethodPost {
		permission = authz.PermCreate
	}
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, permission)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		rows, err := s.store.ListPatientHealthEducation(r.Context(), projectID, emgSeq, user)
		if err != nil {
			s.writePatientOperationError(w, err, "查询健康宣教失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rows})
		return
	}
	var input model.PatientHealthEducationInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := model.ValidatePatientHealthEducationInput(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.store.CreatePatientHealthEducationAudited(r.Context(), projectID, emgSeq, user, input,
		patientOperationAuditEvent(r, "create_health_education", fmt.Sprintf("新增患者 %d 健康宣教", emgSeq)))
	if err != nil {
		s.writePatientOperationError(w, err, "新增健康宣教失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "新增成功", "data": created})
}

// apiProjectPatientHealthEducationDelete 处理患者健康宣教接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientHealthEducationDelete(w http.ResponseWriter, r *http.Request) {
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, authz.PermDelete)
	if !ok {
		return
	}
	educationID, err := strconv.ParseInt(chi.URLParam(r, "educationId"), 10, 64)
	if err != nil || educationID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "健康宣教记录 ID 无效")
		return
	}
	version, err := apihelper.RequiredVersion(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除健康宣教必须携带有效 version")
		return
	}
	err = s.store.DeletePatientHealthEducationAudited(r.Context(), projectID, emgSeq, educationID, version, user,
		patientOperationAuditEvent(r, "delete_health_education", fmt.Sprintf("删除患者 %d 健康宣教 %d", emgSeq, educationID)))
	if err != nil {
		s.writePatientOperationError(w, err, "删除健康宣教失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiProjectPatientHistory 处理患者接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientHistory(w http.ResponseWriter, r *http.Request) {
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	rows, err := s.store.ListPatientVisitHistory(r.Context(), projectID, emgSeq, user)
	if err != nil {
		s.writePatientOperationError(w, err, "查询历史就诊失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rows})
}

// apiProjectPatientExamResults 处理患者检查接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientExamResults(w http.ResponseWriter, r *http.Request) {
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	pageNum, pageSize, ok := patientOperationPage(w, r, s)
	if !ok {
		return
	}
	page, err := s.nurseWorkstationService.List(r.Context(), projectID, user, model.NurseRecordQuery{
		Resource: model.NurseResourceInspections, EmgSeq: emgSeq, PageNum: pageNum, PageSize: pageSize,
	})
	if err != nil {
		s.writePatientOperationError(w, err, "查询检查检验结果失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
}

// apiProjectPatientConsultations 处理患者会诊接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientConsultations(w http.ResponseWriter, r *http.Request) {
	permission := authz.PermQuery
	if r.Method == http.MethodPost {
		permission = authz.PermCreate
	}
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, permission)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		pageNum, pageSize, ok := patientOperationPage(w, r, s)
		if !ok {
			return
		}
		page, err := s.nurseWorkstationService.List(r.Context(), projectID, user, model.NurseRecordQuery{
			Resource: model.NurseResourceConsultations, EmgSeq: emgSeq, PageNum: pageNum, PageSize: pageSize,
		})
		if err != nil {
			s.writePatientOperationError(w, err, "查询会诊登记失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
		return
	}
	var input model.PatientConsultationInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := model.ValidatePatientConsultationInput(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	patient, err := s.store.GetPatientByEmgSeq(r.Context(), projectID, emgSeq, user)
	if err != nil {
		s.writePatientOperationError(w, err, "查询会诊患者失败")
		return
	}
	notifiedAt, _ := model.NormalizePatientOperationTimestamp(input.NotifiedAt)
	consultationDate, _ := model.NormalizePatientOperationTimestamp(input.ConsultationDate)
	created, err := s.nurseWorkstationService.Create(r.Context(), projectID, model.NurseResourceConsultations, user, model.NurseRecordInput{
		EmgSeq: emgSeq, PatientID: patient.PatientID, VstCad: patient.VstCad, PatientName: patient.CstNam,
		BusinessNo: fmt.Sprintf("CST-%d-%d", emgSeq, time.Now().UnixNano()), OccurredAt: notifiedAt,
		Fields: map[string]any{
			"hzDate": consultationDate[:10], "hzmd": strings.TrimSpace(input.Purpose),
			"hzyj": strings.TrimSpace(input.Opinion), "sqDate": consultationDate,
			"sqrName": displayHTTPUserName(user), "CSTDAT": consultationDate[:10],
			"CSTDEPCOD": strings.TrimSpace(input.DepartmentCode), "CSTDEPNAME": strings.TrimSpace(input.DepartmentName),
			"CSTNAM": patient.CstNam, "CSTTZDAT": notifiedAt, "HZFS": strings.TrimSpace(input.Method),
			"JBZD_DES": strings.TrimSpace(input.Diagnosis),
		},
	}, nurseworkstation.AuditEvent{
		Module: model.PatientOperationsPermissionModule, Action: "create_consultation", Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: fmt.Sprintf("新增患者 %d 会诊登记", emgSeq),
	})
	if err != nil {
		s.writePatientOperationError(w, err, "新增会诊登记失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "新增成功", "data": created})
}

// apiProjectPatientPrintJobs 处理患者打印任务接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectPatientPrintJobs(w http.ResponseWriter, r *http.Request) {
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, authz.PermExport)
	if !ok {
		return
	}
	var input model.PatientPrintJobInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	printType, err := model.NormalizePatientPrintType(input.Type)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	job, err := s.store.CreatePatientPrintJobAudited(r.Context(), projectID, emgSeq, user, printType,
		patientOperationAuditEvent(r, "create_print_job", fmt.Sprintf("创建患者 %d 打印任务", emgSeq)))
	if err != nil {
		s.writePatientOperationError(w, err, "创建打印任务失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "打印任务已生成", "data": job})
}

// patientOperationProjectContext 执行患者操作上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) patientOperationProjectContext(w http.ResponseWriter, r *http.Request, permission uint64) (int64, model.User, bool) {
	projectID, ok := apihelper.ProjectIDFromChi(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if !s.requirePatientOperationPermission(w, user, projectID, permission) {
		return 0, model.User{}, false
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "患者数据存储不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// patientOperationContext 执行患者操作上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) patientOperationContext(w http.ResponseWriter, r *http.Request, permission uint64) (int64, int64, model.User, bool) {
	projectID, user, ok := s.patientOperationProjectContext(w, r, permission)
	if !ok {
		return 0, 0, model.User{}, false
	}
	emgSeq, err := strconv.ParseInt(chi.URLParam(r, "emgSeq"), 10, 64)
	if err != nil || emgSeq <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "emgSeq 必须是有效的患者就诊序号")
		return 0, 0, model.User{}, false
	}
	return projectID, emgSeq, user, true
}

// requirePatientOperationPermission 校验并取得患者操作权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requirePatientOperationPermission(w http.ResponseWriter, user model.User, projectID int64, permission uint64) bool {
	if authz.HasBusinessPermission(user, projectID, model.PatientOperationsPermissionModule, permission) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有患者列表的当前操作权限",
		"errorCode": "PERMISSION_DENIED", "projectId": projectID,
		"permission": authz.BusinessCode(projectID, model.PatientOperationsPermissionModule, authz.PermissionMaskCode(permission)),
	})
	return false
}

// patientOperationPage 执行患者操作页面，并保持调用方约定的输入、输出和错误边界。
func patientOperationPage(w http.ResponseWriter, r *http.Request, s *Server) (int, int, bool) {
	pageNum, err := apihelper.PositivePageValue(r.URL.Query().Get("pageNum"), 1, 0)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pageNum 必须是正整数")
		return 0, 0, false
	}
	pageSize, err := apihelper.PositivePageValue(r.URL.Query().Get("pageSize"), 50, 100)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pageSize 必须是 1-100 的整数")
		return 0, 0, false
	}
	return pageNum, pageSize, true
}

// validPatientOperationDateRange 执行患者操作日期，并保持调用方约定的输入、输出和错误边界。
func validPatientOperationDateRange(startDate, endDate string) bool {
	var start, end time.Time
	var err error
	if startDate != "" {
		start, err = time.Parse("2006-01-02", startDate)
		if err != nil {
			return false
		}
	}
	if endDate != "" {
		end, err = time.Parse("2006-01-02", endDate)
		if err != nil {
			return false
		}
	}
	return start.IsZero() || end.IsZero() || !end.Before(start)
}

// patientOperationAuditEvent 执行患者操作审计事件，并保持调用方约定的输入、输出和错误边界。
func patientOperationAuditEvent(r *http.Request, action, detail string) model.PatientOperationAuditEvent {
	return model.PatientOperationAuditEvent{
		Module: model.PatientOperationsPermissionModule, Action: action, Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail,
	}
}

// displayHTTPUserName 生成HTTP用户，并保持调用方约定的输入、输出和错误边界。
func displayHTTPUserName(user model.User) string {
	if strings.TrimSpace(user.RealName) != "" {
		return strings.TrimSpace(user.RealName)
	}
	return strings.TrimSpace(user.Username)
}

// writePatientOperationError 写入患者操作错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writePatientOperationError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, domainerr.ErrConflict), errors.Is(err, nurseworkstation.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录状态已变化，请刷新后重试")
	case errors.Is(err, patientstore.ErrRoomObservationBedOccupied):
		s.writeAPIError(w, http.StatusConflict, "BED_OCCUPIED", "目标床位已被其他患者占用")
	case errors.Is(err, patientstore.ErrRoomObservationBedTypeMismatch):
		s.writeAPIError(w, http.StatusBadRequest, "BED_TYPE_MISMATCH", "所选床位类型与患者转归不一致")
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "患者记录不在当前数据权限范围内")
	case errors.Is(err, domainerr.ErrNotFound), errors.Is(err, nurseworkstation.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "患者或业务记录不存在")
	case errors.Is(err, nurseworkstation.ErrInvalid), errors.Is(err, nurseworkstation.ErrTransition):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", strings.TrimPrefix(err.Error(), nurseworkstation.ErrInvalid.Error()+": "))
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
