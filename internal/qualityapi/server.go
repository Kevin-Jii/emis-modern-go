package qualityapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"emis-unified-go/internal/model"
)

// Store 是 handler 直接调用的质控指标域持久化面，由 qualitystore 实现。
type Store interface {
	QualityIndicatorReport(ctx context.Context, projectID int64, reportCode string) (model.QualityIndicatorReport, error)
	EvaluateQualityIndicators(ctx context.Context, projectID int64, user model.User, report model.QualityIndicatorReport, dateRange model.QualityIndicatorDateRange) ([]model.QualityIndicatorEvaluation, error)
}

// Server 是质控指标域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// 本域无独立 service 层、无旧版兼容入口，handler 直连 store；
// currentUser/logger 由装配方注入，签名与原 httpapi.Server 方法一致。
type Server struct {
	store       Store
	currentUser func(*http.Request) (model.User, bool)
	logger      *zap.Logger
}

// New 构造质控指标 API 服务；currentUser/logger 为 nil 时使用安全默认。
// store 为 nil 时 handler 返回 STORAGE_UNAVAILABLE。
func New(store Store, currentUser func(*http.Request) (model.User, bool), logger *zap.Logger) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	return &Server{store: store, currentUser: currentUser, logger: logger}
}

// RegisterProjectRoutes 注册项目级质控指标路由（原
// registerQualityIndicatorRoutes，挂在 /api/v1/projects/{projectId}
// 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerQualityIndicatorRoutes(project)
}
