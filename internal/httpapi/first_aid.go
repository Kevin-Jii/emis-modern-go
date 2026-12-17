// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：first_aid.go
// 功能说明：负责院前急救相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/firstaid"
	"emis-unified-go/internal/model"
)

const firstAidJSONLimit = 2 << 20

var (
	firstAidIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	firstAidFormCodePattern   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
)

// registerFirstAidRoutes 注册院前急救相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerFirstAidRoutes(project chi.Router) {
	// GET /first-aid/bootstrap：查询院前急救初始化数据。
	project.Get("/first-aid/bootstrap", s.apiProjectFirstAidBootstrap)
	project.Get("/first-aid/patients", s.apiProjectFirstAidPatients)
	project.Post("/first-aid/patients", s.apiProjectFirstAidPatients)
	project.Get("/first-aid/patients/{patientId}", s.apiProjectFirstAidPatient)
	project.Put("/first-aid/patients/{patientId}", s.apiProjectFirstAidPatient)
	project.Get("/first-aid/patients/{patientId}/encounters", s.apiProjectFirstAidPatientEncounters)
	project.Post("/first-aid/patients/{patientId}/encounters", s.apiProjectFirstAidPatientEncounters)
	project.Post("/first-aid/encounters/{encounterId}/transitions", s.apiProjectFirstAidEncounterTransition)
	// GET /dynamic-forms：查询院前急救动态表单。
	project.Get("/dynamic-forms", s.apiProjectFirstAidDynamicForms)
	// PUT /dynamic-forms/{formId}：完整更新院前急救动态表单。
	project.Put("/dynamic-forms/{formId}", s.apiProjectFirstAidDynamicForm)
	// DELETE /dynamic-forms/{formId}：删除院前急救动态表单。
	project.Delete("/dynamic-forms/{formId}", s.apiProjectFirstAidDynamicForm)
	// GET /dynamic-form-records：查询院前急救动态表单记录。
	project.Get("/dynamic-form-records", s.apiProjectFirstAidDynamicFormRecords)
	// POST /dynamic-form-records：创建或提交院前急救动态表单记录。
	project.Post("/dynamic-form-records", s.apiProjectFirstAidDynamicFormRecords)
	// GET /dynamic-form-records/{recordId}：查询院前急救动态表单记录。
	project.Get("/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
	// PUT /dynamic-form-records/{recordId}：完整更新院前急救动态表单记录。
	project.Put("/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
	// DELETE /dynamic-form-records/{recordId}：删除院前急救动态表单记录。
	project.Delete("/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
	// 关键逻辑：保留旧版数据或调用契约。
	// GET /first-aid/dynamic-forms：查询院前急救动态表单。
	project.Get("/first-aid/dynamic-forms", s.apiProjectFirstAidDynamicForms)
	// PUT /first-aid/dynamic-forms/{formId}：完整更新院前急救动态表单。
	project.Put("/first-aid/dynamic-forms/{formId}", s.apiProjectFirstAidDynamicForm)
	// DELETE /first-aid/dynamic-forms/{formId}：删除院前急救动态表单。
	project.Delete("/first-aid/dynamic-forms/{formId}", s.apiProjectFirstAidDynamicForm)
	// GET /first-aid/dynamic-form-records：查询院前急救动态表单记录。
	project.Get("/first-aid/dynamic-form-records", s.apiProjectFirstAidDynamicFormRecords)
	// POST /first-aid/dynamic-form-records：创建或提交院前急救动态表单记录。
	project.Post("/first-aid/dynamic-form-records", s.apiProjectFirstAidDynamicFormRecords)
	// GET /first-aid/dynamic-form-records/{recordId}：查询院前急救动态表单记录。
	project.Get("/first-aid/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
	// PUT /first-aid/dynamic-form-records/{recordId}：完整更新院前急救动态表单记录。
	project.Put("/first-aid/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
	// DELETE /first-aid/dynamic-form-records/{recordId}：删除院前急救动态表单记录。
	project.Delete("/first-aid/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
}

// apiProjectFirstAidBootstrap 处理院前急救初始化数据接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectFirstAidBootstrap(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.firstAidRequestContext(w, r)
	if !ok || !s.requireFirstAidPermission(w, user, projectID, firstaid.FirstAidApplicationModule, authz.PermQuery) {
		return
	}
	permission := func(module string, bit uint64) bool {
		return authz.HasBusinessPermission(user, projectID, module, bit)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"projectId":   projectID,
		"application": map[string]any{"key": "first-aid-web", "name": "急救中心管理系统", "version": "0.1.0"},
		"migration":   map[string]any{"legacyVuePages": 138, "legacyApiCalls": 230, "copiedAssets": 124},
		"capabilities": []map[string]any{
			{"key": "center-selection", "name": "三大中心入口", "route": "/first-aid/dashboard", "status": "READY", "legacyArea": "menu-homepage", "backendContract": "GET /first-aid/bootstrap"},
			{"key": "dynamic-forms", "name": "动态表单", "route": "/first-aid/dynamic-forms", "status": "READY", "legacyArea": "packages/form-design + menu-data-list", "backendContract": "/dynamic-forms"},
			{"key": "patient-centers", "name": "专病患者中心", "route": "/first-aid/centers/chest-pain", "status": "MIGRATING", "legacyArea": "first-aid-chest / apoplexy / traumatic", "backendContract": "/first-aid/patients + /first-aid/encounters/{id}/transitions"},
			{"key": "quality", "name": "质量控制", "route": "/first-aid/quality", "status": "WAITING_BACKEND", "legacyArea": "dynamicEcharts / menu-quality-control", "backendContract": "/first-aid/quality-indicators（待实现）"},
			{"key": "settings", "name": "急救基础配置", "route": "/first-aid/settings", "status": "MIGRATING", "legacyArea": "first-aid-basics / first-aid-template", "backendContract": "/first-aid/settings（待拆分资源）"},
		},
		"permissions": map[string]any{
			"bootstrap":     true,
			"patientQuery":  permission(firstaid.FirstAidPatientModule, authz.PermQuery),
			"patientCreate": permission(firstaid.FirstAidPatientModule, authz.PermCreate),
			"patientUpdate": permission(firstaid.FirstAidPatientModule, authz.PermUpdate),
			"formQuery":     permission(firstaid.DynamicFormDesignModule, authz.PermQuery),
			"formCreate":    permission(firstaid.DynamicFormDesignModule, authz.PermCreate),
			"formUpdate":    permission(firstaid.DynamicFormDesignModule, authz.PermUpdate),
			"formDelete":    permission(firstaid.DynamicFormDesignModule, authz.PermDelete),
			"recordQuery":   permission(firstaid.DynamicFormRecordModule, authz.PermQuery),
			"recordCreate":  permission(firstaid.DynamicFormRecordModule, authz.PermCreate),
			"recordUpdate":  permission(firstaid.DynamicFormRecordModule, authz.PermUpdate),
			"recordDelete":  permission(firstaid.DynamicFormRecordModule, authz.PermDelete),
		},
	}})
}

// apiProjectFirstAidDynamicForms 处理院前急救动态表单接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectFirstAidDynamicForms(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.firstAidRequestContext(w, r)
	if !ok || !s.requireFirstAidPermission(w, user, projectID, firstaid.DynamicFormDesignModule, authz.PermQuery) {
		return
	}
	s.writeDynamicForms(w, r)
}

// apiGlobalDynamicForms 查询平台级动态表单定义，任何已登录项目均可作为运行时调用方。
func (s *Server) apiGlobalDynamicForms(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(r); !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	s.writeDynamicForms(w, r)
}

// writeDynamicForms 输出不按项目过滤的动态表单定义列表。
func (s *Server) writeDynamicForms(w http.ResponseWriter, r *http.Request) {
	forms, err := s.firstAidService.ListForms(r.Context())
	if err != nil {
		s.writeFirstAidError(w, err, "查询动态表单失败")
		return
	}
	result := make([]map[string]any, 0, len(forms))
	for _, form := range forms {
		definition, err := firstAidFormResponse(form)
		if err != nil {
			s.writeFirstAidError(w, err, "动态表单数据损坏")
			return
		}
		result = append(result, definition)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": result})
}

// apiGlobalDynamicForm 创建、更新或删除平台级动态表单定义。
func (s *Server) apiGlobalDynamicForm(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	formID := strings.TrimSpace(chi.URLParam(r, "formId"))
	if !firstAidIdentifierPattern.MatchString(formID) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "表单 ID 格式无效")
		return
	}
	if r.Method == http.MethodDelete {
		if _, ok := s.requireGlobalDynamicFormPermission(w, user, authz.PermDelete); !ok {
			return
		}
		version, err := positiveInt64(r.URL.Query().Get("version"))
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除表单必须提供有效 version")
			return
		}
		if err := s.firstAidService.DeleteForm(r.Context(), formID, version); err != nil {
			s.writeFirstAidError(w, err, "删除动态表单失败")
			return
		}
		s.audit(r, user, "dynamic-form", "delete", "删除动态表单 "+formID)
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": nil})
		return
	}

	required := authz.PermCreate
	if _, err := s.firstAidService.GetForm(r.Context(), formID); err == nil {
		required = authz.PermUpdate
	} else if !errors.Is(err, domainerr.ErrNotFound) {
		s.writeFirstAidError(w, err, "读取动态表单失败")
		return
	}
	ownerProjectID, ok := s.requireGlobalDynamicFormPermission(w, user, required)
	if !ok {
		return
	}
	definition, form, err := decodeFirstAidDynamicForm(r, ownerProjectID, formID, user)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	form.Definition = definition
	saved, err := s.firstAidService.SaveForm(r.Context(), ownerProjectID, user.ID, form)
	if err != nil {
		s.writeFirstAidError(w, err, "保存动态表单失败")
		return
	}
	response, err := firstAidFormResponse(saved)
	if err != nil {
		s.writeFirstAidError(w, err, "读取动态表单失败")
		return
	}
	s.audit(r, user, "dynamic-form", actionForMethod(r.Method), "保存动态表单 "+saved.Code)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": response})
}

// apiProjectFirstAidDynamicForm 处理院前急救动态表单接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectFirstAidDynamicForm(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.firstAidRequestContext(w, r)
	if !ok {
		return
	}
	formID := strings.TrimSpace(chi.URLParam(r, "formId"))
	if !firstAidIdentifierPattern.MatchString(formID) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "表单 ID 格式无效")
		return
	}
	if r.Method == http.MethodDelete {
		if !s.requireFirstAidPermission(w, user, projectID, firstaid.DynamicFormDesignModule, authz.PermDelete) {
			return
		}
		version, err := positiveInt64(r.URL.Query().Get("version"))
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除表单必须提供有效 version")
			return
		}
		if err := s.firstAidService.DeleteForm(r.Context(), formID, version); err != nil {
			s.writeFirstAidError(w, err, "删除动态表单失败")
			return
		}
		s.audit(r, user, "first-aid-dynamic-form", "delete", "删除动态表单 "+formID)
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": nil})
		return
	}
	definition, form, err := decodeFirstAidDynamicForm(r, projectID, formID, user)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	required := authz.PermCreate
	if form.StorageVersion > 0 {
		required = authz.PermUpdate
	}
	if !s.requireFirstAidPermission(w, user, projectID, firstaid.DynamicFormDesignModule, required) {
		return
	}
	form.Definition = definition
	saved, err := s.firstAidService.SaveForm(r.Context(), projectID, user.ID, form)
	if err != nil {
		s.writeFirstAidError(w, err, "保存动态表单失败")
		return
	}
	response, err := firstAidFormResponse(saved)
	if err != nil {
		s.writeFirstAidError(w, err, "读取动态表单失败")
		return
	}
	s.audit(r, user, "first-aid-dynamic-form", actionForMethod(r.Method), "保存动态表单 "+saved.Code)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": response})
}

// apiProjectFirstAidDynamicFormRecords 处理院前急救动态表单记录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectFirstAidDynamicFormRecords(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.firstAidRequestContext(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		if !s.requireFirstAidPermission(w, user, projectID, firstaid.DynamicFormRecordModule, authz.PermQuery) {
			return
		}
		query, err := firstAidRecordQuery(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		records, total, err := s.firstAidService.ListFormRecords(r.Context(), projectID, query)
		if err != nil {
			s.writeFirstAidError(w, err, "查询动态表单记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
			"rows": firstAidRecordResponses(records), "total": total, "pageNum": query.PageNum, "pageSize": query.PageSize,
		}})
		return
	}
	if !s.requireFirstAidPermission(w, user, projectID, firstaid.DynamicFormRecordModule, authz.PermCreate) {
		return
	}
	record, err := decodeFirstAidRecord(r, false)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.firstAidService.CreateFormRecord(r.Context(), projectID, user.ID, record)
	if err != nil {
		s.writeFirstAidError(w, err, "创建动态表单记录失败")
		return
	}
	s.audit(r, user, "first-aid-dynamic-form-record", "create", fmt.Sprintf("创建动态表单记录 %d", created.ID))
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": firstAidRecordResponse(created)})
}

// apiProjectFirstAidDynamicFormRecord 处理院前急救动态表单记录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectFirstAidDynamicFormRecord(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.firstAidRequestContext(w, r)
	if !ok {
		return
	}
	recordID, err := positiveInt64(chi.URLParam(r, "recordId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "记录 ID 无效")
		return
	}
	switch r.Method {
	case http.MethodGet:
		if !s.requireFirstAidPermission(w, user, projectID, firstaid.DynamicFormRecordModule, authz.PermQuery) {
			return
		}
		record, err := s.firstAidService.GetFormRecord(r.Context(), projectID, recordID)
		if err != nil {
			s.writeFirstAidError(w, err, "查询动态表单记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": firstAidRecordResponse(record)})
	case http.MethodPut:
		if !s.requireFirstAidPermission(w, user, projectID, firstaid.DynamicFormRecordModule, authz.PermUpdate) {
			return
		}
		record, err := decodeFirstAidRecord(r, true)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		updated, err := s.firstAidService.UpdateFormRecord(r.Context(), projectID, user.ID, recordID, record)
		if err != nil {
			s.writeFirstAidError(w, err, "更新动态表单记录失败")
			return
		}
		s.audit(r, user, "first-aid-dynamic-form-record", "update", fmt.Sprintf("更新动态表单记录 %d", recordID))
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": firstAidRecordResponse(updated)})
	case http.MethodDelete:
		if !s.requireFirstAidPermission(w, user, projectID, firstaid.DynamicFormRecordModule, authz.PermDelete) {
			return
		}
		version, err := positiveInt64(r.URL.Query().Get("version"))
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除记录必须提供有效 version")
			return
		}
		if err := s.firstAidService.DeleteFormRecord(r.Context(), projectID, recordID, version); err != nil {
			s.writeFirstAidError(w, err, "删除动态表单记录失败")
			return
		}
		s.audit(r, user, "first-aid-dynamic-form-record", "delete", fmt.Sprintf("删除动态表单记录 %d", recordID))
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": nil})
	}
}

// firstAidRequestContext 解析项目标识，校验登录状态和项目访问权，并集中输出失败响应。
func (s *Server) firstAidRequestContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
	projectID, err := positiveInt64(chi.URLParam(r, "projectId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if !userCanAccessProject(user, projectID) {
		s.writeAPIError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "没有该项目的访问权限")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requireFirstAidPermission 校验并取得院前急救权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireFirstAidPermission(w http.ResponseWriter, user model.User, projectID int64, module string, bit uint64) bool {
	if authz.HasBusinessPermission(user, projectID, module, bit) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有急救业务操作权限", "errorCode": "PERMISSION_DENIED",
		"projectId": projectID, "permission": authz.BusinessCode(projectID, module, authz.PermissionMaskCode(bit)),
	})
	return false
}

// requireGlobalDynamicFormPermission 接受用户任一项目上的动态表单设计权限。
func (s *Server) requireGlobalDynamicFormPermission(w http.ResponseWriter, user model.User, bit uint64) (int64, bool) {
	candidates := make(map[int64]struct{})
	for projectID := range user.ProjectPermissions {
		if projectID > 0 {
			candidates[projectID] = struct{}{}
		}
	}
	for projectID := range user.ProjectAdmins {
		if projectID > 0 {
			candidates[projectID] = struct{}{}
		}
	}
	for projectID := range user.ProjectRoles {
		if projectID > 0 {
			candidates[projectID] = struct{}{}
		}
	}
	projectIDs := make([]int64, 0, len(candidates))
	for projectID := range candidates {
		projectIDs = append(projectIDs, projectID)
	}
	sort.Slice(projectIDs, func(i, j int) bool { return projectIDs[i] < projectIDs[j] })
	for _, projectID := range projectIDs {
		if authz.HasBusinessPermission(user, projectID, firstaid.DynamicFormDesignModule, bit) {
			return projectID, true
		}
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有动态表单设计权限", "errorCode": "PERMISSION_DENIED",
		"permission": authz.NormalizeBusinessCode(firstaid.DynamicFormDesignModule) + ":" + authz.PermissionMaskCode(bit),
	})
	return 0, false
}

// decodeFirstAidDynamicForm 解码院前急救动态表单，并保持调用方约定的输入、输出和错误边界。
func decodeFirstAidDynamicForm(r *http.Request, projectID int64, formID string, user model.User) ([]byte, firstaid.FirstAidDynamicFormDocument, error) {
	definition := make(map[string]any)
	if err := decodeFirstAidJSON(r, &definition); err != nil {
		return nil, firstaid.FirstAidDynamicFormDocument{}, err
	}
	if bodyID := strings.TrimSpace(stringValue(definition["id"])); bodyID != "" && bodyID != formID {
		return nil, firstaid.FirstAidDynamicFormDocument{}, errors.New("URL 与请求体中的表单 ID 不一致")
	}
	code := strings.ToUpper(strings.TrimSpace(stringValue(definition["code"])))
	name := strings.TrimSpace(stringValue(definition["name"]))
	status := strings.ToLower(strings.TrimSpace(stringValue(definition["status"])))
	if !firstAidFormCodePattern.MatchString(code) {
		return nil, firstaid.FirstAidDynamicFormDocument{}, errors.New("表单编码格式无效")
	}
	if name == "" || len([]rune(name)) > 120 {
		return nil, firstaid.FirstAidDynamicFormDocument{}, errors.New("表单名称不能为空且不能超过 120 个字符")
	}
	if status != "draft" && status != "published" && status != "archived" {
		return nil, firstaid.FirstAidDynamicFormDocument{}, errors.New("表单状态必须为 draft、published 或 archived")
	}
	if _, ok := definition["fields"].([]any); !ok {
		return nil, firstaid.FirstAidDynamicFormDocument{}, errors.New("表单 fields 必须为数组")
	}
	if _, ok := definition["settings"].(map[string]any); !ok {
		return nil, firstaid.FirstAidDynamicFormDocument{}, errors.New("表单 settings 必须为对象")
	}
	storageVersion := int64FromJSON(definition["storageVersion"])
	now := time.Now().Format(time.RFC3339)
	definition["id"] = formID
	definition["projectId"] = strconv.FormatInt(projectID, 10)
	definition["code"] = code
	definition["name"] = name
	definition["status"] = status
	definition["updatedAt"] = now
	definition["updatedBy"] = firstNonEmpty(user.RealName, user.Username)
	if strings.TrimSpace(stringValue(definition["createdAt"])) == "" {
		definition["createdAt"] = now
	}
	delete(definition, "storageVersion")
	encoded, err := json.Marshal(definition)
	if err != nil || len(encoded) > firstAidJSONLimit {
		return nil, firstaid.FirstAidDynamicFormDocument{}, errors.New("表单定义无法序列化或超过 2 MiB")
	}
	return encoded, firstaid.FirstAidDynamicFormDocument{
		ID: formID, ProjectID: projectID, Code: code, Name: name, Status: status, StorageVersion: storageVersion,
	}, nil
}

// firstAidFormResponse 构建院前急救表单响应，并保持调用方约定的输入、输出和错误边界。
func firstAidFormResponse(form firstaid.FirstAidDynamicFormDocument) (map[string]any, error) {
	definition := make(map[string]any)
	decoder := json.NewDecoder(strings.NewReader(string(form.Definition)))
	decoder.UseNumber()
	if err := decoder.Decode(&definition); err != nil {
		return nil, err
	}
	definition["id"] = form.ID
	definition["projectId"] = strconv.FormatInt(form.ProjectID, 10)
	definition["code"] = form.Code
	definition["name"] = form.Name
	definition["status"] = form.Status
	definition["storageVersion"] = form.StorageVersion
	definition["createdAt"] = form.CreatedAt
	definition["updatedAt"] = form.UpdatedAt
	return definition, nil
}

// decodeFirstAidRecord 解码院前急救记录，并保持调用方约定的输入、输出和错误边界。
func decodeFirstAidRecord(r *http.Request, updating bool) (firstaid.FirstAidDynamicFormRecord, error) {
	var payload struct {
		FormID      string          `json:"formId"`
		SubjectType string          `json:"subjectType"`
		SubjectID   string          `json:"subjectId"`
		Values      json.RawMessage `json:"values"`
		Status      string          `json:"status"`
		Version     int64           `json:"version"`
	}
	if err := decodeFirstAidJSON(r, &payload); err != nil {
		return firstaid.FirstAidDynamicFormRecord{}, err
	}
	payload.FormID = strings.TrimSpace(payload.FormID)
	payload.SubjectType = strings.ToUpper(strings.TrimSpace(payload.SubjectType))
	payload.SubjectID = strings.TrimSpace(payload.SubjectID)
	payload.Status = strings.ToUpper(strings.TrimSpace(payload.Status))
	if !updating && !firstAidIdentifierPattern.MatchString(payload.FormID) {
		return firstaid.FirstAidDynamicFormRecord{}, errors.New("formId 格式无效")
	}
	if !updating && (payload.SubjectType == "" || len(payload.SubjectType) > 32 || payload.SubjectID == "" || len(payload.SubjectID) > 128) {
		return firstaid.FirstAidDynamicFormRecord{}, errors.New("subjectType 或 subjectId 格式无效")
	}
	if payload.Status == "" {
		payload.Status = "DRAFT"
	}
	if payload.Status != "DRAFT" && payload.Status != "FINAL" && payload.Status != "VOID" {
		return firstaid.FirstAidDynamicFormRecord{}, errors.New("记录状态必须为 DRAFT、FINAL 或 VOID")
	}
	if updating && payload.Version <= 0 {
		return firstaid.FirstAidDynamicFormRecord{}, errors.New("更新记录必须提供有效 version")
	}
	if len(payload.Values) == 0 || len(payload.Values) > firstAidJSONLimit || !json.Valid(payload.Values) {
		return firstaid.FirstAidDynamicFormRecord{}, errors.New("values 必须为不超过 2 MiB 的有效 JSON")
	}
	var object map[string]any
	if err := json.Unmarshal(payload.Values, &object); err != nil {
		return firstaid.FirstAidDynamicFormRecord{}, errors.New("values 必须为 JSON 对象")
	}
	return firstaid.FirstAidDynamicFormRecord{
		FormID: payload.FormID, SubjectType: payload.SubjectType, SubjectID: payload.SubjectID,
		Values: payload.Values, Status: payload.Status, Version: payload.Version,
	}, nil
}

// firstAidRecordQuery 解析动态表单记录筛选与分页参数，并限制单页最多 100 条。
func firstAidRecordQuery(r *http.Request) (firstaid.FirstAidDynamicFormRecordQuery, error) {
	pageNum := int(int64Value(r.URL.Query().Get("pageNum")))
	pageSize := int(int64Value(r.URL.Query().Get("pageSize")))
	if pageNum == 0 {
		pageNum = 1
	}
	if pageSize == 0 {
		pageSize = 20
	}
	if pageNum < 1 || pageSize < 1 || pageSize > 100 {
		return firstaid.FirstAidDynamicFormRecordQuery{}, errors.New("pageNum 必须大于 0，pageSize 必须在 1 至 100 之间")
	}
	return firstaid.FirstAidDynamicFormRecordQuery{
		FormCode:    strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("formCode"))),
		SubjectType: strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("subjectType"))),
		SubjectID:   strings.TrimSpace(r.URL.Query().Get("subjectId")),
		PageNum:     pageNum, PageSize: pageSize,
	}, nil
}

// firstAidRecordResponses 逐条把动态表单记录转换为接口响应结构。
func firstAidRecordResponses(records []firstaid.FirstAidDynamicFormRecord) []map[string]any {
	result := make([]map[string]any, 0, len(records))
	for _, record := range records {
		result = append(result, firstAidRecordResponse(record))
	}
	return result
}

// firstAidRecordResponse 构建院前急救记录响应，并保持调用方约定的输入、输出和错误边界。
func firstAidRecordResponse(record firstaid.FirstAidDynamicFormRecord) map[string]any {
	var values map[string]any
	_ = json.Unmarshal(record.Values, &values)
	return map[string]any{
		"recordId": record.ID, "projectId": record.ProjectID, "formId": record.FormID, "formCode": record.FormCode,
		"subjectType": record.SubjectType, "subjectId": record.SubjectID, "values": values, "status": record.Status,
		"version": record.Version, "createdBy": record.CreatedBy, "updatedBy": record.UpdatedBy,
		"createdAt": record.CreatedAt, "updatedAt": record.UpdatedAt,
	}
}

// decodeFirstAidJSON 解码院前急救JSON，并保持调用方约定的输入、输出和错误边界。
func decodeFirstAidJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, firstAidJSONLimit+1))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return errors.New("请求体必须为有效 JSON")
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("请求体只能包含一个 JSON 文档")
	}
	return nil
}

// writeFirstAidError 写入院前急救错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeFirstAidError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前数据不在用户可访问范围内")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "NOT_FOUND", fallback)
	case errors.Is(err, firstaid.ErrPatientIdentityConflict):
		s.writeAPIError(w, http.StatusConflict, "PATIENT_IDENTITY_CONFLICT", "患者标识或旧就诊标识已存在")
	case errors.Is(err, firstaid.ErrInvalidTransition):
		s.writeAPIError(w, http.StatusConflict, "INVALID_STATUS_TRANSITION", err.Error())
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "VERSION_CONFLICT", "数据已被其他用户修改，请刷新后重试")
	case errors.Is(err, firstaid.ErrFormCodeConflict):
		s.writeAPIError(w, http.StatusConflict, "FORM_CODE_CONFLICT", "当前项目已存在相同表单编码")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}

// positiveInt64 解析必填正整数参数，格式错误或非正数时返回校验错误。
func positiveInt64(value string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, errors.New("positive integer required")
	}
	return parsed, nil
}

// int64FromJSON 执行JSON，并保持调用方约定的输入、输出和错误边界。
func int64FromJSON(value any) int64 {
	switch typed := value.(type) {
	case json.Number:
		parsed, _ := typed.Int64()
		return parsed
	case float64:
		return int64(typed)
	case string:
		parsed, _ := strconv.ParseInt(typed, 10, 64)
		return parsed
	default:
		return 0
	}
}

// stringValue 把任意 JSON 字段转换为文本，nil 值返回空字符串。
func stringValue(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

// firstNonEmpty 按参数顺序返回首个去除空白后仍非空的字符串。
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
