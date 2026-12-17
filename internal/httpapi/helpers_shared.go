package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"errors"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func equipmentPageQuery(r *http.Request, defaultSize int) (int, int, error) {
	pageNum, err := positiveIntWithDefault(r.URL.Query().Get("pageNum"), 1)
	if err != nil {
		return 0, 0, fmt.Errorf("pageNum 无效")
	}
	pageSize, err := positiveIntWithDefault(r.URL.Query().Get("pageSize"), defaultSize)
	if err != nil {
		return 0, 0, fmt.Errorf("pageSize 无效")
	}
	return pageNum, pageSize, nil
}
func requiredVersion(r *http.Request) (int64, error) {
	return positivePathID(r.URL.Query().Get("version"))
}
func positivePathID(raw string) (int64, error) {
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive ID")
	}
	return value, nil
}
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

var massCasualtyPermissionModules = []string{"PRE_TRIAGE_INJURY", "TRIAGE_ROOM_INJURY"}
