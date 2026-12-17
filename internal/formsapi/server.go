package formsapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/forms"
	"emis-unified-go/internal/model"
)

// Server 是动态表单独立服务（cmd/forms，默认端口 8900）的 API 服务。
// currentUser/audit 由装配方注入，签名与原 firstaidapi.Server 一致。
// service 为 nil 时
// 构造空服务，handler 返回 500 而不是 panic。
type Server struct {
	service     *forms.Service
	currentUser func(*http.Request) (model.User, bool)
	audit       func(*http.Request, model.User, string, string, string)
}

func New(service *forms.Service, currentUser func(*http.Request) (model.User, bool), audit func(*http.Request, model.User, string, string, string)) *Server {
	if service == nil {
		service = forms.NewService(nil)
	}
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	if audit == nil {
		audit = func(*http.Request, model.User, string, string, string) {}
	}
	return &Server{service: service, currentUser: currentUser, audit: audit}
}

// RegisterGlobalRoutes 注册全局动态表单路由（原 firstaid 全局路由）。
func (s *Server) RegisterGlobalRoutes(router chi.Router) {
	router.Get("/api/v1/dynamic-forms", s.ApiGlobalDynamicForms)
	router.Put("/api/v1/dynamic-forms/{formId}", s.ApiGlobalDynamicForm)
	router.Delete("/api/v1/dynamic-forms/{formId}", s.ApiGlobalDynamicForm)
}

// RegisterProjectRoutes 注册项目级动态表单路由，含旧别名
// first-aid/dynamic-forms 与 first-aid/dynamic-form-records
// （原 firstaid 注册的全部动态表单路由，现由 forms 服务直服）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	project.Get("/dynamic-forms", s.apiProjectDynamicForms)
	project.Put("/dynamic-forms/{formId}", s.apiProjectDynamicForm)
	project.Delete("/dynamic-forms/{formId}", s.apiProjectDynamicForm)
	project.Get("/dynamic-form-records", s.apiProjectDynamicFormRecords)
	project.Post("/dynamic-form-records", s.apiProjectDynamicFormRecords)
	project.Get("/dynamic-form-records/{recordId}", s.apiProjectDynamicFormRecord)
	project.Put("/dynamic-form-records/{recordId}", s.apiProjectDynamicFormRecord)
	project.Delete("/dynamic-form-records/{recordId}", s.apiProjectDynamicFormRecord)
	project.Get("/first-aid/dynamic-forms", s.apiProjectDynamicForms)
	project.Put("/first-aid/dynamic-forms/{formId}", s.apiProjectDynamicForm)
	project.Delete("/first-aid/dynamic-forms/{formId}", s.apiProjectDynamicForm)
	project.Get("/first-aid/dynamic-form-records", s.apiProjectDynamicFormRecords)
	project.Post("/first-aid/dynamic-form-records", s.apiProjectDynamicFormRecords)
	project.Get("/first-aid/dynamic-form-records/{recordId}", s.apiProjectDynamicFormRecord)
	project.Put("/first-aid/dynamic-form-records/{recordId}", s.apiProjectDynamicFormRecord)
	project.Delete("/first-aid/dynamic-form-records/{recordId}", s.apiProjectDynamicFormRecord)
}
