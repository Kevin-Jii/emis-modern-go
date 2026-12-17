package coordinationapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// 与 internal/httpapi 同名 helper 保持一致（域拆分过渡期各包一份）。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("coordinationapi: write json response: %v", err)
	}
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	s.writeJSON(w, status, map[string]any{
		"code": status, "message": message, "msg": message, "errorCode": errorCode,
	})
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
	return decodeStrictJSONReader(io.LimitReader(r.Body, 1<<20), target)
}

func decodeStrictJSONReader(reader io.Reader, target any) error {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求 JSON 无效: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("请求体只能包含一个 JSON 对象")
	}
	return nil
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
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return value, nil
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
