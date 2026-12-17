// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：registration_edit.go
// 功能说明：负责登记编辑相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package registrationapi

import (
	"bytes"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/registrationstore"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// registerRegistrationEditRoutes 注册登记编辑相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerRegistrationEditRoutes(project chi.Router) {
	// GET /pre-triage/empbyempseq：查询登记编辑详情。
	project.Get("/pre-triage/empbyempseq", s.apiRegistrationEditDetail)
	// GET /pre-triage/yyfz-dictionary-info-list：查询登记编辑字典。
	project.Get("/pre-triage/yyfz-dictionary-info-list", s.apiRegistrationEditDictionaries)
	// GET /rescue-observation/emis-bed-inf-by-type-code：查询登记编辑床位。
	project.Get("/rescue-observation/emis-bed-inf-by-type-code", s.apiRegistrationEditBeds)
	// PUT /registrations/emg-info：更新登记编辑。
	project.Put("/registrations/emg-info", s.apiRegistrationEditUpdate)
	// GET /registrations/base-org-depart-list-by-page：查询登记编辑部门。
	project.Get("/registrations/base-org-depart-list-by-page", s.apiRegistrationEditDepartments)
	// GET /registrations/sql-info-by-emg-seq：查询登记编辑去向。
	project.Get("/registrations/sql-info-by-emg-seq", s.apiRegistrationEditOutcomes)
	// PUT /registrations/sql-info-by-emg-seq：完整更新登记编辑去向。
	project.Put("/registrations/sql-info-by-emg-seq", s.apiRegistrationEditOutcomes)
	// DELETE /registrations/sql-info-by-emg-seq：删除登记编辑去向。
	project.Delete("/registrations/sql-info-by-emg-seq", s.apiRegistrationEditOutcomes)
	// DELETE /registrations/del-by-id：删除登记编辑去向。
	project.Delete("/registrations/del-by-id", s.apiRegistrationEditOutcomes)
}

// apiRegistrationEditDetail 处理登记编辑详情接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationEditDetail(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.registrationEditRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	emgSeq, err := registrationEditPositiveInt64(r.URL.Query().Get("emgSeq"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "emgSeq 必须是有效的患者就诊序号")
		return
	}
	detail, err := s.store.GetRegistrationEditDetail(r.Context(), projectID, emgSeq, user)
	if err != nil {
		s.writeRegistrationEditError(w, err, "查询患者登记详情失败")
		return
	}
	data := detail.APIData()
	data["permissions"] = registrationEditPermissions(user, projectID)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": data})
}

// apiRegistrationEditDictionaries 处理登记编辑字典接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationEditDictionaries(w http.ResponseWriter, r *http.Request) {
	projectID, _, ok := s.registrationEditRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	typeCode := strings.TrimSpace(r.URL.Query().Get("type"))
	if typeCode == "" {
		typeCode = strings.TrimSpace(r.URL.Query().Get("typeCode"))
	}
	result, err := s.store.ListRegistrationEditDictionaries(r.Context(), projectID, typeCode)
	if err != nil {
		s.writeRegistrationEditError(w, err, "查询登记字典失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": result})
}

// apiRegistrationEditBeds 处理登记编辑床位接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationEditBeds(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.registrationEditRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	emgSeq, err := registrationEditPositiveInt64(r.URL.Query().Get("emgSeq"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "emgSeq 必须是有效的患者就诊序号")
		return
	}
	beds, err := s.store.ListRegistrationEditBeds(r.Context(), projectID, emgSeq,
		strings.TrimSpace(r.URL.Query().Get("typeCode")), user)
	if err != nil {
		s.writeRegistrationEditError(w, err, "查询床位列表失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": beds})
}

// apiRegistrationEditUpdate 处理登记编辑接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationEditUpdate(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.registrationEditRequestContext(w, r, authz.PermUpdate)
	if !ok {
		return
	}
	input, err := decodeRegistrationEditInput(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := model.ValidateRegistrationEditInput(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	detail, err := s.store.UpdateRegistrationEditAudited(r.Context(), projectID, user, input,
		registrationEditAuditEvent(r, "update", fmt.Sprintf("更新患者登记 %d", input.EmgSeq)))
	if err != nil {
		s.writeRegistrationEditError(w, err, "更新患者登记失败")
		return
	}
	data := detail.APIData()
	data["permissions"] = registrationEditPermissions(user, projectID)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": data})
}

// apiRegistrationEditDepartments 处理登记编辑部门接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationEditDepartments(w http.ResponseWriter, r *http.Request) {
	projectID, _, ok := s.registrationEditRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	pageNum, err := registrationEditPositiveQuery(r.URL.Query().Get("pageNum"), 1)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pageNum 无效")
		return
	}
	pageSize, err := registrationEditPositiveQuery(r.URL.Query().Get("pageSize"), 15)
	if err != nil || pageSize > 100 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pageSize 必须在 1 至 100 之间")
		return
	}
	condition := strings.TrimSpace(r.URL.Query().Get("condition"))
	if len(condition) > 100 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "condition 长度不能超过 100")
		return
	}
	page, err := s.store.ListRegistrationEditDepartments(r.Context(), projectID, condition, pageNum, pageSize)
	if err != nil {
		s.writeRegistrationEditError(w, err, "查询部门列表失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": page.Rows,
		"page": map[string]any{"total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize},
	})
}

// apiRegistrationEditOutcomes 处理登记编辑去向接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationEditOutcomes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.apiRegistrationEditOutcomeList(w, r)
	case http.MethodPut:
		s.apiRegistrationEditOutcomeUpdate(w, r)
	case http.MethodDelete:
		s.apiRegistrationEditOutcomeDelete(w, r)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
	}
}

// apiRegistrationEditOutcomeList 处理登记编辑去向接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationEditOutcomeList(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.registrationEditRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	emgSeq, err := registrationEditPositiveInt64(r.URL.Query().Get("emgSeq"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "emgSeq 必须是有效的患者就诊序号")
		return
	}
	outcomes, err := s.store.ListRegistrationEditOutcomes(r.Context(), projectID, emgSeq, user)
	if err != nil {
		s.writeRegistrationEditError(w, err, "查询转归记录失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": outcomes})
}

// apiRegistrationEditOutcomeUpdate 处理登记编辑去向接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationEditOutcomeUpdate(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.registrationEditRequestContext(w, r, authz.PermUpdate)
	if !ok {
		return
	}
	input, err := decodeRegistrationEditOutcomeInput(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := model.ValidateRegistrationEditOutcomeInput(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	outcome, err := s.store.UpdateRegistrationEditOutcomeTimeAudited(r.Context(), projectID, user, input,
		registrationEditAuditEvent(r, "update", fmt.Sprintf("更新转归记录 %d 的时间", input.SQLSeq)))
	if err != nil {
		s.writeRegistrationEditError(w, err, "更新转归时间失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": outcome})
}

// apiRegistrationEditOutcomeDelete 处理登记编辑去向接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiRegistrationEditOutcomeDelete(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.registrationEditRequestContext(w, r, authz.PermDelete)
	if !ok {
		return
	}
	sqlSeq, err := registrationEditPositiveInt64(r.URL.Query().Get("sqlSeq"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "sqlSeq 必须是有效的转归记录 ID")
		return
	}
	version, err := apihelper.RequiredVersion(r)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 version")
		return
	}
	if err := s.store.DeleteRegistrationEditOutcomeAudited(r.Context(), projectID, sqlSeq, version, user,
		registrationEditAuditEvent(r, "delete", fmt.Sprintf("删除转归记录 %d", sqlSeq))); err != nil {
		s.writeRegistrationEditError(w, err, "删除转归记录失败")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// registrationEditRequestContext 执行登记编辑请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) registrationEditRequestContext(w http.ResponseWriter, r *http.Request, permission uint64) (int64, model.User, bool) {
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
	if !s.requireRegistrationEditPermission(w, user, projectID, permission) {
		return 0, model.User{}, false
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "登记编辑数据存储不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requireRegistrationEditPermission 校验并取得登记编辑权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireRegistrationEditPermission(w http.ResponseWriter, user model.User, projectID int64, permission uint64) bool {
	if authz.HasBusinessPermission(user, projectID, model.RegistrationEditPermissionModule, permission) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有登记编辑模块的操作权限", "msg": "没有登记编辑模块的操作权限",
		"errorCode": "PERMISSION_DENIED", "projectId": projectID,
		"permission": authz.BusinessCode(projectID, model.RegistrationEditPermissionModule, authz.PermissionMaskCode(permission)),
	})
	return false
}

// registrationEditPermissions 执行登记编辑权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func registrationEditPermissions(user model.User, projectID int64) model.RegistrationEditPermissionSet {
	return model.RegistrationEditPermissionSet{
		Query:  authz.HasBusinessPermission(user, projectID, model.RegistrationEditPermissionModule, authz.PermQuery),
		Update: authz.HasBusinessPermission(user, projectID, model.RegistrationEditPermissionModule, authz.PermUpdate),
		Delete: authz.HasBusinessPermission(user, projectID, model.RegistrationEditPermissionModule, authz.PermDelete),
	}
}

// registrationEditAuditEvent 执行登记编辑审计事件，并保持调用方约定的输入、输出和错误边界。
func registrationEditAuditEvent(r *http.Request, action, detail string) model.RegistrationEditAuditEvent {
	return model.RegistrationEditAuditEvent{
		Module: model.RegistrationEditPermissionModule, Action: action, Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail,
	}
}

// writeRegistrationEditError 写入登记编辑错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeRegistrationEditError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他用户修改，请刷新后重试")
	case errors.Is(err, registrationstore.ErrRegistrationEditOutcomePatientMismatch):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "转归记录不能变更所属患者")
	case errors.Is(err, registrationstore.ErrRegistrationEditDictionaryType), errors.Is(err, registrationstore.ErrRegistrationEditBedType):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "患者或转归记录不在当前数据权限范围内")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "患者或转归记录不存在")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}

// decodeRegistrationEditInput 解码登记编辑输入，并保持调用方约定的输入、输出和错误边界。
func decodeRegistrationEditInput(r *http.Request) (model.RegistrationEditInput, error) {
	raw, err := decodeRegistrationEditRawObject(r)
	if err != nil {
		return model.RegistrationEditInput{}, err
	}
	input := model.RegistrationEditInput{Fields: map[string]any{}}
	if value, ok := raw["emgSeq"]; ok {
		input.EmgSeq, err = registrationEditRawInt64(value)
		if err != nil {
			return model.RegistrationEditInput{}, errors.New("emgSeq 必须是整数")
		}
	}
	if value, ok := raw["version"]; ok {
		input.Version, err = registrationEditRawInt64(value)
		if err != nil {
			return model.RegistrationEditInput{}, errors.New("version 必须是整数")
		}
	}
	if value, ok := raw["fields"]; ok {
		fields, fieldsErr := registrationEditRawMap(value)
		if fieldsErr != nil {
			return model.RegistrationEditInput{}, errors.New("fields 必须是 JSON 对象")
		}
		input.Fields = fields
	}
	for key, value := range raw {
		if key == "emgSeq" || key == "version" || key == "fields" {
			continue
		}
		if _, exists := input.Fields[key]; exists {
			return model.RegistrationEditInput{}, fmt.Errorf("字段 %s 重复", key)
		}
		decoded, decodeErr := registrationEditRawValue(value)
		if decodeErr != nil {
			return model.RegistrationEditInput{}, fmt.Errorf("字段 %s 的 JSON 值无效", key)
		}
		input.Fields[key] = decoded
	}
	return input, nil
}

// decodeRegistrationEditOutcomeInput 解码登记编辑去向输入，并保持调用方约定的输入、输出和错误边界。
func decodeRegistrationEditOutcomeInput(r *http.Request) (model.RegistrationEditOutcomeInput, error) {
	raw, err := decodeRegistrationEditRawObject(r)
	if err != nil {
		return model.RegistrationEditOutcomeInput{}, err
	}
	var input model.RegistrationEditOutcomeInput
	for key, target := range map[string]*int64{"sqlSeq": &input.SQLSeq, "emgSeq": &input.EmgSeq, "version": &input.Version} {
		value, ok := raw[key]
		if !ok {
			continue
		}
		parsed, parseErr := registrationEditRawInt64(value)
		if parseErr != nil {
			return model.RegistrationEditOutcomeInput{}, fmt.Errorf("%s 必须是整数", key)
		}
		*target = parsed
	}
	if value, ok := raw["sqlDat"]; ok {
		if err := json.Unmarshal(value, &input.SQLDat); err != nil {
			return model.RegistrationEditOutcomeInput{}, errors.New("sqlDat 必须是字符串")
		}
	}
	return input, nil
}

// decodeRegistrationEditRawObject 解码登记编辑，并保持调用方约定的输入、输出和错误边界。
func decodeRegistrationEditRawObject(r *http.Request) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(io.LimitReader(r.Body, (512<<10)+1))
	decoder.UseNumber()
	var raw map[string]json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return nil, errors.New("请求体必须是有效的 JSON 对象")
	}
	if raw == nil {
		return nil, errors.New("请求体必须是 JSON 对象")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("请求体只能包含一个 JSON 对象")
	}
	return raw, nil
}

// registrationEditRawValue 执行登记编辑，并保持调用方约定的输入、输出和错误边界。
func registrationEditRawValue(raw json.RawMessage) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}

// registrationEditRawMap 执行登记编辑，并保持调用方约定的输入、输出和错误边界。
func registrationEditRawMap(raw json.RawMessage) (map[string]any, error) {
	value, err := registrationEditRawValue(raw)
	if err != nil {
		return nil, err
	}
	result, ok := value.(map[string]any)
	if !ok || result == nil {
		return nil, errors.New("not an object")
	}
	return result, nil
}

// registrationEditRawInt64 执行登记编辑，并保持调用方约定的输入、输出和错误边界。
func registrationEditRawInt64(raw json.RawMessage) (int64, error) {
	value, err := registrationEditRawValue(raw)
	if err != nil {
		return 0, err
	}
	switch typed := value.(type) {
	case json.Number:
		return typed.Int64()
	case string:
		return strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
	default:
		return 0, errors.New("not an integer")
	}
}

// registrationEditPositiveInt64 执行登记编辑，并保持调用方约定的输入、输出和错误边界。
func registrationEditPositiveInt64(value string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return parsed, nil
}

// registrationEditPositiveQuery 执行登记编辑查询，并保持调用方约定的输入、输出和错误边界。
func registrationEditPositiveQuery(value string, fallback int) (int, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return parsed, nil
}
