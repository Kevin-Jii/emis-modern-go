package coordinationapi

import (
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/model"
	"errors"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"strconv"
)

// 公共 helper 转发 internal/httpresponse；域特有 helper 留本包。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	httpresponse.WriteJSON(w, status, value)
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	httpresponse.WriteAPIError(w, status, errorCode, message)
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

// 患者模块编码与 patientapi/roomapi 同名常量保持一致（域拆分过渡期各包一份）。
const patientModuleCode = "PATIENT"

var massCasualtyPermissionModules = []string{"PRE_TRIAGE_INJURY", "TRIAGE_ROOM_INJURY"}

func optionalPositiveInt64(raw string) (int64, error) {
	return httpresponse.OptionalPositiveInt64(raw)
}

func positiveIntWithDefault(raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return value, nil
}

func registrationPermissionBit(method string) uint64 {
	switch method {
	case http.MethodGet:
		return authz.PermQuery
	case http.MethodPost:
		return authz.PermCreate
	case http.MethodPut, http.MethodPatch:
		return authz.PermUpdate
	case http.MethodDelete:
		return authz.PermDelete
	default:
		return 0
	}
}

func (s *Server) requireMassCasualtyPermission(w http.ResponseWriter, user model.User, projectID int64, method string) bool {
	bit := registrationPermissionBit(method)
	for _, module := range massCasualtyPermissionModules {
		if authz.HasBusinessPermission(user, projectID, module, bit) {
			return true
		}
	}
	s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该院区群伤事件的操作权限")
	return false
}
