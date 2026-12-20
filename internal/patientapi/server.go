package patientapi

import (
	"context"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nurseworkstation"
)

// Store 是 handler 直接调用的患者域持久化面，由 patientstore 实现。
type Store interface {
	ListPatients(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) (model.PatientPage, error)
	GetPatientByEmgSeq(ctx context.Context, projectID, emgSeq int64, user model.User) (model.Patient, error)
	ListPatientStatistics(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) (model.PatientStatistics, error)
	DeletePatientAudited(ctx context.Context, projectID, emgSeq, version int64, user model.User, event model.PatientOperationAuditEvent) error
	SignPatientAudited(ctx context.Context, projectID, emgSeq int64, input model.PatientSignatureInput, user model.User, event model.PatientOperationAuditEvent) (model.Patient, error)
	UpdatePatientGreenChannelAudited(ctx context.Context, projectID, emgSeq int64, input model.PatientGreenChannelInput, user model.User, event model.PatientOperationAuditEvent) (model.Patient, error)
	CreatePatientOutcomeAudited(ctx context.Context, projectID, emgSeq int64, user model.User, input model.PatientOutcomeCreateInput, event model.PatientOperationAuditEvent) (model.RegistrationEditOutcome, error)
	ListPatientVitalSigns(ctx context.Context, projectID, emgSeq int64, user model.User, startDate, endDate string) ([]model.PatientVitalSign, error)
	ListPatientHealthEducation(ctx context.Context, projectID, emgSeq int64, user model.User) ([]model.PatientHealthEducation, error)
	ListPatientHealthEducationCatalog(ctx context.Context, projectID int64) (model.PatientHealthEducationCatalog, error)
	CreatePatientHealthEducationAudited(ctx context.Context, projectID, emgSeq int64, user model.User, input model.PatientHealthEducationInput, event model.PatientOperationAuditEvent) (model.PatientHealthEducation, error)
	DeletePatientHealthEducationAudited(ctx context.Context, projectID, emgSeq, educationID, version int64, user model.User, event model.PatientOperationAuditEvent) error
	ListHealthEducationCatalogItems(ctx context.Context, projectID int64, user model.User, query model.HealthEducationCatalogItemQuery) ([]model.HealthEducationCatalogItem, error)
	GetHealthEducationCatalogItem(ctx context.Context, projectID, itemID int64, user model.User) (model.HealthEducationCatalogItem, error)
	CreateHealthEducationCatalogItemAudited(ctx context.Context, projectID int64, user model.User, input model.HealthEducationCatalogItemInput, event model.PatientOperationAuditEvent) (model.HealthEducationCatalogItem, error)
	UpdateHealthEducationCatalogItemAudited(ctx context.Context, projectID, itemID int64, user model.User, input model.HealthEducationCatalogItemInput, event model.PatientOperationAuditEvent) (model.HealthEducationCatalogItem, error)
	DeleteHealthEducationCatalogItemAudited(ctx context.Context, projectID, itemID, version int64, user model.User, event model.PatientOperationAuditEvent) error
	ListPatientVisitHistory(ctx context.Context, projectID, emgSeq int64, user model.User) ([]model.Patient, error)
	CreatePatientPrintJobAudited(ctx context.Context, projectID, emgSeq int64, user model.User, printType string, event model.PatientOperationAuditEvent) (model.PatientPrintJob, error)
}

// RegistrationStore 是转归查询依赖的登记域持久化面，由 registrationstore 实现。
type RegistrationStore interface {
	ListRegistrationEditOutcomes(ctx context.Context, projectID, emgSeq int64, user model.User) ([]model.RegistrationEditOutcome, error)
}

// LegacyStore 是旧版兼容入口解析院区依赖的项目查询面（过渡期由 httpapi 注入 dataStore）。
type LegacyStore interface {
	ProjectBySystemID(ctx context.Context, systemID string) (model.Project, error)
}

// Server 是患者域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// 本域无独立 service 层，handler 直连 store、登记域转归查询与护士工作站
// 服务；currentUser/currentUserFromToken/audit 由装配方注入，签名与原
// httpapi.Server 方法一致。
type Server struct {
	store                   Store
	registrationStore       RegistrationStore
	nurseWorkstationService *nurseworkstation.Service
	legacy                  LegacyStore
	currentUser             func(*http.Request) (model.User, bool)
	currentUserFromToken    func(context.Context, string) (model.User, bool)
	audit                   func(*http.Request, model.User, string, string, string)
}

// New 构造患者 API 服务；currentUser/currentUserFromToken/audit 为 nil 时使用安全默认。
// store 为 nil 时患者操作 handler 按原语义返回 STORAGE_UNAVAILABLE。
func New(store Store, registrationStore RegistrationStore, nurseWorkstationService *nurseworkstation.Service, legacy LegacyStore, currentUser func(*http.Request) (model.User, bool), currentUserFromToken func(context.Context, string) (model.User, bool), audit func(*http.Request, model.User, string, string, string)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	if currentUserFromToken == nil {
		currentUserFromToken = func(context.Context, string) (model.User, bool) { return model.User{}, false }
	}
	if audit == nil {
		audit = func(*http.Request, model.User, string, string, string) {}
	}
	return &Server{
		store: store, registrationStore: registrationStore,
		nurseWorkstationService: nurseWorkstationService, legacy: legacy,
		currentUser: currentUser, currentUserFromToken: currentUserFromToken, audit: audit,
	}
}

// RegisterProjectRoutes 注册项目级患者路由（原 registerPatientOperationRoutes
// 17 条 + router.go 内联 patients 2 条与绿色通道 1 条，挂在
// /api/v1/projects/{projectId} 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerPatientOperationRoutes(project)
	s.registerHealthEducationCatalogRoutes(project)
	// GET /patients：查询患者。
	project.Get("/patients", s.apiProjectPatients)
	// GET /patients/fields：查询患者。
	project.Get("/patients/fields", s.apiProjectPatients)
	// GET /triage-room/emg-inf-list-by-grn-chl：查询绿色通道患者。
	project.Get("/triage-room/emg-inf-list-by-grn-chl", s.apiProjectGreenWayPatients)
}

// IsProjectPatientPath 供 httpapi 兼容路由分发判断患者路径。
func IsProjectPatientPath(path string) bool {
	return isProjectPatientPath(path)
}

// ApiProjectPatients 供 httpapi 兼容路由分发直达患者处理函数。
func (s *Server) ApiProjectPatients(w http.ResponseWriter, r *http.Request) {
	s.apiProjectPatients(w, r)
}

// LegacyPatientList 供 httpapi 旧版兼容入口直达患者列表处理函数。
func (s *Server) LegacyPatientList(w http.ResponseWriter, r *http.Request, payload url.Values, path string) {
	s.legacyPatientList(w, r, payload, path)
}

// ResolveLegacyProject 供 httpapi 旧版兼容入口解析院区项目。
func (s *Server) ResolveLegacyProject(r *http.Request, payload url.Values, user model.User) (int64, error) {
	return s.resolveLegacyProject(r, payload, user)
}
