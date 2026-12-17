package timelineapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"emis-unified-go/internal/model"
)

// Store 是 handler 直接调用的时间轴维护域持久化面，由 timelinestore 实现。
type Store interface {
	ListTimelineDefinitions(ctx context.Context, projectID int64, query model.TimelineDefinitionQuery) ([]model.TimelineDefinitionSummary, error)
	TimelineDefinition(ctx context.Context, projectID, timelineID int64) (model.TimelineDefinition, error)
	PublishedTimelineDefinition(ctx context.Context, projectID int64, code string) (model.TimelineDefinition, error)
	CreateTimelineDefinitionAudited(ctx context.Context, projectID int64, user model.User, input model.TimelineDefinitionInput, event model.TimelineAuditEvent) (model.TimelineDefinition, error)
	UpdateTimelineDefinitionAudited(ctx context.Context, projectID, timelineID int64, user model.User, input model.TimelineDefinitionInput, event model.TimelineAuditEvent) (model.TimelineDefinition, error)
	DeleteTimelineDefinitionAudited(ctx context.Context, projectID, timelineID, version int64, user model.User, event model.TimelineAuditEvent) error
}

// Server 是时间轴维护域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// 本域无独立 service 层、审计在 store 事务内落库、无旧版兼容入口，
// handler 直连 store；currentUser/logger 由装配方注入，签名与原
// httpapi.Server 方法一致。
type Server struct {
	store       Store
	currentUser func(*http.Request) (model.User, bool)
	logger      *zap.Logger
}

// New 构造时间轴维护 API 服务；currentUser/logger 为 nil 时使用安全默认。
// store 为 nil 时 handler 返回 STORAGE_UNAVAILABLE。
func New(store Store, currentUser func(*http.Request) (model.User, bool), logger *zap.Logger) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	return &Server{store: store, currentUser: currentUser, logger: logger}
}

// RegisterProjectRoutes 注册项目级时间轴维护路由（原
// registerTimelineMaintenanceRoutes，挂在 /api/v1/projects/{projectId}
// 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerTimelineMaintenanceRoutes(project)
}
