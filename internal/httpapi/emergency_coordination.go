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
	"emis-unified-go/internal/store"
)

var emergencyCoordinationKinds = []model.EmergencyCoordinationKind{
	model.EmergencyKindPatientFlow,
	model.EmergencyKindTriageQueue,
	model.EmergencyKindGreenPathway,
	model.EmergencyKindCriticalValue,
	model.EmergencyKindResuscitation,
	model.EmergencyKindDisposition,
}

func (s *Server) registerEmergencyCoordinationRoutes(project chi.Router) {
	project.Get("/emergency-coordination/summary", s.apiProjectEmergencyCoordinationSummary)
	project.Handle("/emergency-coordination/{resource}", http.HandlerFunc(s.apiProjectEmergencyCoordinationRecords))
	project.Handle("/emergency-coordination/{resource}/{recordId}", http.HandlerFunc(s.apiProjectEmergencyCoordinationRecord))
	project.Handle("/emergency-coordination/{resource}/{recordId}/events", http.HandlerFunc(s.apiProjectEmergencyCoordinationEvents))
	project.Handle("/emergency-coordination/{resource}/{recordId}/transition", http.HandlerFunc(s.apiProjectEmergencyCoordinationTransition))
}

func (s *Server) apiProjectEmergencyCoordinationRecords(w http.ResponseWriter, r *http.Request) {
	projectID, user, kind, ok := s.emergencyCoordinationRequest(w, r)
	if !ok {
		return
	}
	var permission uint64
	switch r.Method {
	case http.MethodGet:
		permission = authz.PermQuery
	case http.MethodPost:
		permission = authz.PermCreate
	default:
		w.Header().Set("Allow", "GET, POST")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireEmergencyCoordinationPermission(w, user, projectID, kind, permission) {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "急诊协同数据存储不可用")
		return
	}
	if r.Method == http.MethodGet {
		query, err := parseEmergencyCoordinationQuery(r, kind)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		page, err := s.store.ListEmergencyCoordinationRecords(r.Context(), projectID, kind, user, query)
		if err != nil {
			s.writeEmergencyCoordinationError(w, err, "查询急诊协同记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{
			"code": 200, "message": "success", "data": map[string]any{
				"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize,
				"permissions": emergencyCoordinationPermissions(user, projectID, kind),
			},
		})
		return
	}
	var input model.EmergencyCoordinationRecordInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	record, err := s.store.CreateEmergencyCoordinationRecordAudited(
		r.Context(), projectID, kind, user, input,
		emergencyCoordinationAuditEvent(r, kind, "create", "创建急诊协同记录"),
	)
	if err != nil {
		s.writeEmergencyCoordinationError(w, err, "创建急诊协同记录失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": record})
}

func (s *Server) apiProjectEmergencyCoordinationRecord(w http.ResponseWriter, r *http.Request) {
	projectID, user, kind, ok := s.emergencyCoordinationRequest(w, r)
	if !ok {
		return
	}
	recordID, err := emergencyCoordinationRecordID(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "recordId 无效")
		return
	}
	var permission uint64
	switch r.Method {
	case http.MethodGet:
		permission = authz.PermQuery
	case http.MethodPut:
		permission = authz.PermUpdate
	default:
		w.Header().Set("Allow", "GET, PUT")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireEmergencyCoordinationPermission(w, user, projectID, kind, permission) {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "急诊协同数据存储不可用")
		return
	}
	if r.Method == http.MethodGet {
		record, err := s.store.GetEmergencyCoordinationRecord(r.Context(), projectID, recordID, kind, user)
		if err != nil {
			s.writeEmergencyCoordinationError(w, err, "查询急诊协同记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": record})
		return
	}
	var input model.EmergencyCoordinationUpdateInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	record, err := s.store.UpdateEmergencyCoordinationRecordAudited(
		r.Context(), projectID, recordID, kind, user, input,
		emergencyCoordinationAuditEvent(r, kind, "update", fmt.Sprintf("更新急诊协同记录 %d", recordID)),
	)
	if err != nil {
		s.writeEmergencyCoordinationError(w, err, "更新急诊协同记录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": record})
}

func (s *Server) apiProjectEmergencyCoordinationEvents(w http.ResponseWriter, r *http.Request) {
	projectID, user, kind, ok := s.emergencyCoordinationRequest(w, r)
	if !ok {
		return
	}
	recordID, err := emergencyCoordinationRecordID(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "recordId 无效")
		return
	}
	var permission uint64
	switch r.Method {
	case http.MethodGet:
		permission = authz.PermQuery
	case http.MethodPost:
		permission = authz.PermUpdate
	default:
		w.Header().Set("Allow", "GET, POST")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireEmergencyCoordinationPermission(w, user, projectID, kind, permission) {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "急诊协同数据存储不可用")
		return
	}
	if r.Method == http.MethodGet {
		items, err := s.store.ListEmergencyCoordinationEvents(r.Context(), projectID, recordID, kind, user)
		if err != nil {
			s.writeEmergencyCoordinationError(w, err, "查询急诊协同时间轴失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": items})
		return
	}
	var input model.EmergencyCoordinationEventInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	item, err := s.store.AppendEmergencyCoordinationEventAudited(
		r.Context(), projectID, recordID, kind, user, input,
		emergencyCoordinationAuditEvent(r, kind, "append_event", fmt.Sprintf("追加急诊协同事件 %d", recordID)),
	)
	if err != nil {
		s.writeEmergencyCoordinationError(w, err, "追加急诊协同事件失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": item})
}

func (s *Server) apiProjectEmergencyCoordinationTransition(w http.ResponseWriter, r *http.Request) {
	projectID, user, kind, ok := s.emergencyCoordinationRequest(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireEmergencyCoordinationPermission(w, user, projectID, kind, authz.PermUpdate) {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "急诊协同数据存储不可用")
		return
	}
	recordID, err := emergencyCoordinationRecordID(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "recordId 无效")
		return
	}
	var input model.EmergencyCoordinationTransitionInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	record, err := s.store.TransitionEmergencyCoordinationRecordAudited(
		r.Context(), projectID, recordID, kind, user, input,
		emergencyCoordinationAuditEvent(r, kind, "transition", fmt.Sprintf("流转急诊协同记录 %d", recordID)),
	)
	if err != nil {
		s.writeEmergencyCoordinationError(w, err, "流转急诊协同记录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": record})
}

func (s *Server) apiProjectEmergencyCoordinationSummary(w http.ResponseWriter, r *http.Request) {
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !authz.HasBusinessPermission(user, projectID, patientModuleCode, authz.PermQuery) {
		s.writeEmergencyPatientPermissionDenied(w, projectID)
		return
	}
	allowed := make([]model.EmergencyCoordinationKind, 0, len(emergencyCoordinationKinds))
	for _, kind := range emergencyCoordinationKinds {
		module, _ := model.EmergencyModuleForKind(kind)
		if authz.HasBusinessPermission(user, projectID, module, authz.PermQuery) {
			allowed = append(allowed, kind)
		}
	}
	if len(allowed) == 0 {
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有急诊协同汇总查询权限")
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "急诊协同数据存储不可用")
		return
	}
	items, err := s.store.EmergencyCoordinationSummary(r.Context(), projectID, allowed, user)
	if err != nil {
		s.writeEmergencyCoordinationError(w, err, "查询急诊协同汇总失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": items})
}

func (s *Server) emergencyCoordinationRequest(
	w http.ResponseWriter,
	r *http.Request,
) (int64, model.User, model.EmergencyCoordinationKind, bool) {
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return 0, model.User{}, "", false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, "", false
	}
	kind, ok := model.EmergencyKindForResource(chi.URLParam(r, "resource"))
	if !ok {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "急诊协同模块不存在")
		return 0, model.User{}, "", false
	}
	return projectID, user, kind, true
}

func (s *Server) requireEmergencyCoordinationPermission(
	w http.ResponseWriter,
	user model.User,
	projectID int64,
	kind model.EmergencyCoordinationKind,
	required uint64,
) bool {
	module, ok := model.EmergencyModuleForKind(kind)
	if !ok || !authz.HasBusinessPermission(user, projectID, module, required) {
		permission := authz.BusinessCode(projectID, module, authz.PermissionMaskCode(required))
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有急诊协同操作权限",
			"errorCode": "PERMISSION_DENIED", "projectId": projectID, "permission": permission,
		})
		return false
	}
	if !authz.HasBusinessPermission(user, projectID, patientModuleCode, authz.PermQuery) {
		s.writeEmergencyPatientPermissionDenied(w, projectID)
		return false
	}
	return true
}

func (s *Server) writeEmergencyPatientPermissionDenied(w http.ResponseWriter, projectID int64) {
	permission := authz.BusinessCode(projectID, patientModuleCode, authz.PermissionMaskCode(authz.PermQuery))
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有患者数据查询权限",
		"errorCode": "PATIENT_PERMISSION_DENIED", "projectId": projectID, "permission": permission,
	})
}

func (s *Server) writeEmergencyCoordinationError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "急诊协同记录不存在或无权访问")
	case errors.Is(err, store.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他人员更新，请刷新后重试")
	case strings.Contains(err.Error(), "must"), strings.Contains(err.Error(), "invalid"),
		strings.Contains(err.Error(), "not allowed"), strings.Contains(err.Error(), "exceeds"),
		strings.Contains(err.Error(), "active project member"), strings.Contains(err.Error(), "unsupported"):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}

func parseEmergencyCoordinationQuery(r *http.Request, kind model.EmergencyCoordinationKind) (model.EmergencyCoordinationQuery, error) {
	values := r.URL.Query()
	emgSeq, err := optionalPositiveInt64(values.Get("emgSeq"))
	if err != nil {
		return model.EmergencyCoordinationQuery{}, errors.New("emgSeq 无效")
	}
	pageNum, err := positiveIntWithDefault(values.Get("pageNum"), 1)
	if err != nil {
		return model.EmergencyCoordinationQuery{}, errors.New("pageNum 无效")
	}
	pageSize, err := positiveIntWithDefault(values.Get("pageSize"), 20)
	if err != nil || pageSize > 100 {
		return model.EmergencyCoordinationQuery{}, errors.New("pageSize 必须在 1 至 100 之间")
	}
	priority := 0
	if raw := strings.TrimSpace(values.Get("priority")); raw != "" {
		priority, err = strconv.Atoi(raw)
		if err != nil || priority < 1 || priority > 5 {
			return model.EmergencyCoordinationQuery{}, errors.New("priority 必须在 1 至 5 之间")
		}
	}
	status := strings.ToUpper(strings.TrimSpace(values.Get("status")))
	if status != "" && !model.EmergencyStatusValid(kind, status) {
		return model.EmergencyCoordinationQuery{}, errors.New("status 不属于当前急诊协同模块")
	}
	return model.EmergencyCoordinationQuery{
		EmgSeq: emgSeq, Status: status, Priority: priority,
		Keyword: strings.TrimSpace(values.Get("keyword")), PageNum: pageNum, PageSize: pageSize,
	}, nil
}

func emergencyCoordinationRecordID(r *http.Request) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(chi.URLParam(r, "recordId")), 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid record id")
	}
	return value, nil
}

func emergencyCoordinationPermissions(user model.User, projectID int64, kind model.EmergencyCoordinationKind) map[string]bool {
	module, _ := model.EmergencyModuleForKind(kind)
	return map[string]bool{
		"canQuery":  authz.HasBusinessPermission(user, projectID, module, authz.PermQuery),
		"canCreate": authz.HasBusinessPermission(user, projectID, module, authz.PermCreate),
		"canUpdate": authz.HasBusinessPermission(user, projectID, module, authz.PermUpdate),
	}
}

func emergencyCoordinationAuditEvent(
	r *http.Request,
	kind model.EmergencyCoordinationKind,
	action, detail string,
) model.EmergencyCoordinationAuditEvent {
	module, _ := model.EmergencyModuleForKind(kind)
	return model.EmergencyCoordinationAuditEvent{
		Module: module, Action: action, Method: r.Method, Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail,
	}
}
