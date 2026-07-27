package httpapi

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
	"emis-unified-go/internal/store"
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

// registerNursingManagementRoutes is called by the shared project router in
// the integration session. Keeping registration here preserves module ownership.
func (s *Server) registerNursingManagementRoutes(project chi.Router) {
	project.Get("/nursing-management/admission-assessment", s.apiProjectNursingAdmissionAssessment)
	project.Get("/nursing-management/admission-assessments", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementList(w, r, nursingAdmissionAssessmentResource)
	})
	project.Post("/nursing-management/admission-assessments", s.apiProjectNursingAdmissionAssessmentCreate)
	project.Delete("/nursing-management/admission-assessments/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementDelete(w, r, nursingAdmissionAssessmentResource)
	})
	project.Get("/nursing-management/system-assessments", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementList(w, r, nursingSystemAssessmentResource)
	})
	project.Delete("/nursing-management/system-assessments/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementDelete(w, r, nursingSystemAssessmentResource)
	})
	project.Get("/nursing-management/condition-records", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementList(w, r, nursingConditionResource)
	})
	project.Delete("/nursing-management/condition-records/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementDelete(w, r, nursingConditionResource)
	})
	project.Get("/nursing-management/handover-records", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementList(w, r, nursingHandoverResource)
	})
	project.Delete("/nursing-management/handover-records/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementDelete(w, r, nursingHandoverResource)
	})
	project.Get("/nursing-management/drug-registrations", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementList(w, r, nursingDrugResource)
	})
	project.Delete("/nursing-management/drug-registrations/{recordId}", func(w http.ResponseWriter, r *http.Request) {
		s.apiProjectNursingManagementDelete(w, r, nursingDrugResource)
	})
	project.Get("/nursing-management/external-forms", s.apiProjectNursingExternalForms)
}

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

func (s *Server) apiProjectNursingAdmissionAssessmentCreate(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.nursingManagementRequestContext(w, r)
	if !ok {
		return
	}
	if !s.requireNursingManagementPermission(w, user, projectID, model.NursingSheetAssessmentPermissionModule, authz.PermCreate) {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "护理管理数据存储不可用")
		return
	}
	var input model.NursingAdmissionAssessmentInput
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
		Module: model.NursingSheetAssessmentPermissionModule, Action: "create", Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: fmt.Sprintf("新增患者 %d 的入院护理评估", input.EmgSeq),
	}
	record, err := s.store.CreateNursingAdmissionAssessment(r.Context(), projectID, user, input, event)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": record})
}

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
		if errors.Is(err, store.ErrNursingManagementRecordNotFound) {
			s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "记录不存在或不在当前数据权限范围内")
			return
		}
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "删除护理管理记录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success"})
}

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

func requiredNursingEmgSeq(r *http.Request) (int64, error) {
	emgSeq, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("emgSeq")), 10, 64)
	if err != nil || emgSeq <= 0 {
		return 0, errors.New("emgSeq 必须是正整数")
	}
	return emgSeq, nil
}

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
