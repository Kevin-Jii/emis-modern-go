package personnelapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/model"
)

// Store 是 handler 直接调用的人员维护域持久化面，由 personnelstore 实现。
type Store interface {
	ListPersonnelStaff(ctx context.Context, projectID int64, user model.User, query model.PersonnelPageQuery) (model.PersonnelStaffPage, error)
	ListPersonnelCandidates(ctx context.Context, projectID int64, user model.User, query model.PersonnelPageQuery) (model.PersonnelCandidatePage, error)
	AssignPersonnelStaffAudited(ctx context.Context, projectID int64, user model.User, employeeNumbers []string, event model.PersonnelAuditEvent) error
	UpdatePersonnelStaffAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelStaffUpdateInput, event model.PersonnelAuditEvent) (model.PersonnelStaff, error)
	DeletePersonnelStaffAudited(ctx context.Context, projectID, staffID, version int64, user model.User, event model.PersonnelAuditEvent) error
	ReorderPersonnelStaffAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelStaffOrderBatchInput, event model.PersonnelAuditEvent) error
	ListPersonnelShifts(ctx context.Context, projectID int64, query model.PersonnelShiftQuery) (model.PersonnelShiftPage, error)
	CreatePersonnelShiftAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelShiftInput, event model.PersonnelAuditEvent) (model.PersonnelShift, error)
	UpdatePersonnelShiftAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelShiftInput, event model.PersonnelAuditEvent) (model.PersonnelShift, error)
	SetPersonnelShiftStateAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelShiftStateInput, event model.PersonnelAuditEvent) (model.PersonnelShift, error)
	ReorderPersonnelShiftsAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelShiftReorderInput, event model.PersonnelAuditEvent) error
	DeletePersonnelShiftAudited(ctx context.Context, projectID, shiftID, version int64, user model.User, event model.PersonnelAuditEvent) error
	ListPersonnelWeeklySchedule(ctx context.Context, projectID int64, user model.User, weekDates []string) (model.PersonnelWeeklySchedule, error)
	SavePersonnelWeeklyScheduleAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelWeeklyScheduleInput, event model.PersonnelAuditEvent) (model.PersonnelWeeklySchedule, error)
	ListPersonnelHandovers(ctx context.Context, projectID int64, user model.User, query model.PersonnelHandoverQuery) (model.PersonnelHandoverPage, error)
	GetPersonnelHandover(ctx context.Context, projectID, handoverID int64, user model.User) (model.PersonnelHandover, error)
	CreatePersonnelHandoverAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelHandoverInput, event model.PersonnelAuditEvent) (model.PersonnelHandover, error)
	UpdatePersonnelHandoverAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelHandoverInput, event model.PersonnelAuditEvent) (model.PersonnelHandover, error)
	DeletePersonnelHandoverAudited(ctx context.Context, projectID, handoverID, version int64, user model.User, event model.PersonnelAuditEvent) error
	AffirmPersonnelHandoverAudited(ctx context.Context, projectID, handoverID, version int64, user model.User, event model.PersonnelAuditEvent) (model.PersonnelHandover, error)
	SearchPersonnelDoctors(ctx context.Context, projectID int64, user model.User, condition string) ([]model.PersonnelUserReference, error)
	ListPersonnelMorningMeetings(ctx context.Context, projectID int64, user model.User, query model.PersonnelMorningMeetingQuery) (model.PersonnelMorningMeetingPage, error)
	SavePersonnelMorningMeetingAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelMorningMeetingInput, event model.PersonnelAuditEvent) (model.PersonnelMorningMeeting, error)
	DeletePersonnelMorningMeetingAudited(ctx context.Context, projectID, meetingID, version int64, user model.User, event model.PersonnelAuditEvent) error
}

// Server 是人员维护域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// 本域无独立 service 层、审计在 store 事务内落库、无旧版兼容入口，
// handler 直连 store；currentUser 由装配方注入，签名与原 httpapi.Server
// 方法一致。
type Server struct {
	store       Store
	currentUser func(*http.Request) (model.User, bool)
}

// New 构造人员维护 API 服务；currentUser 为 nil 时使用安全默认。
// store 为 nil 时 handler 按原语义返回 STORAGE_UNAVAILABLE。
func New(store Store, currentUser func(*http.Request) (model.User, bool)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	return &Server{store: store, currentUser: currentUser}
}

// RegisterProjectRoutes 注册项目级人员维护路由（原
// registerPersonnelMaintenanceRoutes，挂在 /api/v1/projects/{projectId}
// 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerPersonnelMaintenanceRoutes(project)
}
