package roomapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"emis-unified-go/internal/model"
)

// Store 是 handler 直接调用的抢救留观域持久化面，由 roomstore 实现。
type Store interface {
	CreateRoomObservationBedAudited(ctx context.Context, projectID int64, user model.User, input model.RoomObservationBedInput, event model.RoomObservationAuditEvent) (model.RoomObservationBed, error)
	UpdateRoomObservationBedAudited(ctx context.Context, projectID, bedID int64, user model.User, input model.RoomObservationBedInput, event model.RoomObservationAuditEvent) (model.RoomObservationBed, error)
	DeleteRoomObservationBedAudited(ctx context.Context, projectID, bedID, version int64, user model.User, event model.RoomObservationAuditEvent) error
	ListRoomObservationBeds(ctx context.Context, projectID int64, user model.User, query model.RoomObservationBedListQuery) ([]model.RoomObservationBed, error)
	ListRoomObservationWaitingPatients(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) (model.PatientPage, error)
	MoveRoomObservationPatient(ctx context.Context, projectID int64, user model.User, input model.RoomObservationMoveInput, event model.RoomObservationAuditEvent) (model.RoomObservationMoveResult, error)
	ClearRoomObservationBed(ctx context.Context, projectID int64, user model.User, input model.RoomObservationClearInput, event model.RoomObservationAuditEvent) (model.RoomObservationClearResult, error)
}

// PatientStore 是留观患者列表依赖的患者域查询面，由 patientstore 实现
// （接口注入，不直接依赖 patientstore 包）。
type PatientStore interface {
	ListPatients(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) (model.PatientPage, error)
}

// Server 是抢救留观域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// 本域无独立 service 层、审计在 store 事务内落库、无旧版兼容入口，
// handler 直连 store 与患者域查询面；currentUser/logger 由装配方注入，
// 签名与原 httpapi.Server 方法一致。
type Server struct {
	store        Store
	patientStore PatientStore
	currentUser  func(*http.Request) (model.User, bool)
	logger       *zap.Logger
}

// New 构造抢救留观 API 服务；currentUser/logger 为 nil 时使用安全默认。
// store/patientStore 为 nil 时 handler 返回 STORAGE_UNAVAILABLE。
func New(store Store, patientStore PatientStore, currentUser func(*http.Request) (model.User, bool), logger *zap.Logger) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	return &Server{store: store, patientStore: patientStore, currentUser: currentUser, logger: logger}
}

// RegisterProjectRoutes 注册项目级抢救留观路由（原
// registerRoomObservationRoutes，挂在 /api/v1/projects/{projectId}
// 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerRoomObservationRoutes(project)
}
