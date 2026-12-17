package roomapi

import (
	"emis-unified-go/internal/httpresponse"
	"io"
	"net/http"
	"net/url"

	"go.uber.org/zap"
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

func decodeStrictJSON(r *http.Request, target any) error {
	return httpresponse.DecodeStrictJSON(r, target)
}

func decodeStrictJSONReader(reader io.Reader, target any) error {
	return httpresponse.DecodeStrictJSONReader(reader, target)
}

func firstValue(values url.Values, keys ...string) string {
	return httpresponse.FirstValue(values, keys...)
}

func int64Value(value string) int64 { return httpresponse.Int64Value(value) }

// 以下患者 helper 与 patientapi 同名实现保持一致（域拆分过渡期各包一份）。
const patientModuleCode = "PATIENT"
