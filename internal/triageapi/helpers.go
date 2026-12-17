package triageapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

// 与 internal/httpapi 同名 helper 保持一致（域拆分过渡期各包一份）。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("triageapi: write json response: %v", err)
	}
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	s.writeJSON(w, status, map[string]any{
		"code": status, "message": message, "msg": message, "errorCode": errorCode,
	})
}

func (s *Server) writeExternalError(w http.ResponseWriter, err error) {
	status := integration.HTTPStatus(err)
	s.writeAPIError(w, status, integration.PublicErrorCode(err), "外部系统暂时不可用")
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

func int64Value(value string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed
}

func userCanAccessProject(user model.User, projectID int64) bool {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	return len(user.ProjectRoles[projectID]) > 0 || len(user.ProjectMenuGrants[projectID]) > 0
}

// 以下为 httpapi 共用 helper 的语义复刻，Mac 编译/测试时与原实现核对。
func equipmentPageQuery(r *http.Request, defaultSize int) (int, int, error) {
	pageNum, err := positiveIntWithDefault(r.URL.Query().Get("pageNum"), 1)
	if err != nil {
		return 0, 0, fmt.Errorf("pageNum 无效")
	}
	pageSize, err := positiveIntWithDefault(r.URL.Query().Get("pageSize"), defaultSize)
	if err != nil {
		return 0, 0, fmt.Errorf("pageSize 无效")
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return pageNum, pageSize, nil
}

func positivePathID(raw string) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value <= 0 {
		return 0, errors.New("invalid path id")
	}
	return value, nil
}

func requiredVersion(r *http.Request) (int64, error) {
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

func firstValue(values url.Values, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(values.Get(key)); value != "" {
			return value
		}
	}
	return ""
}

func now() time.Time { return time.Now() }

// patientQueryFromValues/patientListResponse 原定义在 httpapi 其他文件（未随源提供），
// 以下为按调用点推断的占位实现，Mac 上须与原定义核对后替换。
func patientQueryFromValues(values url.Values) model.PatientListQuery {
	query := model.PatientListQuery{
		PageNum:        int(int64Value(firstValue(values, "pageNum", "page", "pageNo"))),
		PageSize:       int(int64Value(firstValue(values, "pageSize", "limit"))),
		StartTime:      firstValue(values, "startTime", "start_date"),
		EndTime:        firstValue(values, "endTime", "end_date"),
		Condition:      firstValue(values, "condition"),
		CstNam:         firstValue(values, "cstNam"),
		VstCad:         firstValue(values, "vstCad"),
		CstDspCod:      firstValue(values, "cstDspCod"),
		EmgDepCod:      firstValue(values, "emgDepCod"),
		EmgFkCode:      firstValue(values, "emgFkCode"),
		ArvChlCod:      firstValue(values, "arvChlCod"),
		GrnChl:         firstValue(values, "grnChl"),
		UsingBed:       firstValue(values, "usingBed"),
		NoWriteWs:      firstValue(values, "noWriteWs"),
		SzStatus:       firstValue(values, "szStatus"),
		ShenqianStatus: firstValue(values, "shenqianStatus"),
		Max24HzlFlag:   firstValue(values, "max24hzlflag"),
		LssyFlag:       firstValue(values, "lssyFlag"),
		ZlsjFlag:       firstValue(values, "zlsjFlag"),
		DataType:       firstValue(values, "dataType"),
		CstHzqx:        firstValue(values, "cstHzqx", "hzZgqx"),
		ClassiFication: firstValue(values, "classiFication", "classification"),
		HzZgqx:         firstValue(values, "hzZgqx"),
		AgeType:        firstValue(values, "ageType"),
		AgeOne:         firstValue(values, "ageOne"),
		AgeTwo:         firstValue(values, "ageTwo"),
		TwiceTriage:    firstValue(values, "twiceTriage"),
		CqTimeSort:     firstValue(values, "cqTimeSort"),
	}
	return query
}

func patientListResponse(page model.PatientPage) map[string]any {
	return map[string]any{
		"code":    200,
		"message": "success",
		"data":    map[string]any{"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize},
		"page":    map[string]any{"pageNum": page.PageNum, "pageSize": page.PageSize, "total": page.Total},
		"total":   page.Total,
	}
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

func projectIDFromChi(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, false
	}
	return projectID, true
}

func positiveInt64(value string) (int64, error) {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("invalid positive integer")
	}
	return parsed, nil
}
