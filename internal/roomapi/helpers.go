package roomapi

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

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"emis-unified-go/internal/model"
)

// 与 internal/httpapi 同名 helper 保持一致（域拆分过渡期各包一份）。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("roomapi: write json response: %v", err)
	}
}

func (s *Server) writeAPIError(w http.ResponseWriter, status int, errorCode, message string) {
	s.writeJSON(w, status, map[string]any{
		"code": status, "message": message, "msg": message, "errorCode": errorCode,
	})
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

func firstValue(values url.Values, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(values.Get(key)); value != "" {
			return value
		}
	}
	return ""
}

func int64Value(value string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed
}

// 以下患者 helper 与 patientapi 同名实现保持一致（域拆分过渡期各包一份）。
const patientModuleCode = "PATIENT"

// patientQueryFromValues 执行患者查询，并保持调用方约定的输入、输出和错误边界。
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

// patientListResponse 构建患者列表响应，并保持调用方约定的输入、输出和错误边界。
func patientListResponse(page model.PatientPage) map[string]any {
	return map[string]any{
		"code":    200,
		"message": "success",
		"data":    map[string]any{"rows": page.Rows, "total": page.Total, "pageNum": page.PageNum, "pageSize": page.PageSize},
		"page":    map[string]any{"pageNum": page.PageNum, "pageSize": page.PageSize, "total": page.Total},
		"total":   page.Total,
	}
}
