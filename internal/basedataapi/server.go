package basedataapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/model"
)

// Store 是 handler 直接调用的基础数据域持久化面，由 basedatastore 实现。
type Store interface {
	ListBaseDataConditions(ctx context.Context, projectID int64, modelCode string) ([]model.BaseDataListCondition, error)
	ListBaseData(ctx context.Context, projectID int64, modelCode string, user model.User, query model.BaseDataListQuery) (model.BaseDataPage, model.BaseDataModel, error)
	GetBaseData(ctx context.Context, projectID int64, modelCode string, recordID int64, user model.User) (map[string]any, model.BaseDataModel, error)
	CreateBaseData(ctx context.Context, projectID int64, modelCode string, user model.User, values map[string]any, event model.BaseDataAuditEvent) (map[string]any, error)
	UpdateBaseData(ctx context.Context, projectID int64, modelCode string, recordID, version int64, user model.User, values map[string]any, event model.BaseDataAuditEvent) (map[string]any, error)
	DeleteBaseData(ctx context.Context, projectID int64, modelCode string, recordID, version int64, user model.User, event model.BaseDataAuditEvent) error
	BaseDataApprovalTarget(ctx context.Context, projectID int64, modelCode string, recordID int64, user model.User) (model.BaseDataModel, error)
}

// Server 是基础数据域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// 本域无独立 service 层、审计在 store 事务内落库、无旧版兼容入口，
// handler 直连 store；currentUser 由装配方注入，签名与原 httpapi.Server
// 方法一致。
type Server struct {
	store       Store
	currentUser func(*http.Request) (model.User, bool)
}

// New 构造基础数据 API 服务；currentUser 为 nil 时使用安全默认。
// store 为 nil 时 handler 返回 STORAGE_UNAVAILABLE。
func New(store Store, currentUser func(*http.Request) (model.User, bool)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	return &Server{store: store, currentUser: currentUser}
}

// RegisterProjectRoutes 注册项目级基础数据路由（原
// registerBaseDataRoutes，挂在 /api/v1/projects/{projectId} 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerBaseDataRoutes(project)
}
