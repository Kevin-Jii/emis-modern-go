package applicationapi

import (
	"emis-unified-go/internal/httpresponse"
	"io"
	"net/http"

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

// 以下与 internal/httpapi ui.go 同名实现保持一致，供
// platformCanConfigureProjectApplications 判定平台项目维护权限。
