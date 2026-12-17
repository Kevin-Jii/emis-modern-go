package thirdpartyapi

import (
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/logging"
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

// requestLogger 优先使用请求上下文中的派生日志器，其次附加请求标识，
// 最后回退到服务级日志器（与 internal/httpapi 同名方法保持一致）。
func (s *Server) requestLogger(r *http.Request) *zap.Logger {
	if r != nil {
		if logger, ok := logging.FromContext(r.Context()); ok {
			return logger
		}
		if requestID := logging.RequestID(r.Context()); requestID != "" {
			return s.zapLogger().With(zap.String("request_id", requestID))
		}
	}
	return s.zapLogger()
}
