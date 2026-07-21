package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/infusionlabel"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

// apiProjectInfusionLabels lists row-scoped labels from HIS. Inputs are query
// filters only; project, user, department scope, and permissions come from the server session.
func (s *Server) apiProjectInfusionLabels(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.infusionLabelContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	query, err := infusionLabelQuery(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	page, err := s.infusionLabelService.List(r.Context(), projectID, user, query, infusionLabelAuditEvent(r, "query", "查询输液贴"))
	if err != nil {
		s.writeInfusionLabelError(w, err, "查询输液贴失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": map[string]any{
			"rows": page.Rows, "total": page.Total, "pageNum": page.PageNumber, "pageSize": page.PageSize,
			"permissions": nursePermissions(user, projectID, infusionlabel.ModuleCode),
		},
	})
}

// apiProjectInfusionLabelSort updates one HIS sort position after checking the
// target prescription against the current user's row scope. The mutation is not retried.
func (s *Server) apiProjectInfusionLabelSort(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.infusionLabelContext(w, r, authz.PermUpdate)
	if !ok {
		return
	}
	prescriptionNumber := strings.TrimSpace(chi.URLParam(r, "prescriptionNo"))
	var input infusionlabel.SortInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := s.infusionLabelService.UpdateSort(r.Context(), projectID, prescriptionNumber, user, input, infusionLabelAuditEvent(r, "update-sort", "调整输液贴顺序")); err != nil {
		s.writeInfusionLabelError(w, err, "调整输液贴顺序失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "保存成功", "data": map[string]any{"sortOrder": input.SortOrder}})
}

// apiProjectInfusionLabelPrintJobs renders a preview or submits one printer job.
// The browser sends prescription numbers only and cannot override the server template.
func (s *Server) apiProjectInfusionLabelPrintJobs(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.infusionLabelContext(w, r, authz.PermExport)
	if !ok {
		return
	}
	var input infusionlabel.PrintInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	result, err := s.infusionLabelService.CreatePrintJob(r.Context(), projectID, user, input, infusionLabelAuditEvent(r, "print", "预览或打印输液贴"))
	if err != nil {
		s.writeInfusionLabelError(w, err, "输液贴打印失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": result})
}

func (s *Server) infusionLabelContext(w http.ResponseWriter, r *http.Request, permission uint64) (int64, model.User, bool) {
	projectID, user, ok := s.nurseRequestContext(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	if !authz.HasBusinessPermission(user, projectID, infusionlabel.ModuleCode, permission) {
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有输液贴页面的操作权限")
		return 0, model.User{}, false
	}
	if s.infusionLabelService == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "INFUSION_LABEL_SERVICE_UNAVAILABLE", "输液贴服务不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

func infusionLabelQuery(r *http.Request) (infusionlabel.Query, error) {
	values := r.URL.Query()
	pageNumber, err := optionalPositiveQuery(values.Get("pageNum"), 1)
	if err != nil {
		return infusionlabel.Query{}, errors.New("pageNum 无效")
	}
	pageSize, err := optionalPositiveQuery(values.Get("pageSize"), 15)
	if err != nil || pageSize > 100 {
		return infusionlabel.Query{}, errors.New("pageSize 必须在 1 至 100 之间")
	}
	var encounterSequence int64
	if value := strings.TrimSpace(values.Get("emgSeq")); value != "" {
		encounterSequence, err = strconv.ParseInt(value, 10, 64)
		if err != nil || encounterSequence <= 0 {
			return infusionlabel.Query{}, errors.New("emgSeq 无效")
		}
	}
	printStatus := strings.TrimSpace(values.Get("printStatus"))
	if printStatus == "" {
		printStatus = infusionlabel.PrintStatusUnprinted
	}
	return infusionlabel.Query{
		EncounterSequence: encounterSequence, ExecutionDate: values.Get("executionDate"), PrintStatus: printStatus,
		PageNumber: pageNumber, PageSize: pageSize,
	}, nil
}

func infusionLabelAuditEvent(r *http.Request, action, detail string) infusionlabel.AuditEvent {
	return infusionlabel.AuditEvent{
		Module: infusionlabel.ModuleCode, Action: action, Method: r.Method,
		Path: r.URL.Path, Detail: detail, IP: r.RemoteAddr,
	}
}

func (s *Server) writeInfusionLabelError(w http.ResponseWriter, err error, fallback string) {
	var externalErr *integration.Error
	switch {
	case errors.As(err, &externalErr):
		s.writeExternalError(w, err)
	case errors.Is(err, infusionlabel.ErrInvalidQuery), errors.Is(err, infusionlabel.ErrInvalidSort), errors.Is(err, infusionlabel.ErrInvalidPrint):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, infusionlabel.ErrDataScopeDenied):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "输液贴不存在或不在当前数据权限范围内")
	case errors.Is(err, infusionlabel.ErrAuditUnavailable):
		s.writeAPIError(w, http.StatusServiceUnavailable, "AUDIT_STORAGE_UNAVAILABLE", "审计存储不可用，未执行外部操作")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
