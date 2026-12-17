package applicationapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"emis-unified-go/internal/model"
)

// Store 是 handler 直接调用的应用中心域持久化面，由 applicationstore
// 实现。
type Store interface {
	ListBusinessApplications(ctx context.Context, projectID int64, includeDisabled bool) ([]model.BusinessApplication, error)
	ListBusinessApplicationCatalog(ctx context.Context, targetProjectID int64, query string, limit int) ([]model.BusinessApplicationCatalogItem, error)
	CopyBusinessApplication(ctx context.Context, targetProjectID int64, input model.BusinessApplicationCopyInput) (model.BusinessApplication, error)
	CreateBusinessApplication(ctx context.Context, application model.BusinessApplication) (model.BusinessApplication, error)
	UpdateBusinessApplication(ctx context.Context, application model.BusinessApplication) (model.BusinessApplication, error)
	DeleteBusinessApplication(ctx context.Context, projectID, applicationID int64) error
	CreateBusinessApplicationMenu(ctx context.Context, menu model.BusinessApplicationMenu) (model.BusinessApplicationMenu, error)
	UpdateBusinessApplicationMenu(ctx context.Context, menu model.BusinessApplicationMenu) (model.BusinessApplicationMenu, error)
	DeleteBusinessApplicationMenu(ctx context.Context, projectID, applicationID, menuID int64) error
	ReorderBusinessApplicationMenus(ctx context.Context, projectID, applicationID int64, items []model.BusinessApplicationMenuReorderItem) error
}

// Server 是应用中心域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// 路由注册整体在本包：/application-center 属 emergency、仅
// applications/application-catalog/application-copies 子路径属
// platform 的分流仍由 httpapi profile.go 按路径判定，不随搬迁改变。
// 本域无独立 service 层、无旧版兼容入口，handler 直连 store；
// currentUser/audit/logger 由装配方注入，签名与原 httpapi.Server
// 方法一致。
type Server struct {
	store       Store
	currentUser func(*http.Request) (model.User, bool)
	audit       func(*http.Request, model.User, string, string, string)
	logger      *zap.Logger
}

// New 构造应用中心 API 服务；currentUser/audit/logger 为 nil 时使用
// 安全默认。store 为 nil 时 handler 返回 STORAGE_UNAVAILABLE。
func New(store Store, currentUser func(*http.Request) (model.User, bool), audit func(*http.Request, model.User, string, string, string), logger *zap.Logger) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	if audit == nil {
		audit = func(*http.Request, model.User, string, string, string) {}
	}
	return &Server{store: store, currentUser: currentUser, audit: audit, logger: logger}
}

// RegisterProjectRoutes 注册项目级应用中心路由（原
// registerApplicationCenterRoutes，挂在 /api/v1/projects/{projectId}
// 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerApplicationCenterRoutes(project)
}

// RegisterPlatformProjectRoutes 只注册平台侧应用配置路由。
func (s *Server) RegisterPlatformProjectRoutes(project chi.Router) {
	s.registerPlatformApplicationCenterRoutes(project)
}

// RegisterEmergencyProjectRoutes 只注册急诊侧应用中心入口。
func (s *Server) RegisterEmergencyProjectRoutes(project chi.Router) {
	s.registerEmergencyApplicationCenterRoutes(project)
}
