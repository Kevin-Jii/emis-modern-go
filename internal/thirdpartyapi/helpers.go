package thirdpartyapi

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/model"
)

// 与 internal/httpapi 同名 helper 保持一致（域拆分过渡期各包一份）。

func (s *Server) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("thirdpartyapi: write json response: %v", err)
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

func (s *Server) writeExternalError(w http.ResponseWriter, err error) {
	status := integration.HTTPStatus(err)
	s.writeAPIError(w, status, integration.PublicErrorCode(err), "外部系统暂时不可用")
}

func projectIDFromChi(w http.ResponseWriter, r *http.Request, s *Server) (int64, bool) {
	projectID, err := strconv.ParseInt(chi.URLParam(r, "projectId"), 10, 64)
	if err != nil || projectID <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "项目 ID 无效")
		return 0, false
	}
	return projectID, true
}

func userCanAccessProject(user model.User, projectID int64) bool {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	return len(user.ProjectRoles[projectID]) > 0 || len(user.ProjectMenuGrants[projectID]) > 0
}
