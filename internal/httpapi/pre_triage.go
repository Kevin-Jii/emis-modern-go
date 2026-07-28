// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：pre_triage.go
// 功能说明：负责预检分诊相关的路由注册、请求校验、权限检查和响应输出。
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
	"go.uber.org/zap"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
	"emis-unified-go/internal/triage"
)

// registerPreTriageRoutes 注册迁移后预检登记页使用的全部项目级接口。
func (s *Server) registerPreTriageRoutes(project chi.Router) {
	// GET /pre-triage/dictionaries：查询预检分诊字典。
	project.Get("/pre-triage/dictionaries", s.apiPreTriageDictionaries)
	// GET /pre-triage/base-parm-code：查询预检分诊表单参数。
	project.Get("/pre-triage/base-parm-code", s.apiPreTriageFormParameters)
	// GET /pre-triage/impressions：查询预检分诊。
	project.Get("/pre-triage/impressions", s.apiPreTriageImpressions)
	// POST /pre-triage/impressions：创建预检分诊。
	project.Post("/pre-triage/impressions", s.apiPreTriageImpressionCreate)
	// GET /pre-triage/mass-casualty-events：查询预检分诊群伤事件。
	project.Get("/pre-triage/mass-casualty-events", s.apiPreTriageMassCasualtyEvents)
	// GET /pre-triage/patients/lookup：查询预检分诊患者。
	project.Get("/pre-triage/patients/lookup", s.apiPreTriagePatientLookup)
	// GET /pre-triage/registrations：查询预检分诊登记。
	project.Get("/pre-triage/registrations", s.apiPreTriageRegistrationList)
	// POST /pre-triage/registrations：创建预检分诊登记。
	project.Post("/pre-triage/registrations", s.apiPreTriageRegistrationCreate)
}

// apiPreTriageFormParameters 返回当前项目实际维护的预检表单控制规则，不补模拟默认值。
func (s *Server) apiPreTriageFormParameters(w http.ResponseWriter, r *http.Request) {
	projectID, _, ok := s.preTriageRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	parameterType := strings.TrimSpace(r.URL.Query().Get("type"))
	rules, err := s.store.ListPreTriageFormParameters(r.Context(), projectID, parameterType)
	if err != nil {
		s.writePreTriageError(w, err, "查询预检表单规则失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rules})
}

// apiPreTriageDictionaries 返回旧版字典分组，并把真实项目部门目录转换为 fenke 选项格式。
func (s *Server) apiPreTriageDictionaries(w http.ResponseWriter, r *http.Request) {
	projectID, _, ok := s.preTriageRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	dictionaries, err := s.store.ListRegistrationEditDictionaries(r.Context(), projectID, "")
	if err != nil {
		s.writePreTriageError(w, err, "查询预检分诊字典失败")
		return
	}
	departments, err := s.store.ListRegistrationEditDepartments(r.Context(), projectID, "", 1, 100)
	if err != nil {
		s.writePreTriageError(w, err, "查询预检分科列表失败")
		return
	}
	departmentOptions := make([]model.RegistrationEditDictionaryItem, 0, len(departments.Rows))
	for _, department := range departments.Rows {
		code := strings.TrimSpace(department.ComNo)
		if code == "" {
			code = strconv.FormatInt(department.ID, 10)
		}
		departmentOptions = append(departmentOptions, model.RegistrationEditDictionaryItem{
			ID: department.ID, TypeCode: "FENKE", InfoCode: code, Info: department.ComCName,
		})
	}
	dictionaries["fenke"] = departmentOptions
	appendPreTriageReferenceDefaults(dictionaries)
	availableBeds, err := s.store.ListPreTriageAvailableBeds(r.Context(), projectID)
	if err != nil {
		s.writePreTriageError(w, err, "查询预检可用床位失败")
		return
	}
	// 普通业务字典和床位库存结构不同，响应层合并后继续兼容旧页面的分组键。
	response := make(map[string]any, len(dictionaries)+len(availableBeds))
	for key, options := range dictionaries {
		response[key] = options
	}
	for key, beds := range availableBeds {
		response[key] = beds
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": response})
}

// appendPreTriageReferenceDefaults 仅在项目未配置时补齐固定临床枚举，绝不覆盖医院自定义字典。
func appendPreTriageReferenceDefaults(dictionaries map[string][]model.RegistrationEditDictionaryItem) {
	defaults := map[string][]model.RegistrationEditDictionaryItem{
		"brqx": {
			{TypeCode: "BRQX", InfoCode: "1", Info: "抢救室"},
			{TypeCode: "BRQX", InfoCode: "2", Info: "留观室"},
			{TypeCode: "BRQX", InfoCode: "3", Info: "急诊诊室"},
			{TypeCode: "BRQX", InfoCode: "4", Info: "发热门诊"},
			{TypeCode: "BRQX", InfoCode: "5", Info: "专科诊室"},
			{TypeCode: "BRQX", InfoCode: "6", Info: "离院"},
		},
		"qxcd": {
			{TypeCode: "QXCD", InfoCode: "0", Info: "清醒"},
			{TypeCode: "QXCD", InfoCode: "1", Info: "对声音有反应"},
			{TypeCode: "QXCD", InfoCode: "2", Info: "对疼痛有反应"},
			{TypeCode: "QXCD", InfoCode: "3", Info: "无反应"},
		},
		"yszt": {
			{TypeCode: "YSZT", InfoCode: "0", Info: "清醒"},
			{TypeCode: "YSZT", InfoCode: "1", Info: "嗜睡"},
			{TypeCode: "YSZT", InfoCode: "2", Info: "昏睡"},
			{TypeCode: "YSZT", InfoCode: "3", Info: "昏迷"},
		},
	}
	for key, options := range defaults {
		if len(dictionaries[key]) == 0 {
			dictionaries[key] = options
		}
	}
}

// apiPreTriageImpressions 使用项目字典和权限范围内的历史诊断完成旧版初步印象远程检索。
func (s *Server) apiPreTriageImpressions(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.preTriageRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	condition := strings.TrimSpace(r.URL.Query().Get("condition"))
	if len([]rune(condition)) > 100 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "condition 不能超过 100 个字符")
		return
	}
	results, err := s.store.SearchPreTriageImpressions(r.Context(), projectID, condition, user)
	if err != nil {
		s.writePreTriageError(w, err, "检索初步印象失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": results})
}

// apiPreTriageImpressionCreate 把护士新增的初步印象保存到当前项目字典并写入审计日志。
func (s *Server) apiPreTriageImpressionCreate(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.preTriageRequestContext(w, r, authz.PermCreate)
	if !ok {
		return
	}
	var input struct {
		Value string `json:"value"`
	}
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	input.Value = strings.TrimSpace(input.Value)
	if input.Value == "" || len([]rune(input.Value)) > 255 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "初步印象必须为 1 至 255 个字符")
		return
	}
	created, err := s.store.CreatePreTriageImpression(r.Context(), projectID, user, input.Value,
		model.RegistrationEditAuditEvent{
			Module: model.PreTriagePermissionModule, Action: "create_impression", Method: r.Method,
			Path: r.URL.Path, IP: r.RemoteAddr, Detail: fmt.Sprintf("新增初步印象：%s", input.Value),
		})
	if err != nil {
		s.writePreTriageError(w, err, "新增初步印象失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "新增成功", "data": created})
}

// apiPreTriageMassCasualtyEvents 返回当前预检护士数据范围内可关联的真实群伤事件。
func (s *Server) apiPreTriageMassCasualtyEvents(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.preTriageRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	condition := strings.TrimSpace(r.URL.Query().Get("condition"))
	if len([]rune(condition)) > 100 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "condition 不能超过 100 个字符")
		return
	}
	page, err := s.store.ListMassCasualtyEvents(r.Context(), projectID, user, triage.MassCasualtyEventQuery{
		Condition: condition, PageNum: 1, PageSize: 50,
	})
	if err != nil {
		s.writePreTriageError(w, err, "查询群伤事件失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": page})
}

// apiPreTriagePatientLookup 在护士输入或扫描就诊卡后回填最近一次可见预检记录。
func (s *Server) apiPreTriagePatientLookup(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.preTriageRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	visitCard := strings.TrimSpace(r.URL.Query().Get("vstCad"))
	if visitCard == "" || len([]rune(visitCard)) > 100 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "vstCad 必须是有效就诊卡号")
		return
	}
	detail, err := s.store.LatestPreTriageRegistrationByCard(r.Context(), projectID, visitCard, user)
	if err != nil {
		s.writePreTriageError(w, err, "查询患者预检信息失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": detail.APIData()})
}

// apiPreTriageRegistrationList 返回数据权限范围内最近的预检记录，供紧凑工作列表使用。
func (s *Server) apiPreTriageRegistrationList(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.preTriageRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	query := patientQueryFromValues(r.URL.Query())
	if query.PageSize <= 0 {
		query.PageSize = 8
	}
	page, err := s.store.ListPatients(r.Context(), projectID, user, query)
	if err != nil {
		s.writePreTriageError(w, err, "查询最近预检记录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, patientListResponse(page))
}

// apiPreTriageRegistrationCreate 校验并保存完整预检登记，以当前登录护士和部门作为数据归属。
func (s *Server) apiPreTriageRegistrationCreate(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.preTriageRequestContext(w, r, authz.PermCreate)
	if !ok {
		return
	}
	var input model.PreTriageRegistrationInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := input.Normalize(); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := model.ValidatePreTriageRegistrationInput(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.store.CreatePreTriageRegistration(r.Context(), projectID, user, input,
		model.RegistrationEditAuditEvent{
			Module: model.PreTriagePermissionModule, Action: "create", Method: r.Method,
			Path: r.URL.Path, IP: r.RemoteAddr, Detail: fmt.Sprintf("新增预检登记：%s", input.CstNam),
		})
	if err != nil {
		s.writePreTriageError(w, err, "保存预检分诊失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "保存成功", "data": created})
}

// preTriageRequestContext 统一解析项目、登录用户、业务权限和存储可用性。
func (s *Server) preTriageRequestContext(w http.ResponseWriter, r *http.Request, permission uint64) (int64, model.User, bool) {
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if !s.requirePreTriagePermission(w, user, projectID, permission) {
		return 0, model.User{}, false
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "预检分诊数据存储不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requirePreTriagePermission 校验当前操作的 CRUD 权限位，不扩大到其他项目或模块。
func (s *Server) requirePreTriagePermission(w http.ResponseWriter, user model.User, projectID int64, permission uint64) bool {
	if authz.HasBusinessPermission(user, projectID, model.PreTriagePermissionModule, permission) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有预检分诊模块的操作权限",
		"errorCode": "PERMISSION_DENIED", "projectId": projectID,
		"permission": authz.BusinessCode(projectID, model.PreTriagePermissionModule, authz.PermissionMaskCode(permission)),
	})
	return false
}

// writePreTriageError 把存储层及数据权限错误转换为 Vue 页面使用的结构化 REST 错误。
func (s *Server) writePreTriageError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "未找到患者预检记录")
	case errors.Is(err, store.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "患者记录不在当前数据权限范围内")
	case errors.Is(err, store.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "预检记录已被其他用户修改")
	case errors.Is(err, store.ErrPreTriageBedNotFound):
		s.writeAPIError(w, http.StatusConflict, "BED_NOT_AVAILABLE", "所选床位不存在或已停用，请刷新床位列表后重试")
	case errors.Is(err, store.ErrRoomObservationBedOccupied):
		s.writeAPIError(w, http.StatusConflict, "BED_OCCUPIED", "所选床位已被其他患者占用，请刷新床位列表后重试")
	default:
		s.zapLogger().Error("pre-triage store operation", zap.Error(err))
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
