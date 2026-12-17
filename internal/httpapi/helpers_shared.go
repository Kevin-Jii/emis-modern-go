package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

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

var registrationModules = map[string]string{
	model.RegistrationVaccination: "DOG_VACCINATION",
	model.RegistrationDogInjury:   "DOG_INJURY",
	model.RegistrationGeneral:     "GENERAL_REGISTRATION",
	model.RegistrationFever:       "FEVER_REGISTRATION",
	model.RegistrationInfectious:  "INFECTIOUS_REGISTRATION",
}

func optionalPositiveID(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid id")
	}
	return parsed, nil
}

func optionalPositiveQuery(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return parsed, nil
}

// 以下两个应用中心权限判定与 internal/applicationapi 同名实现保持一致
// （域拆分过渡期各包一份）：application_settings_ui.go 与 ui.go 的
// 平台侧页面仍需判定项目应用设置入口可见性。

// platformCanConfigureProjectApplications 允许拥有平台项目维护权限的管理员完成新项目的应用中心初始化。
func platformCanConfigureProjectApplications(user model.User) bool {
	return strings.TrimSpace(user.Username) != "" && resourcePermissionAllowedForProject(user, "projects", "update", 0)
}

// userCanReadApplicationCenterConfiguration 判断用户是否能进入项目级应用设置。
func userCanReadApplicationCenterConfiguration(user model.User, projectID int64) bool {
	if platformCanConfigureProjectApplications(user) {
		return true
	}
	return userCanAccessProject(user, projectID) && authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, authz.PermQuery)
}
