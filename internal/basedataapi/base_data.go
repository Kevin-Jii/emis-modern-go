// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：base_data.go
// 功能说明：负责基础数据相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package basedataapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/basedatastore"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
)

const baseDataModuleCode = "MENU_DATA_LIST"

type baseDataTargetRequest struct {
	BusinessID any    `json:"businessId"`
	ModelCode  string `json:"modelCode"`
	Version    any    `json:"version,omitempty"`
}

// registerBaseDataRoutes 注册基础数据相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerBaseDataRoutes(project chi.Router) {
	// GET /base-data/list-condition：查询基础数据列表。
	project.Get("/base-data/list-condition", s.apiProjectBaseDataListCondition)
	// GET /base-data/list：查询基础数据。
	project.Get("/base-data/list", s.apiProjectBaseDataList)
	// GET /base-data/data：查询基础数据。
	project.Get("/base-data/data", s.apiProjectBaseData)
	// POST /base-data/data：创建或提交基础数据。
	project.Post("/base-data/data", s.apiProjectBaseData)
	// PUT /base-data/data：完整更新基础数据。
	project.Put("/base-data/data", s.apiProjectBaseData)
	// DELETE /base-data/data：删除基础数据。
	project.Delete("/base-data/data", s.apiProjectBaseData)
	// POST /base-data/submit-approva：创建或提交基础数据。
	project.Post("/base-data/submit-approva", s.apiProjectBaseDataApproval)
}

// apiProjectBaseDataListCondition 处理基础数据列表接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectBaseDataListCondition(w http.ResponseWriter, r *http.Request) {
	projectID, _, ok := s.baseDataRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	conditions, err := s.store.ListBaseDataConditions(r.Context(), projectID, r.URL.Query().Get("modelCode"))
	if err != nil {
		s.writeBaseDataError(w, err, "查询动态列表条件失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": conditions})
}

// apiProjectBaseDataList 处理基础数据接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectBaseDataList(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.baseDataRequestContext(w, r, authz.PermQuery)
	if !ok {
		return
	}
	query, err := parseBaseDataListQuery(r)
	if err != nil {
		s.writeBaseDataError(w, err, "查询参数无效")
		return
	}
	page, metadata, err := s.store.ListBaseData(r.Context(), projectID, r.URL.Query().Get("modelCode"), user, query)
	if err != nil {
		s.writeBaseDataError(w, err, "查询动态数据列表失败")
		return
	}
	data := map[string]any{
		"modelList": map[string]any{
			"result": page.Rows,
			"page":   map[string]any{"total": page.Total, "pageNum": query.PageNum, "pageSize": query.PageSize},
		},
		"modelInfo": map[string]any{
			"modelName":  metadata.Name,
			"listAuthor": baseDataListAuthor(user, projectID, metadata.ApprovalMode == "EXTERNAL"),
		},
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": data})
}

// apiProjectBaseData 处理基础数据接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectBaseData(w http.ResponseWriter, r *http.Request) {
	permission := baseDataMethodPermission(r.Method)
	if permission == 0 {
		w.Header().Set("Allow", "GET, POST, PUT, DELETE")
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	projectID, user, ok := s.baseDataRequestContext(w, r, permission)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.getProjectBaseData(w, r, projectID, user)
	case http.MethodPost:
		s.createProjectBaseData(w, r, projectID, user)
	case http.MethodPut:
		s.updateProjectBaseData(w, r, projectID, user)
	case http.MethodDelete:
		s.deleteProjectBaseData(w, r, projectID, user)
	}
}

// getProjectBaseData 读取基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Server) getProjectBaseData(w http.ResponseWriter, r *http.Request, projectID int64, user model.User) {
	recordID, err := positiveBaseDataID(r.URL.Query().Get("businessId"))
	if err != nil {
		s.writeBaseDataError(w, err, "businessId 无效")
		return
	}
	value, _, err := s.store.GetBaseData(r.Context(), projectID, r.URL.Query().Get("modelCode"), recordID, user)
	if err != nil {
		s.writeBaseDataError(w, err, "查询动态数据详情失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": value})
}

// createProjectBaseData 创建基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Server) createProjectBaseData(w http.ResponseWriter, r *http.Request, projectID int64, user model.User) {
	payload, err := decodeBaseDataObject(r)
	if err != nil {
		s.writeBaseDataError(w, err, "请求 JSON 无效")
		return
	}
	modelCode, values, _, _, err := baseDataMutationPayload(payload, false)
	if err != nil {
		s.writeBaseDataError(w, err, "动态数据字段无效")
		return
	}
	created, err := s.store.CreateBaseData(r.Context(), projectID, modelCode, user, values, baseDataAuditEvent(r, "create", modelCode, 0))
	if err != nil {
		s.writeBaseDataError(w, err, "创建动态数据失败")
		return
	}
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": created})
}

// updateProjectBaseData 更新基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Server) updateProjectBaseData(w http.ResponseWriter, r *http.Request, projectID int64, user model.User) {
	payload, err := decodeBaseDataObject(r)
	if err != nil {
		s.writeBaseDataError(w, err, "请求 JSON 无效")
		return
	}
	modelCode, values, recordID, version, err := baseDataMutationPayload(payload, true)
	if err != nil {
		s.writeBaseDataError(w, err, "修改必须携带有效 ID 和 version")
		return
	}
	updated, err := s.store.UpdateBaseData(r.Context(), projectID, modelCode, recordID, version, user, values, baseDataAuditEvent(r, "update", modelCode, recordID))
	if err != nil {
		s.writeBaseDataError(w, err, "修改动态数据失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": updated})
}

// deleteProjectBaseData 删除基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Server) deleteProjectBaseData(w http.ResponseWriter, r *http.Request, projectID int64, user model.User) {
	var request baseDataTargetRequest
	if err := decodeStrictJSON(r, &request); err != nil {
		s.writeBaseDataError(w, basedatastore.ErrBaseDataInvalidPayload, err.Error())
		return
	}
	recordID, err := positiveBaseDataAnyID(request.BusinessID)
	if err != nil {
		s.writeBaseDataError(w, err, "businessId 无效")
		return
	}
	version := int64(0)
	if request.Version != nil {
		version, err = positiveBaseDataAnyID(request.Version)
		if err != nil {
			s.writeBaseDataError(w, err, "version 无效")
			return
		}
	}
	if err := s.store.DeleteBaseData(r.Context(), projectID, request.ModelCode, recordID, version, user, baseDataAuditEvent(r, "delete", request.ModelCode, recordID)); err != nil {
		s.writeBaseDataError(w, err, "删除动态数据失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{"businessId": recordID}})
}

// apiProjectBaseDataApproval 处理基础数据接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectBaseDataApproval(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.baseDataRequestContext(w, r, authz.PermApprove)
	if !ok {
		return
	}
	var request baseDataTargetRequest
	if err := decodeStrictJSON(r, &request); err != nil {
		s.writeBaseDataError(w, basedatastore.ErrBaseDataInvalidPayload, err.Error())
		return
	}
	recordID, err := positiveBaseDataAnyID(request.BusinessID)
	if err != nil {
		s.writeBaseDataError(w, err, "businessId 无效")
		return
	}
	metadata, err := s.store.BaseDataApprovalTarget(r.Context(), projectID, request.ModelCode, recordID, user)
	if errors.Is(err, basedatastore.ErrBaseDataApprovalUnavailable) {
		s.writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"code": http.StatusServiceUnavailable, "message": "外部审批服务未接入，当前记录未提交",
			"msg": "外部审批服务未接入，当前记录未提交", "errorCode": "EXTERNAL_APPROVAL_UNAVAILABLE",
			"dependency": metadata.ApprovalDependency,
		})
		return
	}
	if err != nil {
		s.writeBaseDataError(w, err, "校验审批目标失败")
		return
	}
}

// baseDataRequestContext 执行基础数据请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) baseDataRequestContext(w http.ResponseWriter, r *http.Request, permission uint64) (int64, model.User, bool) {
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
	if !s.requireBaseDataPermission(w, user, projectID, permission) {
		return 0, model.User{}, false
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "基础数据存储不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requireBaseDataPermission 校验并取得基础数据权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireBaseDataPermission(w http.ResponseWriter, user model.User, projectID int64, permission uint64) bool {
	if authz.HasBusinessPermission(user, projectID, baseDataModuleCode, permission) {
		return true
	}
	code := authz.BusinessCode(projectID, baseDataModuleCode, authz.PermissionMaskCode(permission))
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有该项目动态基础数据操作权限", "msg": "没有该项目动态基础数据操作权限",
		"errorCode": "PERMISSION_DENIED", "projectId": projectID, "permission": code,
	})
	return false
}

// baseDataMethodPermission 执行基础数据权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func baseDataMethodPermission(method string) uint64 {
	switch method {
	case http.MethodGet:
		return authz.PermQuery
	case http.MethodPost:
		return authz.PermCreate
	case http.MethodPut:
		return authz.PermUpdate
	case http.MethodDelete:
		return authz.PermDelete
	default:
		return 0
	}
}

// baseDataListAuthor 执行基础数据列表，并保持调用方约定的输入、输出和错误边界。
func baseDataListAuthor(user model.User, projectID int64, approvalEnabled bool) []int {
	result := make([]int, 0, 6)
	for _, permission := range []struct {
		author  int
		bit     uint64
		enabled bool
	}{
		{author: 1, bit: authz.PermCreate, enabled: true},
		{author: 2, bit: authz.PermUpdate, enabled: true},
		{author: 3, bit: authz.PermQuery, enabled: true},
		{author: 4, bit: authz.PermDelete, enabled: true},
		{author: 5, bit: authz.PermApprove, enabled: approvalEnabled},
		{author: 6, bit: authz.PermExport, enabled: true},
	} {
		if permission.enabled && authz.HasBusinessPermission(user, projectID, baseDataModuleCode, permission.bit) {
			result = append(result, permission.author)
		}
	}
	return result
}

// parseBaseDataListQuery 解析基础数据列表查询，并保持调用方约定的输入、输出和错误边界。
func parseBaseDataListQuery(r *http.Request) (model.BaseDataListQuery, error) {
	query := model.BaseDataListQuery{Conditions: map[string]string{}, IsNeedPage: true, PageNum: 1, PageSize: 20}
	conditions := strings.TrimSpace(r.URL.Query().Get("conditions"))
	if len(conditions) > 64<<10 {
		return model.BaseDataListQuery{}, basedatastore.ErrBaseDataInvalidConditions
	}
	if conditions != "" {
		if err := json.Unmarshal([]byte(conditions), &query.Conditions); err != nil || query.Conditions == nil {
			return model.BaseDataListQuery{}, basedatastore.ErrBaseDataInvalidConditions
		}
	}
	if value := strings.TrimSpace(r.URL.Query().Get("isNeedPage")); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return model.BaseDataListQuery{}, basedatastore.ErrBaseDataInvalidConditions
		}
		query.IsNeedPage = parsed
	}
	var err error
	if value := strings.TrimSpace(r.URL.Query().Get("pageNum")); value != "" {
		query.PageNum, err = strconv.Atoi(value)
		if err != nil {
			return model.BaseDataListQuery{}, basedatastore.ErrBaseDataInvalidConditions
		}
	}
	if value := strings.TrimSpace(r.URL.Query().Get("pageSize")); value != "" {
		query.PageSize, err = strconv.Atoi(value)
		if err != nil {
			return model.BaseDataListQuery{}, basedatastore.ErrBaseDataInvalidConditions
		}
	}
	if query.PageNum <= 0 || query.PageSize <= 0 || query.PageSize > 200 {
		return model.BaseDataListQuery{}, basedatastore.ErrBaseDataInvalidConditions
	}
	return query, nil
}

// decodeBaseDataObject 解码基础数据，并保持调用方约定的输入、输出和错误边界。
func decodeBaseDataObject(r *http.Request) (map[string]any, error) {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.UseNumber()
	var payload map[string]any
	if err := decoder.Decode(&payload); err != nil || payload == nil {
		return nil, basedatastore.ErrBaseDataInvalidPayload
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, basedatastore.ErrBaseDataInvalidPayload
	}
	return payload, nil
}

// baseDataMutationPayload 构建基础数据变更，并保持调用方约定的输入、输出和错误边界。
func baseDataMutationPayload(payload map[string]any, requireIdentity bool) (string, map[string]any, int64, int64, error) {
	modelValue, ok := payload["modelCode"]
	if !ok {
		modelValue = payload["model_code"]
	}
	modelCode, ok := modelValue.(string)
	if !ok || strings.TrimSpace(modelCode) == "" {
		return "", nil, 0, 0, basedatastore.ErrBaseDataInvalidPayload
	}
	recordID, version := int64(0), int64(0)
	if requireIdentity {
		idValue, idExists := payload["ID"]
		if !idExists {
			idValue = payload["id"]
		}
		var err error
		recordID, err = positiveBaseDataAnyID(idValue)
		if err != nil {
			return "", nil, 0, 0, err
		}
		version, err = positiveBaseDataAnyID(payload["version"])
		if err != nil {
			return "", nil, 0, 0, err
		}
	}
	values := make(map[string]any, len(payload))
	for key, value := range payload {
		switch key {
		case "modelCode", "model_code", "ID", "id", "ROW_ID", "state", "version", "createdAt", "updatedAt":
			continue
		default:
			values[key] = value
		}
	}
	return strings.TrimSpace(modelCode), values, recordID, version, nil
}

// positiveBaseDataID 执行基础数据标识，并保持调用方约定的输入、输出和错误边界。
func positiveBaseDataID(value string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, basedatastore.ErrBaseDataInvalidPayload
	}
	return parsed, nil
}

// positiveBaseDataAnyID 执行基础数据标识，并保持调用方约定的输入、输出和错误边界。
func positiveBaseDataAnyID(value any) (int64, error) {
	switch item := value.(type) {
	case json.Number:
		parsed, err := item.Int64()
		if err == nil && parsed > 0 {
			return parsed, nil
		}
	case string:
		return positiveBaseDataID(item)
	case float64:
		if item > 0 && item == math.Trunc(item) && item <= math.MaxInt64 {
			return int64(item), nil
		}
	case int64:
		if item > 0 {
			return item, nil
		}
	case int:
		if item > 0 {
			return int64(item), nil
		}
	}
	return 0, basedatastore.ErrBaseDataInvalidPayload
}

// baseDataAuditEvent 执行基础数据审计事件，并保持调用方约定的输入、输出和错误边界。
func baseDataAuditEvent(r *http.Request, action, modelCode string, recordID int64) model.BaseDataAuditEvent {
	detail := fmt.Sprintf("%s 动态基础数据模型 %s", action, modelCode)
	if recordID > 0 {
		detail = fmt.Sprintf("%s 动态基础数据模型 %s 的记录 %d", action, modelCode, recordID)
	}
	return model.BaseDataAuditEvent{Module: baseDataModuleCode, Action: action, Method: r.Method, Path: r.URL.Path, Detail: detail, IP: r.RemoteAddr}
}

// writeBaseDataError 写入基础数据错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeBaseDataError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, basedatastore.ErrBaseDataInvalidModelCode):
		s.writeAPIError(w, http.StatusBadRequest, "INVALID_MODEL_CODE", "modelCode 格式无效")
	case errors.Is(err, basedatastore.ErrBaseDataInvalidConditions):
		s.writeAPIError(w, http.StatusBadRequest, "INVALID_LIST_CONDITIONS", "列表条件、分页参数或条件字段无效")
	case errors.Is(err, basedatastore.ErrBaseDataInvalidPayload):
		s.writeAPIError(w, http.StatusBadRequest, "INVALID_BASE_DATA_PAYLOAD", fallback)
	case errors.Is(err, basedatastore.ErrBaseDataInvalidMetadata):
		s.writeAPIError(w, http.StatusInternalServerError, "INVALID_BASE_DATA_METADATA", "动态数据模型元数据配置无效")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他用户修改，请刷新后重试")
	case errors.Is(err, basedatastore.ErrBaseDataRecordNotEditable):
		s.writeAPIError(w, http.StatusConflict, "RECORD_NOT_EDITABLE", "审批中的记录不能修改或删除")
	case errors.Is(err, basedatastore.ErrBaseDataApprovalNotConfigured):
		s.writeAPIError(w, http.StatusConflict, "APPROVAL_NOT_CONFIGURED", "该动态数据模型未配置审批流程")
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "动态数据记录不在当前数据权限范围内")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "动态数据模型或记录不存在")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}
