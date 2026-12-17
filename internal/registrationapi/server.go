package registrationapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/registration"
)

// Store 是 handler 直接调用的登记域持久化面，由 registrationstore 实现。
type Store interface {
	GetRegistrationEditDetail(ctx context.Context, projectID, emgSeq int64, user model.User) (model.RegistrationEditDetail, error)
	ListRegistrationEditDictionaries(ctx context.Context, projectID int64, typeCode string) (map[string][]model.RegistrationEditDictionaryItem, error)
	ListRegistrationEditBeds(ctx context.Context, projectID, emgSeq int64, typeCode string, user model.User) ([]model.RegistrationEditBed, error)
	UpdateRegistrationEditAudited(ctx context.Context, projectID int64, user model.User, input model.RegistrationEditInput, event model.RegistrationEditAuditEvent) (model.RegistrationEditDetail, error)
	ListRegistrationEditDepartments(ctx context.Context, projectID int64, condition string, pageNum, pageSize int) (model.RegistrationEditDepartmentPage, error)
	ListRegistrationEditOutcomes(ctx context.Context, projectID, emgSeq int64, user model.User) ([]model.RegistrationEditOutcome, error)
	UpdateRegistrationEditOutcomeTimeAudited(ctx context.Context, projectID int64, user model.User, input model.RegistrationEditOutcomeInput, event model.RegistrationEditAuditEvent) (model.RegistrationEditOutcome, error)
	DeleteRegistrationEditOutcomeAudited(ctx context.Context, projectID, sqlSeq, version int64, user model.User, event model.RegistrationEditAuditEvent) error
	ListConsultationRegistrations(ctx context.Context, projectID int64, user model.User, query model.ConsultationRegistrationListQuery) ([]model.ConsultationRegistrationRow, error)
	SignConsultationRegistrations(ctx context.Context, projectID int64, user model.User, input model.ConsultationRegistrationSignInput, event model.ConsultationRegistrationAuditEvent) error
}

// Server 是登记域 HTTP 接口层（第 2b 步自 internal/httpapi 搬出）。
// currentUser/audit 由装配方注入，签名与原 httpapi.Server 方法一致。
type Server struct {
	service     *registration.Service
	store       Store
	currentUser func(*http.Request) (model.User, bool)
	audit       func(*http.Request, model.User, string, string, string)
}

// New 构造登记 API 服务；currentUser/audit 为 nil 时使用安全默认。
func New(service *registration.Service, store Store, currentUser func(*http.Request) (model.User, bool), audit func(*http.Request, model.User, string, string, string)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	if audit == nil {
		audit = func(*http.Request, model.User, string, string, string) {}
	}
	return &Server{service: service, store: store, currentUser: currentUser, audit: audit}
}

// RegisterProjectRoutes 注册项目级登记路由（原 registerRegistrationEditRoutes
// 9 条 + router.go 内联 registrations 3 条与 consultation-registration 2 条，
// 挂在 /api/v1/projects/{projectId} 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	s.registerRegistrationEditRoutes(project)
	project.Handle("/registrations/{resource}", http.HandlerFunc(s.apiProjectRegistrations))
	project.Handle("/registrations/{resource}/{resourceId}", http.HandlerFunc(s.apiProjectRegistrations))
	project.Handle("/registrations/{resource}/{resourceId}/{subresource}", http.HandlerFunc(s.apiProjectRegistrations))
	project.Handle("/consultation-registration/consultants", http.HandlerFunc(s.apiProjectConsultationRegistration))
	project.Handle("/consultation-registration/sign", http.HandlerFunc(s.apiProjectConsultationRegistration))
}

// IsProjectRegistrationPath 供 httpapi 兼容路由分发判断登记路径。
func IsProjectRegistrationPath(path string) bool {
	return isProjectRegistrationPath(path)
}

// ApiProjectRegistrations 供 httpapi 兼容路由分发直达登记处理函数。
func (s *Server) ApiProjectRegistrations(w http.ResponseWriter, r *http.Request) {
	s.apiProjectRegistrations(w, r)
}
