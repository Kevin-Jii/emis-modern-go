// Package apihelper 收敛各域 api 包重复的请求解析、分页、权限判定与
// 响应 helper（原各包一份的语义复刻，行为与文案保持不变；
// 语义不同的变体以 Trimmed/Capped/WithIfMatch 后缀区分，不强行合并）。
package apihelper

import (
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

// ProjectIDFromChi 解析路径中的项目 ID，无效时写统一错误信封。
func ProjectIDFromChi(w http.ResponseWriter, r *http.Request) (int64, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		httpresponse.WriteAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, false
	}
	return projectID, true
}

func UserCanAccessProject(user model.User, projectID int64) bool {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	return len(user.ProjectRoles[projectID]) > 0 || len(user.ProjectMenuGrants[projectID]) > 0
}

func PatientQueryFromValues(values url.Values) model.PatientListQuery {
	query := model.PatientListQuery{
		PageNum:        int(httpresponse.Int64Value(httpresponse.FirstValue(values, "pageNum", "page", "pageNo"))),
		PageSize:       int(httpresponse.Int64Value(httpresponse.FirstValue(values, "pageSize", "limit"))),
		StartTime:      httpresponse.FirstValue(values, "startTime", "start_date"),
		EndTime:        httpresponse.FirstValue(values, "endTime", "end_date"),
		Condition:      httpresponse.FirstValue(values, "condition"),
		CstNam:         httpresponse.FirstValue(values, "cstNam"),
		VstCad:         httpresponse.FirstValue(values, "vstCad"),
		CstDspCod:      httpresponse.FirstValue(values, "cstDspCod"),
		EmgDepCod:      httpresponse.FirstValue(values, "emgDepCod"),
		EmgFkCode:      httpresponse.FirstValue(values, "emgFkCode"),
		ArvChlCod:      httpresponse.FirstValue(values, "arvChlCod"),
		GrnChl:         httpresponse.FirstValue(values, "grnChl"),
		UsingBed:       httpresponse.FirstValue(values, "usingBed"),
		NoWriteWs:      httpresponse.FirstValue(values, "noWriteWs"),
		SzStatus:       httpresponse.FirstValue(values, "szStatus"),
		ShenqianStatus: httpresponse.FirstValue(values, "shenqianStatus"),
		Max24HzlFlag:   httpresponse.FirstValue(values, "max24hzlflag"),
		LssyFlag:       httpresponse.FirstValue(values, "lssyFlag"),
		ZlsjFlag:       httpresponse.FirstValue(values, "zlsjFlag"),
		DataType:       httpresponse.FirstValue(values, "dataType"),
		CstHzqx:        httpresponse.FirstValue(values, "cstHzqx", "hzZgqx"),
		ClassiFication: httpresponse.FirstValue(values, "classiFication", "classification"),
		HzZgqx:         httpresponse.FirstValue(values, "hzZgqx"),
		AgeType:        httpresponse.FirstValue(values, "ageType"),
		AgeOne:         httpresponse.FirstValue(values, "ageOne"),
		AgeTwo:         httpresponse.FirstValue(values, "ageTwo"),
		TwiceTriage:    httpresponse.FirstValue(values, "twiceTriage"),
		CqTimeSort:     httpresponse.FirstValue(values, "cqTimeSort"),
	}
	return query
}

func PatientListResponse(page model.PatientPage) map[string]any {
	return map[string]any{
		"code":    200,
		"message": "success",
		"data":    map[string]any{"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize},
		"page":    map[string]any{"pageNum": page.PageNum, "pageSize": page.PageSize, "total": page.Total},
		"total":   page.Total,
	}
}

func RegistrationPermissionBit(method string) uint64 {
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

func BearerToken(r *http.Request) string {
	if token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")); token != "" {
		return token
	}
	if token := strings.TrimSpace(r.URL.Query().Get("access_token")); token != "" {
		return token
	}
	if cookie, err := r.Cookie("emis_access_token"); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

func PositiveIntWithDefault(raw string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return value, nil
}

func PositiveIntWithDefaultTrimmed(raw string, fallback int) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return value, nil
}

func PositivePathID(raw string) (int64, error) {
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid positive ID")
	}
	return value, nil
}

func PositivePathIDTrimmed(raw string) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid path id")
	}
	return value, nil
}

func RequiredVersion(r *http.Request) (int64, error) {
	return PositivePathID(r.URL.Query().Get("version"))
}

func RequiredVersionWithIfMatch(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("version"))
	if raw == "" {
		raw = strings.TrimSpace(r.Header.Get("If-Match"))
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("version 必填且必须为正整数")
	}
	return value, nil
}

func OptionalPositiveID(value string) (int64, error) {
	if value == "" {
		return 0, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid id")
	}
	return parsed, nil
}

func OptionalPositiveQuery(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return 0, errors.New("invalid positive integer")
	}
	return parsed, nil
}

func ActionForMethod(method string) string {
	switch method {
	case http.MethodGet:
		return "read"
	case http.MethodPost:
		return "create"
	case http.MethodPut:
		return "update"
	case http.MethodDelete:
		return "delete"
	default:
		return ""
	}
}

func AuthorizationObject(resource string, projectID int64) string {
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

func ResourcePermissionAllowedForProject(user model.User, resource, action string, projectID int64) bool {
	if resource == "campuses" {
		return IsSuperAdmin(user)
	}
	allowed, err := authz.AuthorizeForProject(user, projectID, AuthorizationObject(resource, projectID), action)
	return err == nil && allowed
}

func IsSuperAdmin(user model.User) bool {
	return user.ProjectAdmins[0] || slices.Contains(user.Roles, "admin")
}

func PositivePageValue(value string, fallback, maximum int) (int, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 || (maximum > 0 && parsed > maximum) {
		if maximum > 0 {
			return 0, fmt.Errorf("必须是 1-%d 的整数", maximum)
		}
		return 0, errors.New("必须是正整数")
	}
	return parsed, nil
}

// PageQuery 解析 pageNum/pageSize 分页参数（不封顶）。
func PageQuery(r *http.Request, defaultSize int) (int, int, error) {
	pageNum, err := PositiveIntWithDefault(r.URL.Query().Get("pageNum"), 1)
	if err != nil {
		return 0, 0, fmt.Errorf("pageNum 无效")
	}
	pageSize, err := PositiveIntWithDefault(r.URL.Query().Get("pageSize"), defaultSize)
	if err != nil {
		return 0, 0, fmt.Errorf("pageSize 无效")
	}
	return pageNum, pageSize, nil
}

// PageQueryCapped 同 PageQuery，pageSize 封顶 100。
func PageQueryCapped(r *http.Request, defaultSize int) (int, int, error) {
	pageNum, err := PositiveIntWithDefault(r.URL.Query().Get("pageNum"), 1)
	if err != nil {
		return 0, 0, fmt.Errorf("pageNum 无效")
	}
	pageSize, err := PositiveIntWithDefault(r.URL.Query().Get("pageSize"), defaultSize)
	if err != nil {
		return 0, 0, fmt.Errorf("pageSize 无效")
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return pageNum, pageSize, nil
}

// PageQueryTrimmed 同 PageQuery，参数先去空白。
func PageQueryTrimmed(r *http.Request, defaultSize int) (int, int, error) {
	pageNum, err := PositiveIntWithDefaultTrimmed(r.URL.Query().Get("pageNum"), 1)
	if err != nil {
		return 0, 0, fmt.Errorf("pageNum 无效")
	}
	pageSize, err := PositiveIntWithDefaultTrimmed(r.URL.Query().Get("pageSize"), defaultSize)
	if err != nil {
		return 0, 0, fmt.Errorf("pageSize 无效")
	}
	return pageNum, pageSize, nil
}

// WriteExternalError 写外部系统统一错误信封。
func WriteExternalError(w http.ResponseWriter, err error) {
	status := integration.HTTPStatus(err)
	httpresponse.WriteAPIError(w, status, integration.PublicErrorCode(err), "外部系统暂时不可用")
}
