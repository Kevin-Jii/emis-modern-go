// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：userdirectory.go
// 功能说明：负责项目人员目录和人员角色接口的参数校验、访问控制与响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/userdirectory"
)

// apiProjectUserDirectory 处理用户接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectUserDirectory(w http.ResponseWriter, r *http.Request) {
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !s.requireUserReferencePermission(w, user, projectID) {
		return
	}
	users, err := s.userDirectoryService.Search(r.Context(), projectID, r.URL.Query().Get("queryLike"))
	if errors.Is(err, userdirectory.ErrInvalidQuery) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "人员检索条件无效")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询项目人员失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success",
		"data": map[string]any{"rows": users, "total": len(users), "pageNum": 1, "pageSize": 50},
	})
}

// apiProjectUserRoles 处理用户角色接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectUserRoles(w http.ResponseWriter, r *http.Request) {
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	if !s.requireUserReferencePermission(w, user, projectID) {
		return
	}
	employeeNo := strings.TrimSpace(r.URL.Query().Get("employeeNo"))
	if employeeNo == "" {
		employeeNo = user.EmployeeNo
	}
	s.writeProjectUserRoles(w, r, projectID, employeeNo)
}

// legacyProjectUserRoles 执行旧版兼容用户角色，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func (s *Server) legacyProjectUserRoles(w http.ResponseWriter, r *http.Request, payload url.Values) {
	token := firstValue(payload, "access_token", "token")
	if token == "" {
		token = bearerToken(r)
	}
	user, ok := s.currentUserFromToken(r.Context(), token)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return
	}
	projectID, err := s.patientAPI.ResolveLegacyProject(r, payload, user)
	if err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if !s.requireUserReferencePermission(w, user, projectID) {
		return
	}
	employeeNo := firstValue(payload, "empid", "employeeNo")
	if employeeNo == "" {
		employeeNo = user.EmployeeNo
	}
	s.writeLegacyProjectUserRoles(w, r, projectID, employeeNo)
}

// writeProjectUserRoles 写入用户角色，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeProjectUserRoles(w http.ResponseWriter, r *http.Request, projectID int64, employeeNo string) {
	roles, err := s.userDirectoryService.Roles(r.Context(), projectID, employeeNo)
	if errors.Is(err, userdirectory.ErrInvalidQuery) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "工号无效")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询项目角色失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success",
		"data": map[string]any{"employeeNo": employeeNo, "roles": roles},
	})
}

// writeLegacyProjectUserRoles 写入旧版兼容用户角色，在保留旧版调用契约的同时继续执行当前权限和数据边界校验。
func (s *Server) writeLegacyProjectUserRoles(w http.ResponseWriter, r *http.Request, projectID int64, employeeNo string) {
	roles, err := s.userDirectoryService.Roles(r.Context(), projectID, employeeNo)
	if errors.Is(err, userdirectory.ErrInvalidQuery) {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "工号无效")
		return
	}
	if err != nil {
		s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "查询项目角色失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": roles})
}

// requireUserReferencePermission 校验并取得用户引用数据权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireUserReferencePermission(w http.ResponseWriter, user model.User, projectID int64) bool {
	if authz.HasAnyBusinessPermission(user, projectID, authz.PermQuery) {
		return true
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区人员目录查询权限")
	return false
}

// projectIDFromChi 执行标识，并保持调用方约定的输入、输出和错误边界。
func projectIDFromChi(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, false
	}
	return projectID, true
}
