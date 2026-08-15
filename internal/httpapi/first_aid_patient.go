package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func (s *Server) apiProjectFirstAidPatients(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.firstAidRequestContext(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		if !s.requireFirstAidPermission(w, user, projectID, model.FirstAidPatientModule, authz.PermQuery) {
			return
		}
		query, err := firstAidPatientQuery(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		page, err := s.firstAidService.ListPatients(r.Context(), projectID, user, query)
		if err != nil {
			s.writeFirstAidError(w, err, "查询急救患者失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{
			"code": 200, "message": "success",
			"data": map[string]any{
				"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize,
				"permissions": firstAidPatientPermissions(user, projectID),
			},
		})
		return
	}
	if !s.requireFirstAidPermission(w, user, projectID, model.FirstAidPatientModule, authz.PermCreate) {
		return
	}
	var input model.FirstAidPatientCreateInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	if err := model.ValidateFirstAidPatientCreate(&input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	detail, err := s.firstAidService.CreatePatient(r.Context(), projectID, user, input)
	if err != nil {
		s.writeFirstAidError(w, err, "创建急救患者失败")
		return
	}
	s.audit(r, user, "first-aid-patient", "create", fmt.Sprintf("创建急救患者 %d", detail.Patient.ID))
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": detail})
}

func (s *Server) apiProjectFirstAidPatient(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.firstAidRequestContext(w, r)
	if !ok {
		return
	}
	patientID, err := positiveInt64(chi.URLParam(r, "patientId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "patientId 格式无效")
		return
	}
	centerType, err := optionalFirstAidCenterType(r.URL.Query().Get("centerType"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if r.Method == http.MethodGet {
		if !s.requireFirstAidPermission(w, user, projectID, model.FirstAidPatientModule, authz.PermQuery) {
			return
		}
		detail, err := s.firstAidService.GetPatient(r.Context(), projectID, user, patientID, centerType)
		if err != nil {
			s.writeFirstAidError(w, err, "查询急救患者详情失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": detail})
		return
	}
	if !s.requireFirstAidPermission(w, user, projectID, model.FirstAidPatientModule, authz.PermUpdate) {
		return
	}
	var input model.FirstAidPatientUpdateInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	if err := model.ValidateFirstAidPatientUpdate(&input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	detail, err := s.firstAidService.UpdatePatient(r.Context(), projectID, user, patientID, input)
	if err != nil {
		s.writeFirstAidError(w, err, "更新急救患者失败")
		return
	}
	s.audit(r, user, "first-aid-patient", "update", fmt.Sprintf("更新急救患者 %d", patientID))
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": detail})
}

func (s *Server) apiProjectFirstAidPatientEncounters(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.firstAidRequestContext(w, r)
	if !ok {
		return
	}
	patientID, err := positiveInt64(chi.URLParam(r, "patientId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "patientId 格式无效")
		return
	}
	if r.Method == http.MethodGet {
		if !s.requireFirstAidPermission(w, user, projectID, model.FirstAidPatientModule, authz.PermQuery) {
			return
		}
		centerType, err := optionalFirstAidCenterType(r.URL.Query().Get("centerType"))
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		encounters, err := s.firstAidService.ListPatientEncounters(r.Context(), projectID, user, patientID, centerType)
		if err != nil {
			s.writeFirstAidError(w, err, "查询急救患者就诊失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": encounters})
		return
	}
	if !s.requireFirstAidPermission(w, user, projectID, model.FirstAidPatientModule, authz.PermCreate) {
		return
	}
	var input model.FirstAidEncounterCreateInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	if err := model.ValidateFirstAidEncounterCreate(&input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	encounter, err := s.firstAidService.CreatePatientEncounter(r.Context(), projectID, user, patientID, input)
	if err != nil {
		s.writeFirstAidError(w, err, "创建急救就诊失败")
		return
	}
	s.audit(r, user, "first-aid-encounter", "create", fmt.Sprintf("创建急救就诊 %d", encounter.ID))
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": encounter})
}

func (s *Server) apiProjectFirstAidEncounterTransition(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.firstAidRequestContext(w, r)
	if !ok || !s.requireFirstAidPermission(w, user, projectID, model.FirstAidPatientModule, authz.PermUpdate) {
		return
	}
	encounterID, err := positiveInt64(chi.URLParam(r, "encounterId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "encounterId 格式无效")
		return
	}
	var input model.FirstAidEncounterTransitionInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "请求数据格式无效")
		return
	}
	if input.Version <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "version 必须为正整数")
		return
	}
	status, err := model.NormalizeFirstAidEncounterStatus(input.TargetStatus)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	input.TargetStatus = status
	input.Note = strings.TrimSpace(input.Note)
	if len([]rune(input.Note)) > 1000 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "note 不能超过 1000 个字符")
		return
	}
	encounter, err := s.firstAidService.TransitionEncounter(r.Context(), projectID, user, encounterID, input)
	if err != nil {
		s.writeFirstAidError(w, err, "流转急救就诊状态失败")
		return
	}
	s.audit(r, user, "first-aid-encounter", "transition", fmt.Sprintf("流转急救就诊 %d 至 %s", encounterID, encounter.Status))
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": encounter})
}

func firstAidPatientQuery(r *http.Request) (model.FirstAidPatientQuery, error) {
	centerType, err := optionalFirstAidCenterType(r.URL.Query().Get("centerType"))
	if err != nil {
		return model.FirstAidPatientQuery{}, err
	}
	if centerType == "" {
		return model.FirstAidPatientQuery{}, errors.New("centerType 不能为空")
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status != "" {
		status, err = model.NormalizeFirstAidEncounterStatus(status)
		if err != nil {
			return model.FirstAidPatientQuery{}, err
		}
	}
	pageNum := int(int64Value(r.URL.Query().Get("pageNum")))
	pageSize := int(int64Value(r.URL.Query().Get("pageSize")))
	if pageNum == 0 {
		pageNum = 1
	}
	if pageSize == 0 {
		pageSize = 20
	}
	if pageNum < 1 || pageSize < 1 || pageSize > 100 {
		return model.FirstAidPatientQuery{}, errors.New("pageNum 必须大于 0，pageSize 必须在 1 至 100 之间")
	}
	startTime, err := model.NormalizeFirstAidTimestamp(r.URL.Query().Get("startTime"), true)
	if err != nil {
		return model.FirstAidPatientQuery{}, errors.New("startTime 时间格式无效")
	}
	endTime, err := model.NormalizeFirstAidTimestamp(r.URL.Query().Get("endTime"), true)
	if err != nil {
		return model.FirstAidPatientQuery{}, errors.New("endTime 时间格式无效")
	}
	return model.FirstAidPatientQuery{
		CenterType: centerType,
		Keyword:    strings.TrimSpace(r.URL.Query().Get("keyword")),
		Status:     status,
		StartTime:  startTime,
		EndTime:    endTime,
		PageNum:    pageNum,
		PageSize:   pageSize,
	}, nil
}

func optionalFirstAidCenterType(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	return model.NormalizeFirstAidCenterType(value)
}

func firstAidPatientPermissions(user model.User, projectID int64) map[string]bool {
	return map[string]bool{
		"canQuery":  authz.HasBusinessPermission(user, projectID, model.FirstAidPatientModule, authz.PermQuery),
		"canCreate": authz.HasBusinessPermission(user, projectID, model.FirstAidPatientModule, authz.PermCreate),
		"canUpdate": authz.HasBusinessPermission(user, projectID, model.FirstAidPatientModule, authz.PermUpdate),
	}
}
