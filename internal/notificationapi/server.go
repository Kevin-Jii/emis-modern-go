package notificationapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/model"
)

// Store 是 handler 直接调用的通知域持久化面（项目级通知维护与用户
// 通知中心/SSE 摘要），由 notificationstore 实现。
type Store interface {
	ListProjectNotifications(ctx context.Context, projectID int64, query model.NotificationMaintenanceQuery) (model.NotificationPage, error)
	GetProjectNotification(ctx context.Context, projectID, notificationID int64) (model.Notification, error)
	CreateNotificationAudited(ctx context.Context, projectID int64, user model.User, input model.NotificationCreateInput, event model.NotificationAuditEvent) (model.Notification, error)
	UpdateNotificationAudited(ctx context.Context, projectID, notificationID, version int64, user model.User, input model.NotificationCreateInput, event model.NotificationAuditEvent) (model.Notification, int64, error)
	DeleteNotificationAudited(ctx context.Context, projectID, notificationID, version int64, user model.User, event model.NotificationAuditEvent) (int64, error)
	ListNotifications(ctx context.Context, recipientUserID int64, query model.NotificationQuery) (model.NotificationPage, error)
	NotificationSummary(ctx context.Context, recipientUserID int64) (model.NotificationSummary, error)
	MarkNotificationRead(ctx context.Context, recipientUserID, notificationID int64) error
	MarkAllNotificationsRead(ctx context.Context, recipientUserID int64) (int64, error)
	CreateNotification(ctx context.Context, input model.NotificationCreateInput) (model.Notification, error)
}

// Server 是通知域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// 本域无独立 service 层、审计在 store 事务内落库、无旧版兼容入口，
// handler 直连 store；SSE 推送 broker 随本域内聚构造；currentUser
// 由装配方注入，签名与原 httpapi.Server 方法一致。
type Server struct {
	store       Store
	broker      *notificationBroker
	currentUser func(*http.Request) (model.User, bool)
}

// New 构造通知 API 服务；currentUser 为 nil 时使用安全默认。
// store 为 nil 时 handler 返回 STORAGE_UNAVAILABLE。
func New(store Store, currentUser func(*http.Request) (model.User, bool)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	return &Server{store: store, broker: newNotificationBroker(), currentUser: currentUser}
}

// RegisterProjectRoutes 注册项目级通知维护路由（原
// registerNotificationMaintenanceRoutes，挂在
// /api/v1/projects/{projectId} 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerNotificationMaintenanceRoutes(project)
}

// ApiNotifications 供 httpapi 全局路由 GET /api/v1/notifications 直达
// 用户通知列表处理函数。
func (s *Server) ApiNotifications(w http.ResponseWriter, r *http.Request) {
	s.apiNotifications(w, r)
}

// ApiNotificationStream 供 httpapi 全局路由
// GET /api/v1/notifications/stream 直达 SSE 通知事件流处理函数。
func (s *Server) ApiNotificationStream(w http.ResponseWriter, r *http.Request) {
	s.apiNotificationStream(w, r)
}

// ApiNotificationsReadAll 供 httpapi 全局路由
// PUT /api/v1/notifications/read-all 直达全部标记已读处理函数。
func (s *Server) ApiNotificationsReadAll(w http.ResponseWriter, r *http.Request) {
	s.apiNotificationsReadAll(w, r)
}

// ApiNotificationRead 供 httpapi 全局路由
// PUT /api/v1/notifications/{notificationId}/read 直达单条标记已读
// 处理函数。
func (s *Server) ApiNotificationRead(w http.ResponseWriter, r *http.Request) {
	s.apiNotificationRead(w, r)
}
