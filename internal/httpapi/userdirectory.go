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

// apiProjectUserDirectory searches active project members for staff selectors.
// Input is projectId and queryLike; output excludes contact and credential data.
// The read has no transaction, audit mutation, or external-system side effect.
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

// apiProjectUserRoles returns active role keys for the requested project
// member. employeeNo defaults to the authenticated user when omitted.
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

// legacyProjectUserRoles preserves the old role-array response while sourcing
// real active role keys. It never returns a fixed nurse or administrator role.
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
	projectID, err := s.resolveLegacyProject(r, payload, user)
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

// writeProjectUserRoles queries the service and writes the new typed role DTO.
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

// writeLegacyProjectUserRoles writes the old data-array shape after a real
// project role query so legacy consumers can migrate independently.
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

// requireUserReferencePermission allows non-sensitive staff references only
// to users with a Query bit in the same project.
func (s *Server) requireUserReferencePermission(w http.ResponseWriter, user model.User, projectID int64) bool {
	if authz.HasAnyBusinessPermission(user, projectID, authz.PermQuery) {
		return true
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区人员目录查询权限")
	return false
}

// projectIDFromChi parses the common project path parameter and writes the
// structured validation error used by project-scoped Chi handlers.
func projectIDFromChi(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, false
	}
	return projectID, true
}
