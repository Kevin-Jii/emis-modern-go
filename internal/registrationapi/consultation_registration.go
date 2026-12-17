// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：consultation_registration.go
// 功能说明：负责会诊登记相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package registrationapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/registrationstore"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
	"strings"
)

// registerConsultationRegistrationRoutes 注册会诊登记相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerConsultationRegistrationRoutes(project chi.Router) {
	// 路由 /consultation-registration/consultants：由会诊登记处理，并按请求方法分派查询或变更操作。
	project.Handle("/consultation-registration/consultants", http.HandlerFunc(s.apiProjectConsultationRegistration))
	// 路由 /consultation-registration/sign：由会诊登记处理，并按请求方法分派查询或变更操作。
	project.Handle("/consultation-registration/sign", http.HandlerFunc(s.apiProjectConsultationRegistration))
}

// apiProjectConsultationRegistration 处理会诊登记接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectConsultationRegistration(w http.ResponseWriter, r *http.Request) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}

	switch consultationRegistrationEndpoint(r.URL.Path) {
	case "consultants":
		s.listConsultationRegistrations(w, r, projectID, user)
	case "sign":
		s.signConsultationRegistrations(w, r, projectID, user)
	default:
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "会诊登记接口不存在")
	}
}

// listConsultationRegistrations 查询会诊登记，并保持调用方约定的输入、输出和错误边界。
func (s *Server) listConsultationRegistrations(w http.ResponseWriter, r *http.Request, projectID int64, user model.User) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireConsultationRegistrationPermission(w, user, projectID, authz.PermQuery) {
		return
	}
	query := model.ConsultationRegistrationListQuery{EmployeeNo: r.URL.Query().Get("empid")}
	if _, err := query.Normalize(user); err != nil {
		s.writeConsultationRegistrationError(w, err, "查询会诊登记失败")
		return
	}
	rows, err := s.store.ListConsultationRegistrations(r.Context(), projectID, user, query)
	if err != nil {
		s.writeConsultationRegistrationError(w, err, "查询会诊登记失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rows})
}

// signConsultationRegistrations 签署会诊登记，并保持调用方约定的输入、输出和错误边界。
func (s *Server) signConsultationRegistrations(w http.ResponseWriter, r *http.Request, projectID int64, user model.User) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		s.writeAPIError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "请求方法不允许")
		return
	}
	if !s.requireConsultationRegistrationPermission(w, user, projectID, authz.PermApprove) {
		return
	}
	var input model.ConsultationRegistrationSignInput
	if err := httpresponse.DecodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	command, err := input.Normalize(user)
	if err != nil {
		s.writeConsultationRegistrationError(w, err, "提交会诊审签失败")
		return
	}
	event := model.ConsultationRegistrationAuditEvent{
		Module: model.ConsultationRegistrationModule,
		Action: "approve",
		Method: r.Method,
		Path:   r.URL.Path,
		IP:     r.RemoteAddr,
		Detail: fmt.Sprintf("审签 %d 条会诊登记", len(command.ConsultationSequences)),
	}
	if err := s.store.SignConsultationRegistrations(r.Context(), projectID, user, input, event); err != nil {
		s.writeConsultationRegistrationError(w, err, "提交会诊审签失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success", "data": map[string]any{"signedCount": len(command.ConsultationSequences)},
	})
}

// requireConsultationRegistrationPermission 校验并取得会诊登记权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireConsultationRegistrationPermission(w http.ResponseWriter, user model.User, projectID int64, requiredBit uint64) bool {
	if !apihelper.UserCanAccessProject(user, projectID) {
		s.writeJSON(w, http.StatusForbidden, map[string]any{
			"code": http.StatusForbidden, "message": "没有该院区访问权限", "errorCode": "PROJECT_ACCESS_DENIED", "projectId": projectID,
		})
		return false
	}
	if authz.HasBusinessPermission(user, projectID, model.ConsultationRegistrationModule, requiredBit) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code":       http.StatusForbidden,
		"message":    "没有该院区会诊登记的操作权限",
		"projectId":  projectID,
		"permission": authz.BusinessCode(projectID, model.ConsultationRegistrationModule, authz.PermissionMaskCode(requiredBit)),
		"errorCode":  "PERMISSION_DENIED",
	})
	return false
}

// writeConsultationRegistrationError 写入会诊登记错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeConsultationRegistrationError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, model.ErrConsultationRegistrationValidation):
		message := strings.TrimPrefix(err.Error(), model.ErrConsultationRegistrationValidation.Error()+": ")
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", message)
	case errors.Is(err, model.ErrConsultationRegistrationIdentityMismatch):
		s.writeAPIError(w, http.StatusForbidden, "DATA_SCOPE_DENIED", "只能查询或审签当前登录工号的会诊记录")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "RESOURCE_NOT_FOUND", "会诊记录不存在或不在当前患者数据权限范围内")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "会诊记录已审签或已被其他用户修改，请刷新后重试")
	case errors.Is(err, registrationstore.ErrConsultationRegistrationExternalContractUnavailable):
		s.writeAPIError(w, http.StatusNotImplemented, "EXTERNAL_CONTRACT_NOT_IMPLEMENTED", "金云会诊需先读取到站详情，Vue3 请求尚未提供该外部契约，当前不能审签")
	default:
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", fallback)
	}
}

// consultationRegistrationEndpoint 执行会诊登记，并保持调用方约定的输入、输出和错误边界。
func consultationRegistrationEndpoint(path string) string {
	path = strings.TrimSuffix(path, "/")
	switch {
	case strings.HasSuffix(path, "/consultation-registration/consultants"):
		return "consultants"
	case strings.HasSuffix(path, "/consultation-registration/sign"):
		return "sign"
	default:
		return ""
	}
}
