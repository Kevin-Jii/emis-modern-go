package applicationapi

import (
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/model"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
	"io"
	"net/http"
	"slices"
	"strconv"
)

// 公共 helper 转发 internal/httpresponse；域特有 helper 留本包。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	httpresponse.WriteJSON(w, status, value)
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	httpresponse.WriteAPIError(w, status, errorCode, message)
}

// zapLogger 返回服务级日志器；未注入时返回无输出实现。
func (s *Server) zapLogger() *zap.Logger {
	if s != nil && s.logger != nil {
		return s.logger
	}
	return zap.NewNop()
}

func projectIDFromChi(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, false
	}
	return projectID, true
}

func decodeStrictJSON(r *http.Request, target any) error {
	return httpresponse.DecodeStrictJSON(r, target)
}

func decodeStrictJSONReader(reader io.Reader, target any) error {
	return httpresponse.DecodeStrictJSONReader(reader, target)
}

func userCanAccessProject(user model.User, projectID int64) bool {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	return len(user.ProjectRoles[projectID]) > 0 || len(user.ProjectMenuGrants[projectID]) > 0
}

// 以下与 internal/httpapi ui.go 同名实现保持一致，供
// platformCanConfigureProjectApplications 判定平台项目维护权限。

func resourcePermissionAllowedForProject(user model.User, resource, action string, projectID int64) bool {
	if resource == "campuses" {
		return isSuperAdmin(user)
	}
	allowed, err := authz.AuthorizeForProject(user, projectID, authorizationObject(resource, projectID), action)
	return err == nil && allowed
}

func authorizationObject(resource string, projectID int64) string {
	if resource == "menus" {
		return "system:project-menus"
	}
	if resource == "dictionary-items" {
		return "system:dictionaries"
	}
	if projectID > 0 && (resource == "roles" || resource == "departments") {
		return "project:" + resource
	}
	return "system:" + resource
}

func isSuperAdmin(user model.User) bool {
	return user.ProjectAdmins[0] || slices.Contains(user.Roles, "admin")
}
