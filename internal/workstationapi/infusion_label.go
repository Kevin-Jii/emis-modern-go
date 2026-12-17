// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：infusion_label.go
// 功能说明：负责输液标签相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package workstationapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/infusionlabel"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
	"strings"
)

// apiProjectInfusionLabels 处理输液标签接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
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

// apiProjectInfusionLabelSort 处理输液标签接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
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

// apiProjectInfusionLabelPrintJobs 处理输液标签打印任务接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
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

// infusionLabelContext 执行输液标签上下文，并保持调用方约定的输入、输出和错误边界。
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

// infusionLabelQuery 执行输液标签查询，并保持调用方约定的输入、输出和错误边界。
func infusionLabelQuery(r *http.Request) (infusionlabel.Query, error) {
	values := r.URL.Query()
	pageNumber, err := apihelper.OptionalPositiveQuery(values.Get("pageNum"), 1)
	if err != nil {
		return infusionlabel.Query{}, errors.New("pageNum 无效")
	}
	pageSize, err := apihelper.OptionalPositiveQuery(values.Get("pageSize"), 15)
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

// infusionLabelAuditEvent 执行输液标签审计事件，并保持调用方约定的输入、输出和错误边界。
func infusionLabelAuditEvent(r *http.Request, action, detail string) infusionlabel.AuditEvent {
	return infusionlabel.AuditEvent{
		Module: infusionlabel.ModuleCode, Action: action, Method: r.Method,
		Path: r.URL.Path, Detail: detail, IP: r.RemoteAddr,
	}
}

// writeInfusionLabelError 写入输液标签错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeInfusionLabelError(w http.ResponseWriter, err error, fallback string) {
	var externalErr *integration.Error
	switch {
	case errors.As(err, &externalErr):
		apihelper.WriteExternalError(w, err)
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
