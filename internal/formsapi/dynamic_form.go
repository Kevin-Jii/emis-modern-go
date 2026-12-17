// Package formsapi 是平台动态表单 HTTP 接口层（动态表单平台化
// 第 1 步自 internal/firstaidapi 迁入）。路由与响应与迁移前一致：
// 全局 /api/v1/dynamic-forms、项目级 dynamic-forms /
// dynamic-form-records 及旧别名 first-aid/dynamic-forms /
// first-aid/dynamic-form-records 均由 platform 直服。
package formsapi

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

	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/forms"
	"emis-unified-go/internal/model"
)

const jsonLimit = 2 << 20

var (
	identifierPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	formCodePattern   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
)

// apiProjectDynamicForms 处理动态表单接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDynamicForms(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.requestContext(w, r)
	if !ok || !s.requirePermission(w, user, projectID, forms.DynamicFormDesignModule, authz.PermQuery) {
		return
	}
	s.writeDynamicForms(w, r)
}

// ApiGlobalDynamicForms 查询平台级动态表单定义，任何已登录项目均可作为运行时调用方。
func (s *Server) ApiGlobalDynamicForms(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(r); !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	s.writeDynamicForms(w, r)
}

// writeDynamicForms 输出不按项目过滤的动态表单定义列表。
func (s *Server) writeDynamicForms(w http.ResponseWriter, r *http.Request) {
	forms, err := s.service.ListForms(r.Context())
	if err != nil {
		s.writeError(w, err, "查询动态表单失败")
		return
	}
	result := make([]map[string]any, 0, len(forms))
	for _, form := range forms {
		definition, err := formResponse(form)
		if err != nil {
			s.writeError(w, err, "动态表单数据损坏")
			return
		}
		result = append(result, definition)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": result})
}

// ApiGlobalDynamicForm 创建、更新或删除平台级动态表单定义。
func (s *Server) ApiGlobalDynamicForm(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	formID := strings.TrimSpace(chi.URLParam(r, "formId"))
	if !identifierPattern.MatchString(formID) {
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
		if err := s.service.DeleteForm(r.Context(), formID, version); err != nil {
			s.writeError(w, err, "删除动态表单失败")
			return
		}
		s.audit(r, user, "dynamic-form", "delete", "删除动态表单 "+formID)
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": nil})
		return
	}

	required := authz.PermCreate
	if _, err := s.service.GetForm(r.Context(), formID); err == nil {
		required = authz.PermUpdate
	} else if !errors.Is(err, domainerr.ErrNotFound) {
		s.writeError(w, err, "读取动态表单失败")
		return
	}
	ownerProjectID, ok := s.requireGlobalDynamicFormPermission(w, user, required)
	if !ok {
		return
	}
	definition, form, err := decodeDynamicForm(r, ownerProjectID, formID, user)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	form.Definition = definition
	saved, err := s.service.SaveForm(r.Context(), ownerProjectID, user.ID, form)
	if err != nil {
		s.writeError(w, err, "保存动态表单失败")
		return
	}
	response, err := formResponse(saved)
	if err != nil {
		s.writeError(w, err, "读取动态表单失败")
		return
	}
	s.audit(r, user, "dynamic-form", apihelper.ActionForMethod(r.Method), "保存动态表单 "+saved.Code)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": response})
}

// apiProjectDynamicForm 处理动态表单接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDynamicForm(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.requestContext(w, r)
	if !ok {
		return
	}
	formID := strings.TrimSpace(chi.URLParam(r, "formId"))
	if !identifierPattern.MatchString(formID) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "表单 ID 格式无效")
		return
	}
	if r.Method == http.MethodDelete {
		if !s.requirePermission(w, user, projectID, forms.DynamicFormDesignModule, authz.PermDelete) {
			return
		}
		version, err := positiveInt64(r.URL.Query().Get("version"))
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除表单必须提供有效 version")
			return
		}
		if err := s.service.DeleteForm(r.Context(), formID, version); err != nil {
			s.writeError(w, err, "删除动态表单失败")
			return
		}
		s.audit(r, user, "first-aid-dynamic-form", "delete", "删除动态表单 "+formID)
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": nil})
		return
	}
	definition, form, err := decodeDynamicForm(r, projectID, formID, user)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	required := authz.PermCreate
	if form.StorageVersion > 0 {
		required = authz.PermUpdate
	}
	if !s.requirePermission(w, user, projectID, forms.DynamicFormDesignModule, required) {
		return
	}
	form.Definition = definition
	saved, err := s.service.SaveForm(r.Context(), projectID, user.ID, form)
	if err != nil {
		s.writeError(w, err, "保存动态表单失败")
		return
	}
	response, err := formResponse(saved)
	if err != nil {
		s.writeError(w, err, "读取动态表单失败")
		return
	}
	s.audit(r, user, "first-aid-dynamic-form", apihelper.ActionForMethod(r.Method), "保存动态表单 "+saved.Code)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": response})
}

// apiProjectDynamicFormRecords 处理动态表单记录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDynamicFormRecords(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.requestContext(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		if !s.requirePermission(w, user, projectID, forms.DynamicFormRecordModule, authz.PermQuery) {
			return
		}
		query, err := recordQuery(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		records, total, err := s.service.ListFormRecords(r.Context(), projectID, query)
		if err != nil {
			s.writeError(w, err, "查询动态表单记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
			"rows": recordResponses(records), "total": total, "pageNum": query.PageNum, "pageSize": query.PageSize,
		}})
		return
	}
	if !s.requirePermission(w, user, projectID, forms.DynamicFormRecordModule, authz.PermCreate) {
		return
	}
	record, err := decodeRecord(r, false)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.service.CreateFormRecord(r.Context(), projectID, user.ID, record)
	if err != nil {
		s.writeError(w, err, "创建动态表单记录失败")
		return
	}
	s.audit(r, user, "first-aid-dynamic-form-record", "create", fmt.Sprintf("创建动态表单记录 %d", created.ID))
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": recordResponse(created)})
}

// apiProjectDynamicFormRecord 处理动态表单记录接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDynamicFormRecord(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.requestContext(w, r)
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
		if !s.requirePermission(w, user, projectID, forms.DynamicFormRecordModule, authz.PermQuery) {
			return
		}
		record, err := s.service.GetFormRecord(r.Context(), projectID, recordID)
		if err != nil {
			s.writeError(w, err, "查询动态表单记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": recordResponse(record)})
	case http.MethodPut:
		if !s.requirePermission(w, user, projectID, forms.DynamicFormRecordModule, authz.PermUpdate) {
			return
		}
		record, err := decodeRecord(r, true)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		updated, err := s.service.UpdateFormRecord(r.Context(), projectID, user.ID, recordID, record)
		if err != nil {
			s.writeError(w, err, "更新动态表单记录失败")
			return
		}
		s.audit(r, user, "first-aid-dynamic-form-record", "update", fmt.Sprintf("更新动态表单记录 %d", recordID))
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": recordResponse(updated)})
	case http.MethodDelete:
		if !s.requirePermission(w, user, projectID, forms.DynamicFormRecordModule, authz.PermDelete) {
			return
		}
		version, err := positiveInt64(r.URL.Query().Get("version"))
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除记录必须提供有效 version")
			return
		}
		if err := s.service.DeleteFormRecord(r.Context(), projectID, recordID, version); err != nil {
			s.writeError(w, err, "删除动态表单记录失败")
			return
		}
		s.audit(r, user, "first-aid-dynamic-form-record", "delete", fmt.Sprintf("删除动态表单记录 %d", recordID))
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": nil})
	}
}

// requestContext 解析项目标识，校验登录状态和项目访问权，并集中输出失败响应。
func (s *Server) requestContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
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
	if !apihelper.UserCanAccessProject(user, projectID) {
		s.writeAPIError(w, http.StatusForbidden, "PROJECT_ACCESS_DENIED", "没有该项目的访问权限")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requirePermission 校验并取得动态表单权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requirePermission(w http.ResponseWriter, user model.User, projectID int64, module string, bit uint64) bool {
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
		if authz.HasBusinessPermission(user, projectID, forms.DynamicFormDesignModule, bit) {
			return projectID, true
		}
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有动态表单设计权限", "errorCode": "PERMISSION_DENIED",
		"permission": authz.NormalizeBusinessCode(forms.DynamicFormDesignModule) + ":" + authz.PermissionMaskCode(bit),
	})
	return 0, false
}

// decodeDynamicForm 解码动态表单，并保持调用方约定的输入、输出和错误边界。
func decodeDynamicForm(r *http.Request, projectID int64, formID string, user model.User) ([]byte, forms.Document, error) {
	definition := make(map[string]any)
	if err := decodeJSON(r, &definition); err != nil {
		return nil, forms.Document{}, err
	}
	if bodyID := strings.TrimSpace(stringValue(definition["id"])); bodyID != "" && bodyID != formID {
		return nil, forms.Document{}, errors.New("URL 与请求体中的表单 ID 不一致")
	}
	code := strings.ToUpper(strings.TrimSpace(stringValue(definition["code"])))
	name := strings.TrimSpace(stringValue(definition["name"]))
	status := strings.ToLower(strings.TrimSpace(stringValue(definition["status"])))
	if !formCodePattern.MatchString(code) {
		return nil, forms.Document{}, errors.New("表单编码格式无效")
	}
	if name == "" || len([]rune(name)) > 120 {
		return nil, forms.Document{}, errors.New("表单名称不能为空且不能超过 120 个字符")
	}
	if status != "draft" && status != "published" && status != "archived" {
		return nil, forms.Document{}, errors.New("表单状态必须为 draft、published 或 archived")
	}
	if _, ok := definition["fields"].([]any); !ok {
		return nil, forms.Document{}, errors.New("表单 fields 必须为数组")
	}
	if _, ok := definition["settings"].(map[string]any); !ok {
		return nil, forms.Document{}, errors.New("表单 settings 必须为对象")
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
	if err != nil || len(encoded) > jsonLimit {
		return nil, forms.Document{}, errors.New("表单定义无法序列化或超过 2 MiB")
	}
	return encoded, forms.Document{
		ID: formID, ProjectID: projectID, Code: code, Name: name, Status: status, StorageVersion: storageVersion,
	}, nil
}

// formResponse 构建表单响应，并保持调用方约定的输入、输出和错误边界。
func formResponse(form forms.Document) (map[string]any, error) {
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

// decodeRecord 解码记录，并保持调用方约定的输入、输出和错误边界。
func decodeRecord(r *http.Request, updating bool) (forms.Record, error) {
	var payload struct {
		FormID      string          `json:"formId"`
		SubjectType string          `json:"subjectType"`
		SubjectID   string          `json:"subjectId"`
		Values      json.RawMessage `json:"values"`
		Status      string          `json:"status"`
		Version     int64           `json:"version"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		return forms.Record{}, err
	}
	payload.FormID = strings.TrimSpace(payload.FormID)
	payload.SubjectType = strings.ToUpper(strings.TrimSpace(payload.SubjectType))
	payload.SubjectID = strings.TrimSpace(payload.SubjectID)
	payload.Status = strings.ToUpper(strings.TrimSpace(payload.Status))
	if !updating && !identifierPattern.MatchString(payload.FormID) {
		return forms.Record{}, errors.New("formId 格式无效")
	}
	if !updating && (payload.SubjectType == "" || len(payload.SubjectType) > 32 || payload.SubjectID == "" || len(payload.SubjectID) > 128) {
		return forms.Record{}, errors.New("subjectType 或 subjectId 格式无效")
	}
	if payload.Status == "" {
		payload.Status = "DRAFT"
	}
	if payload.Status != "DRAFT" && payload.Status != "FINAL" && payload.Status != "VOID" {
		return forms.Record{}, errors.New("记录状态必须为 DRAFT、FINAL 或 VOID")
	}
	if updating && payload.Version <= 0 {
		return forms.Record{}, errors.New("更新记录必须提供有效 version")
	}
	if len(payload.Values) == 0 || len(payload.Values) > jsonLimit || !json.Valid(payload.Values) {
		return forms.Record{}, errors.New("values 必须为不超过 2 MiB 的有效 JSON")
	}
	var object map[string]any
	if err := json.Unmarshal(payload.Values, &object); err != nil {
		return forms.Record{}, errors.New("values 必须为 JSON 对象")
	}
	return forms.Record{
		FormID: payload.FormID, SubjectType: payload.SubjectType, SubjectID: payload.SubjectID,
		Values: payload.Values, Status: payload.Status, Version: payload.Version,
	}, nil
}

// recordQuery 解析动态表单记录筛选与分页参数，并限制单页最多 100 条。
func recordQuery(r *http.Request) (forms.RecordQuery, error) {
	pageNum := int(int64Value(r.URL.Query().Get("pageNum")))
	pageSize := int(int64Value(r.URL.Query().Get("pageSize")))
	if pageNum == 0 {
		pageNum = 1
	}
	if pageSize == 0 {
		pageSize = 20
	}
	if pageNum < 1 || pageSize < 1 || pageSize > 100 {
		return forms.RecordQuery{}, errors.New("pageNum 必须大于 0，pageSize 必须在 1 至 100 之间")
	}
	return forms.RecordQuery{
		FormCode:    strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("formCode"))),
		SubjectType: strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("subjectType"))),
		SubjectID:   strings.TrimSpace(r.URL.Query().Get("subjectId")),
		PageNum:     pageNum, PageSize: pageSize,
	}, nil
}

// recordResponses 逐条把动态表单记录转换为接口响应结构。
func recordResponses(records []forms.Record) []map[string]any {
	result := make([]map[string]any, 0, len(records))
	for _, record := range records {
		result = append(result, recordResponse(record))
	}
	return result
}

// recordResponse 构建记录响应，并保持调用方约定的输入、输出和错误边界。
func recordResponse(record forms.Record) map[string]any {
	var values map[string]any
	_ = json.Unmarshal(record.Values, &values)
	return map[string]any{
		"recordId": record.ID, "projectId": record.ProjectID, "formId": record.FormID, "formCode": record.FormCode,
		"subjectType": record.SubjectType, "subjectId": record.SubjectID, "values": values, "status": record.Status,
		"version": record.Version, "createdBy": record.CreatedBy, "updatedBy": record.UpdatedBy,
		"createdAt": record.CreatedAt, "updatedAt": record.UpdatedAt,
	}
}

// decodeJSON 解码JSON，并保持调用方约定的输入、输出和错误边界。
func decodeJSON(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, jsonLimit+1))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return errors.New("请求体必须为有效 JSON")
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("请求体只能包含一个 JSON 文档")
	}
	return nil
}

// writeError 写入错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "当前数据不在用户可访问范围内")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "NOT_FOUND", fallback)
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "VERSION_CONFLICT", "数据已被其他用户修改，请刷新后重试")
	case errors.Is(err, forms.ErrFormCodeConflict):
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
