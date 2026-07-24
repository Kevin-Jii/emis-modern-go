package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nurseworkstation"
	"emis-unified-go/internal/store"
)

func (s *Server) registerPatientOperationRoutes(project chi.Router) {
	project.Get("/patients/statistics", s.apiProjectPatientStatistics)
	project.Get("/patients/health-education/catalog", s.apiProjectPatientHealthEducationCatalog)
	project.Delete("/patients/{emgSeq}", s.apiProjectPatientDelete)
	project.Put("/patients/{emgSeq}/signature", s.apiProjectPatientSignature)
	project.Put("/patients/{emgSeq}/green-channel", s.apiProjectPatientGreenChannel)
	project.Get("/patients/{emgSeq}/outcomes", s.apiProjectPatientOutcomes)
	project.Post("/patients/{emgSeq}/outcomes", s.apiProjectPatientOutcomes)
	project.Get("/patients/{emgSeq}/orders", s.apiProjectPatientOrders)
	project.Get("/patients/{emgSeq}/temperature", s.apiProjectPatientTemperature)
	project.Get("/patients/{emgSeq}/health-education", s.apiProjectPatientHealthEducation)
	project.Post("/patients/{emgSeq}/health-education", s.apiProjectPatientHealthEducation)
	project.Delete("/patients/{emgSeq}/health-education/{educationId}", s.apiProjectPatientHealthEducationDelete)
	project.Get("/patients/{emgSeq}/history", s.apiProjectPatientHistory)
	project.Get("/patients/{emgSeq}/exam-results", s.apiProjectPatientExamResults)
	project.Get("/patients/{emgSeq}/consultations", s.apiProjectPatientConsultations)
	project.Post("/patients/{emgSeq}/consultations", s.apiProjectPatientConsultations)
	project.Post("/patients/{emgSeq}/print-jobs", s.apiProjectPatientPrintJobs)
}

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

func (s *Server) apiProjectPatientStatistics(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.patientOperationProjectContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	statistics, err := s.store.ListPatientStatistics(r.Context(), projectID, user, patientQueryFromValues(r.URL.Query()))
	if err != nil {
		s.writePatientOperationError(w, err, "查询患者统计失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": statistics})
}

func (s *Server) apiProjectPatientDelete(w http.ResponseWriter, r *http.Request) {
	projectID, emgSeq, user, ok := s.patientOperationContext(w, r, authz.PermDelete)
	if !ok {
		return
	}
	version, err := requiredVersion(r)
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
		outcomes, err := s.store.ListRegistrationEditOutcomes(r.Context(), projectID, emgSeq, user)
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
	version, err := requiredVersion(r)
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

func (s *Server) patientOperationProjectContext(w http.ResponseWriter, r *http.Request, permission uint64) (int64, model.User, bool) {
	projectID, ok := projectIDFromChi(w, r, s)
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

func patientOperationPage(w http.ResponseWriter, r *http.Request, s *Server) (int, int, bool) {
	pageNum, err := positiveRoomObservationPageValue(r.URL.Query().Get("pageNum"), 1, 0)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pageNum 必须是正整数")
		return 0, 0, false
	}
	pageSize, err := positiveRoomObservationPageValue(r.URL.Query().Get("pageSize"), 50, 100)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pageSize 必须是 1-100 的整数")
		return 0, 0, false
	}
	return pageNum, pageSize, true
}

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

func patientOperationAuditEvent(r *http.Request, action, detail string) model.PatientOperationAuditEvent {
	return model.PatientOperationAuditEvent{
		Module: model.PatientOperationsPermissionModule, Action: action, Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail,
	}
}

func displayHTTPUserName(user model.User) string {
	if strings.TrimSpace(user.RealName) != "" {
		return strings.TrimSpace(user.RealName)
	}
	return strings.TrimSpace(user.Username)
}

func (s *Server) writePatientOperationError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, store.ErrConflict), errors.Is(err, nurseworkstation.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录状态已变化，请刷新后重试")
	case errors.Is(err, store.ErrRoomObservationBedOccupied):
		s.writeAPIError(w, http.StatusConflict, "BED_OCCUPIED", "目标床位已被其他患者占用")
	case errors.Is(err, store.ErrRoomObservationBedTypeMismatch):
		s.writeAPIError(w, http.StatusBadRequest, "BED_TYPE_MISMATCH", "所选床位类型与患者转归不一致")
	case errors.Is(err, store.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "患者记录不在当前数据权限范围内")
	case errors.Is(err, store.ErrNotFound), errors.Is(err, nurseworkstation.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "患者或业务记录不存在")
	case errors.Is(err, nurseworkstation.ErrInvalid), errors.Is(err, nurseworkstation.ErrTransition):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", strings.TrimPrefix(err.Error(), nurseworkstation.ErrInvalid.Error()+": "))
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
