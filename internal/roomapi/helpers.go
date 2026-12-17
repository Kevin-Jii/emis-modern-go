package roomapi

import (
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/model"
	"errors"
	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
	"io"
	"net/http"
	"net/url"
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
	return httpresponse.FirstValue(values, keys...)
}

func int64Value(value string) int64 { return httpresponse.Int64Value(value) }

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
