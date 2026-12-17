package triageapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/triage"
)

// Store 是 handler 直接调用的持久化面（过渡期由 httpapi 注入 dataStore，
// 其中 ListPatients/ListTriageReminderPatients 属其他域，
// 待对应域搬迁后收窄；其余方法已在 triagestore 实现）。
// 注意：ListPatients/ListTriageReminderPatients/ListRegistrationEditDepartments
// 的参数与返回类型按调用点推断，Mac 编译时核对。
type Store interface {
	ListPatients(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) (model.PatientPage, error)
	ListTriageReminderPatients(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) ([]model.Patient, error)
}

// RegistrationStore 是登记域已搬出的持久化面（原 legacy 接口中的
// ListRegistrationEdit* 两方法，登记域搬迁后改走 registrationstore）。
type RegistrationStore interface {
	ListRegistrationEditDictionaries(ctx context.Context, projectID int64, typeCode string) (map[string][]model.RegistrationEditDictionaryItem, error)
	ListRegistrationEditDepartments(ctx context.Context, projectID int64, condition string, pageNum, pageSize int) (model.RegistrationEditDepartmentPage, error)
}

type TriageStore interface {
	ListPreTriageFormParameters(ctx context.Context, projectID int64, parameterType string) ([]model.PreTriageFormParameter, error)
	ListPreTriageAvailableBeds(ctx context.Context, projectID int64) (map[string][]model.RegistrationEditBed, error)
	SearchPreTriageImpressions(ctx context.Context, projectID int64, condition string, user model.User) ([]model.PreTriageImpression, error)
	CreatePreTriageImpression(ctx context.Context, projectID int64, user model.User, value string, event model.RegistrationEditAuditEvent) (model.PreTriageImpression, error)
	ListMassCasualtyEvents(ctx context.Context, projectID int64, user model.User, query triage.MassCasualtyEventQuery) (triage.MassCasualtyEventPage, error)
	LatestPreTriageRegistrationByCard(ctx context.Context, projectID int64, visitCard string, user model.User) (model.RegistrationEditDetail, error)
	CreatePreTriageRegistration(ctx context.Context, projectID int64, user model.User, input model.PreTriageRegistrationInput, event model.RegistrationEditAuditEvent) (model.PreTriageRegistrationResult, error)
}

// Server 是分诊/群伤域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
type Server struct {
	service                   *triage.Service
	massCasualtyService       *triage.MassCasualtyService
	massCasualtyMemberService *triage.MassCasualtyMemberService
	store                     TriageStore
	legacy                    Store
	registrationStore         RegistrationStore
	currentUser               func(*http.Request) (model.User, bool)
	audit                     func(*http.Request, model.User, string, string, string)
	logger                    *zap.Logger
}

func (s *Server) zapLogger() *zap.Logger {
	if s.logger != nil {
		return s.logger
	}
	return zap.NewNop()
}

// New 构造分诊 API 服务；currentUser/audit 为 nil 时使用安全默认。
func New(service *triage.Service, massCasualty *triage.MassCasualtyService, members *triage.MassCasualtyMemberService, store TriageStore, legacy Store, registrationStore RegistrationStore, currentUser func(*http.Request) (model.User, bool), audit func(*http.Request, model.User, string, string, string)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	if audit == nil {
		audit = func(*http.Request, model.User, string, string, string) {}
	}
	return &Server{service: service, massCasualtyService: massCasualty, massCasualtyMemberService: members, store: store, legacy: legacy, registrationStore: registrationStore, currentUser: currentUser, audit: audit}
}

// RegisterProjectRoutes 注册项目级分诊/预检/群伤路由（原 registerPreTriageRoutes
// 8 条 + router.go 内联 11 条，挂在 /api/v1/projects/{projectId} 组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	project.Get("/pre-triage/dictionaries", s.apiPreTriageDictionaries)
	project.Get("/pre-triage/base-parm-code", s.apiPreTriageFormParameters)
	project.Get("/pre-triage/impressions", s.apiPreTriageImpressions)
	project.Post("/pre-triage/impressions", s.apiPreTriageImpressionCreate)
	project.Get("/pre-triage/mass-casualty-events", s.apiPreTriageMassCasualtyEvents)
	project.Get("/pre-triage/patients/lookup", s.apiPreTriagePatientLookup)
	project.Get("/pre-triage/registrations", s.apiPreTriageRegistrationList)
	project.Post("/pre-triage/registrations", s.apiPreTriageRegistrationCreate)
	project.Get("/pre-triage/outtimelist", s.apiProjectTriageTimeoutReminders)
	project.Get("/triage-room/outtimelist", s.apiProjectTriageTimeoutReminders)
	project.Handle("/triage/timeout-rules", http.HandlerFunc(s.apiProjectTriageTimeoutRules))
	project.Handle("/triage/mass-casualty-events", http.HandlerFunc(s.apiProjectMassCasualtyEvents))
	project.Handle("/triage/mass-casualty-events/{eventId}", http.HandlerFunc(s.apiProjectMassCasualtyEvents))
	// coordinations 两条路由 handler 未随本域搬迁，仍由 httpapi 注册。
	project.Handle("/triage/mass-casualty-events/{eventId}/members", http.HandlerFunc(s.apiProjectMassCasualtyMembers))
	project.Handle("/triage/mass-casualty-events/{eventId}/members/emergency-registration", http.HandlerFunc(s.apiProjectMassCasualtyEmergencyRegistration))
	project.Handle("/triage/mass-casualty-events/{eventId}/members/{memberId}", http.HandlerFunc(s.apiProjectMassCasualtyMembers))
	project.Handle("/triage/mass-casualty-statistics", http.HandlerFunc(s.apiProjectMassCasualtyStatistics))
}
