package coordinationapi

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/triage"
)

// Store 是 handler 直接调用的协同域持久化面（急诊协同与急诊首页统计），
// 由 coordinationstore 实现。
type Store interface {
	ListEmergencyCoordinationRecords(ctx context.Context, projectID int64, kind model.EmergencyCoordinationKind, user model.User, query model.EmergencyCoordinationQuery) (model.EmergencyCoordinationPage, error)
	GetEmergencyCoordinationRecord(ctx context.Context, projectID, recordID int64, kind model.EmergencyCoordinationKind, user model.User) (model.EmergencyCoordinationRecord, error)
	ListEmergencyCoordinationEvents(ctx context.Context, projectID, recordID int64, kind model.EmergencyCoordinationKind, user model.User) ([]model.EmergencyCoordinationEvent, error)
	CreateEmergencyCoordinationRecordAudited(ctx context.Context, projectID int64, kind model.EmergencyCoordinationKind, user model.User, input model.EmergencyCoordinationRecordInput, event model.EmergencyCoordinationAuditEvent) (model.EmergencyCoordinationRecord, error)
	UpdateEmergencyCoordinationRecordAudited(ctx context.Context, projectID, recordID int64, kind model.EmergencyCoordinationKind, user model.User, input model.EmergencyCoordinationUpdateInput, event model.EmergencyCoordinationAuditEvent) (model.EmergencyCoordinationRecord, error)
	TransitionEmergencyCoordinationRecordAudited(ctx context.Context, projectID, recordID int64, kind model.EmergencyCoordinationKind, user model.User, input model.EmergencyCoordinationTransitionInput, event model.EmergencyCoordinationAuditEvent) (model.EmergencyCoordinationRecord, error)
	AppendEmergencyCoordinationEventAudited(ctx context.Context, projectID, recordID int64, kind model.EmergencyCoordinationKind, user model.User, input model.EmergencyCoordinationEventInput, event model.EmergencyCoordinationAuditEvent) (model.EmergencyCoordinationEvent, error)
	EmergencyCoordinationSummary(ctx context.Context, projectID int64, kinds []model.EmergencyCoordinationKind, user model.User) ([]model.EmergencyCoordinationSummaryItem, error)
	EmergencyFourHourVisits(ctx context.Context, projectID int64, user model.User, start, end time.Time) ([]model.EmergencyChartRow, error)
	EmergencyHourlyVisits(ctx context.Context, projectID int64, user model.User, start, end time.Time) ([]model.EmergencyChartRow, error)
	EmergencyDailyVisits(ctx context.Context, projectID int64, user model.User, start, end time.Time) ([]model.EmergencyChartRow, error)
	EmergencyTriageLevels(ctx context.Context, projectID int64, user model.User, start, end time.Time) ([]model.EmergencyChartRow, error)
}

// Server 是协同域 HTTP 接口层（群伤协同、急诊协同、急诊首页，第 2b 步
// 自 internal/httpapi 搬出）。群伤协同经 triage.CoordinationService，
// 急诊协同/首页 handler 直连 store，审计在 store 事务内落库、无旧版
// 兼容入口；currentUser 由装配方注入，签名与原 httpapi.Server 方法一致。
type Server struct {
	store               Store
	coordinationService *triage.CoordinationService
	currentUser         func(*http.Request) (model.User, bool)
}

// New 构造协同 API 服务；currentUser 为 nil 时使用安全默认。
// store 为 nil 时急诊协同/首页 handler 返回 STORAGE_UNAVAILABLE。
func New(store Store, coordinationService *triage.CoordinationService, currentUser func(*http.Request) (model.User, bool)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	return &Server{store: store, coordinationService: coordinationService, currentUser: currentUser}
}

// RegisterProjectRoutes 注册项目级协同路由（原
// registerEmergencyHomepageRoutes 7 条 + registerEmergencyCoordinationRoutes
// 5 条 + router.go 内联 coordinations 2 条，挂在
// /api/v1/projects/{projectId} 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerEmergencyHomepageRoutes(project)
	s.registerEmergencyCoordinationRoutes(project)
	// 路由 /triage/mass-casualty-events/{eventId}/coordinations：由群伤协同处理，并按请求方法分派查询或变更操作。
	project.Handle("/triage/mass-casualty-events/{eventId}/coordinations", http.HandlerFunc(s.apiProjectMassCasualtyCoordinations))
	// 路由 /triage/mass-casualty-events/{eventId}/coordinations/{coordinationId}：由群伤协同处理，并按请求方法分派查询或变更操作。
	project.Handle("/triage/mass-casualty-events/{eventId}/coordinations/{coordinationId}", http.HandlerFunc(s.apiProjectMassCasualtyCoordinations))
}
