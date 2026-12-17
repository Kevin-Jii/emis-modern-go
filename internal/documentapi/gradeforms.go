// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：gradeforms.go
// 功能说明：负责评分表相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package documentapi

import (
	"bytes"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/documentstore"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// registerGradeformsRoutes 注册评分表相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerGradeformsRoutes(project chi.Router) {
	// 路由 /gradeforms/{formType}：由评分表处理，并按请求方法分派查询或变更操作。
	project.Handle("/gradeforms/{formType}", http.HandlerFunc(s.apiProjectGradeforms))
	// 路由 /gradeforms/{formType}/{recordId}：由评分表处理，并按请求方法分派查询或变更操作。
	project.Handle("/gradeforms/{formType}/{recordId}", http.HandlerFunc(s.apiProjectGradeforms))
}

// apiProjectGradeforms 处理评分表接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectGradeforms(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.gradeformRequestContext(w, r)
	if !ok {
		return
	}
	formType := strings.TrimSpace(chi.URLParam(r, "formType"))
	if !model.ValidGradeformType(formType) {
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "评分表类型不存在")
		return
	}
	recordID, err := apihelper.OptionalPositiveID(chi.URLParam(r, "recordId"))
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "记录 ID 无效")
		return
	}
	if !gradeformMethodAllowed(recordID, r.Method) {
		if recordID > 0 {
			w.Header().Set("Allow", "GET, PUT, DELETE")
		} else {
			w.Header().Set("Allow", "GET, POST")
		}
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireGradeformPermission(w, user, projectID, gradeformMethodPermission(r.Method)) {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "评分评估数据存储不可用")
		return
	}

	switch {
	case recordID == 0 && r.Method == http.MethodGet:
		emgSeq, err := positiveGradeformInt64(r.URL.Query().Get("emgSeq"))
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "emgSeq 必须是有效的患者就诊序号")
			return
		}
		pageNum, err := apihelper.OptionalPositiveQuery(r.URL.Query().Get("pageNum"), 1)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pageNum 无效")
			return
		}
		pageSize, err := apihelper.OptionalPositiveQuery(r.URL.Query().Get("pageSize"), 20)
		if err != nil || pageSize > 100 {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "pageSize 必须在 1 至 100 之间")
			return
		}
		assessmentKind, err := gradeformAssessmentKindQuery(formType, r.URL.Query().Get("assessmentKind"))
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		page, err := s.store.ListGradeforms(r.Context(), projectID, user, model.GradeformQuery{
			FormType: formType, AssessmentKind: assessmentKind,
			EmgSeq: emgSeq, PageNum: pageNum, PageSize: pageSize,
		})
		if err != nil {
			s.writeGradeformError(w, err, "查询评分评估记录失败")
			return
		}
		rows := make([]map[string]any, 0, len(page.Rows))
		for _, record := range page.Rows {
			rows = append(rows, record.APIRecord())
		}
		s.writeJSON(w, http.StatusOK, map[string]any{
			"code": 200, "message": "success",
			"data": map[string]any{
				"rows": rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize,
				"permissions": gradeformPermissions(user, projectID),
			},
			"page": map[string]any{"total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize},
		})
	case recordID > 0 && r.Method == http.MethodGet:
		record, err := s.store.GetGradeform(r.Context(), projectID, formType, recordID, user)
		if err != nil {
			s.writeGradeformError(w, err, "查询评分评估记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": record.APIRecord()})
	case recordID == 0 && r.Method == http.MethodPost:
		input, err := decodeGradeformInput(r, formType, 0)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		if err := model.ValidateGradeformInput(formType, input, true); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		record, err := s.store.CreateGradeformAudited(r.Context(), projectID, formType, user, input,
			gradeformAuditEvent(r, "create", "创建评分评估记录"))
		if err != nil {
			s.writeGradeformError(w, err, "创建评分评估记录失败")
			return
		}
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": record.APIRecord()})
	case recordID > 0 && r.Method == http.MethodPut:
		input, err := decodeGradeformInput(r, formType, recordID)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		if err := model.ValidateGradeformInput(formType, input, false); err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
			return
		}
		record, err := s.store.UpdateGradeformAudited(r.Context(), projectID, formType, recordID, user, input,
			gradeformAuditEvent(r, "update", fmt.Sprintf("更新评分评估记录 %d", recordID)))
		if err != nil {
			s.writeGradeformError(w, err, "更新评分评估记录失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": record.APIRecord()})
	case recordID > 0 && r.Method == http.MethodDelete:
		version, err := apihelper.RequiredVersion(r)
		if err != nil {
			s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "删除必须携带有效 version")
			return
		}
		if err := s.store.DeleteGradeformAudited(r.Context(), projectID, formType, recordID, version, user,
			gradeformAuditEvent(r, "delete", fmt.Sprintf("删除评分评估记录 %d", recordID))); err != nil {
			s.writeGradeformError(w, err, "删除评分评估记录失败")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// gradeformRequestContext 执行评分表请求上下文，并保持调用方约定的输入、输出和错误边界。
func (s *Server) gradeformRequestContext(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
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

// requireGradeformPermission 校验并取得评分表权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireGradeformPermission(w http.ResponseWriter, user model.User, projectID int64, permission uint64) bool {
	if authz.HasBusinessPermission(user, projectID, model.GradeformsPermissionModule, permission) {
		return true
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有当前评分评估菜单的操作权限")
	return false
}

// gradeformPermissions 执行评分表权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func gradeformPermissions(user model.User, projectID int64) model.GradeformPermissionSet {
	return model.GradeformPermissionSet{
		Query:  authz.HasBusinessPermission(user, projectID, model.GradeformsPermissionModule, authz.PermQuery),
		Create: authz.HasBusinessPermission(user, projectID, model.GradeformsPermissionModule, authz.PermCreate),
		Update: authz.HasBusinessPermission(user, projectID, model.GradeformsPermissionModule, authz.PermUpdate),
		Delete: authz.HasBusinessPermission(user, projectID, model.GradeformsPermissionModule, authz.PermDelete),
	}
}

// gradeformMethodPermission 执行评分表权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func gradeformMethodPermission(method string) uint64 {
	switch method {
	case http.MethodPost:
		return authz.PermCreate
	case http.MethodPut:
		return authz.PermUpdate
	case http.MethodDelete:
		return authz.PermDelete
	default:
		return authz.PermQuery
	}
}

// gradeformMethodAllowed 执行评分表，并保持调用方约定的输入、输出和错误边界。
func gradeformMethodAllowed(recordID int64, method string) bool {
	if recordID > 0 {
		return method == http.MethodGet || method == http.MethodPut || method == http.MethodDelete
	}
	return method == http.MethodGet || method == http.MethodPost
}

// gradeformAuditEvent 执行评分表审计事件，并保持调用方约定的输入、输出和错误边界。
func gradeformAuditEvent(r *http.Request, action, detail string) model.GradeformAuditEvent {
	return model.GradeformAuditEvent{
		Module: model.GradeformsPermissionModule, Action: action, Method: r.Method,
		Path: r.URL.Path, IP: r.RemoteAddr, Detail: detail,
	}
}

// writeGradeformError 写入评分表错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeGradeformError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "记录已被其他用户修改，请刷新后重试")
	case errors.Is(err, documentstore.ErrGradeformPatientMismatch):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "评分评估记录不能变更所属患者")
	case errors.Is(err, documentstore.ErrGradeformAssessmentMismatch):
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "评分评估记录不能变更所属量表类型")
	case errors.Is(err, domainerr.ErrAccessDenied):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "记录不在当前数据权限范围内")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "患者或评分评估记录不存在，或不在当前数据权限范围内")
	default:
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", fallback)
	}
}

// decodeGradeformInput 解码评分表输入，并保持调用方约定的输入、输出和错误边界。
func decodeGradeformInput(r *http.Request, formType string, recordID int64) (model.GradeformInput, error) {
	decoder := json.NewDecoder(io.LimitReader(r.Body, (1<<20)+1))
	var payload map[string]json.RawMessage
	if err := decoder.Decode(&payload); err != nil {
		return model.GradeformInput{}, fmt.Errorf("请求 JSON 无效: %w", err)
	}
	if payload == nil {
		return model.GradeformInput{}, errors.New("请求体必须是 JSON 对象")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return model.GradeformInput{}, errors.New("请求体只能包含一个 JSON 对象")
	}
	input := model.GradeformInput{Fields: map[string]any{}}
	for key, raw := range payload {
		switch key {
		case "emgSeq", "emgSeqStr":
			value, err := gradeformRawInt64(raw)
			if err != nil || value <= 0 {
				return model.GradeformInput{}, errors.New("emgSeq 必须是有效的患者就诊序号")
			}
			if input.EmgSeq != 0 && input.EmgSeq != value {
				return model.GradeformInput{}, errors.New("emgSeq 与 emgSeqStr 不一致")
			}
			input.EmgSeq = value
		case "version":
			value, err := gradeformRawInt64(raw)
			if err != nil {
				return model.GradeformInput{}, errors.New("version 无效")
			}
			input.Version = value
		case "fields":
			fields, err := gradeformRawObject(raw)
			if err != nil {
				return model.GradeformInput{}, errors.New("fields 必须是 JSON 对象")
			}
			for field, value := range fields {
				if _, exists := input.Fields[field]; exists {
					return model.GradeformInput{}, fmt.Errorf("字段 %s 重复", field)
				}
				input.Fields[field] = value
			}
		case "formType":
			var value string
			if err := json.Unmarshal(raw, &value); err != nil || value != formType {
				return model.GradeformInput{}, errors.New("formType 与请求路径不一致")
			}
		case "recordId", "id", "xtpgSeq", "pgId", "gcsSeq":
			value, err := gradeformRawInt64(raw)
			if err != nil {
				return model.GradeformInput{}, fmt.Errorf("%s 无效", key)
			}
			if value > 0 && value != recordID {
				return model.GradeformInput{}, fmt.Errorf("%s 与请求路径不一致", key)
			}
		case "projectId", "departmentId", "ownerUserId", "status", "createTime", "updateTime":
			return model.GradeformInput{}, fmt.Errorf("字段 %s 由服务端管理", key)
		default:
			value, err := gradeformRawValue(raw)
			if err != nil {
				return model.GradeformInput{}, fmt.Errorf("字段 %s 的 JSON 值无效", key)
			}
			if _, exists := input.Fields[key]; exists {
				return model.GradeformInput{}, fmt.Errorf("字段 %s 重复", key)
			}
			input.Fields[key] = value
		}
	}
	return input, nil
}

// gradeformRawObject 执行评分表，并保持调用方约定的输入、输出和错误边界。
func gradeformRawObject(raw json.RawMessage) (map[string]any, error) {
	value, err := gradeformRawValue(raw)
	if err != nil {
		return nil, err
	}
	object, ok := value.(map[string]any)
	if !ok || object == nil {
		return nil, errors.New("not an object")
	}
	return object, nil
}

// gradeformRawValue 执行评分表，并保持调用方约定的输入、输出和错误边界。
func gradeformRawValue(raw json.RawMessage) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}

// gradeformRawInt64 执行评分表，并保持调用方约定的输入、输出和错误边界。
func gradeformRawInt64(raw json.RawMessage) (int64, error) {
	value, err := gradeformRawValue(raw)
	if err != nil {
		return 0, err
	}
	switch typed := value.(type) {
	case json.Number:
		return typed.Int64()
	case string:
		if strings.TrimSpace(typed) == "" {
			return 0, nil
		}
		return strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
	case nil:
		return 0, nil
	default:
		return 0, errors.New("not an integer")
	}
}

// positiveGradeformInt64 执行评分表，并保持调用方约定的输入、输出和错误边界。
func positiveGradeformInt64(value string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return parsed, nil
}

// gradeformAssessmentKindQuery 执行评分表评估查询，并保持调用方约定的输入、输出和错误边界。
func gradeformAssessmentKindQuery(formType, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if formType != model.GradeformSysAssess {
		return "", errors.New("assessmentKind 仅适用于 sys-assess")
	}
	if !model.ValidGradeformAssessmentKind(value) {
		return "", errors.New("assessmentKind 不在允许的量表契约内")
	}
	return value, nil
}
