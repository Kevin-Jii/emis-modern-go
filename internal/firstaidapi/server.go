package firstaidapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/firstaid"
	"emis-unified-go/internal/model"
)

// Server 是急救域 HTTP 接口层（第 2a 步自 internal/httpapi 搬出）。
// currentUser/audit 由装配方注入，签名与原 httpapi.Server 方法一致。
type Server struct {
	service     *firstaid.Service
	currentUser func(*http.Request) (model.User, bool)
	audit       func(*http.Request, model.User, string, string, string)
}

// New 构造急救 API 服务；currentUser/audit 为 nil 时使用安全默认
// （currentUser 恒返回未登录，audit 空操作）。
func New(service *firstaid.Service, currentUser func(*http.Request) (model.User, bool), audit func(*http.Request, model.User, string, string, string)) *Server {
	if currentUser == nil {
		currentUser = func(*http.Request) (model.User, bool) { return model.User{}, false }
	}
	if audit == nil {
		audit = func(*http.Request, model.User, string, string, string) {}
	}
	return &Server{service: service, currentUser: currentUser, audit: audit}
}

// RegisterProjectRoutes 注册项目级急救路由（原 httpapi.registerFirstAidRoutes，
// 挂在 /api/v1/projects/{projectId} 路由组内）。
func (s *Server) RegisterProjectRoutes(project chi.Router) {
	// GET /first-aid/bootstrap：查询院前急救初始化数据。
	project.Get("/first-aid/bootstrap", s.apiProjectFirstAidBootstrap)
	project.Get("/first-aid/patients", s.apiProjectFirstAidPatients)
	project.Post("/first-aid/patients", s.apiProjectFirstAidPatients)
	project.Get("/first-aid/patients/{patientId}", s.apiProjectFirstAidPatient)
	project.Put("/first-aid/patients/{patientId}", s.apiProjectFirstAidPatient)
	project.Get("/first-aid/patients/{patientId}/encounters", s.apiProjectFirstAidPatientEncounters)
	project.Post("/first-aid/patients/{patientId}/encounters", s.apiProjectFirstAidPatientEncounters)
	project.Post("/first-aid/encounters/{encounterId}/transitions", s.apiProjectFirstAidEncounterTransition)
	// GET /dynamic-forms：查询院前急救动态表单。
	project.Get("/dynamic-forms", s.apiProjectFirstAidDynamicForms)
	// PUT /dynamic-forms/{formId}：完整更新院前急救动态表单。
	project.Put("/dynamic-forms/{formId}", s.apiProjectFirstAidDynamicForm)
	// DELETE /dynamic-forms/{formId}：删除院前急救动态表单。
	project.Delete("/dynamic-forms/{formId}", s.apiProjectFirstAidDynamicForm)
	// GET /dynamic-form-records：查询院前急救动态表单记录。
	project.Get("/dynamic-form-records", s.apiProjectFirstAidDynamicFormRecords)
	// POST /dynamic-form-records：创建或提交院前急救动态表单记录。
	project.Post("/dynamic-form-records", s.apiProjectFirstAidDynamicFormRecords)
	// GET /dynamic-form-records/{recordId}：查询院前急救动态表单记录。
	project.Get("/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
	// PUT /dynamic-form-records/{recordId}：完整更新院前急救动态表单记录。
	project.Put("/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
	// DELETE /dynamic-form-records/{recordId}：删除院前急救动态表单记录。
	project.Delete("/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
	// 关键逻辑：保留旧版数据或调用契约。
	// GET /first-aid/dynamic-forms：查询院前急救动态表单。
	project.Get("/first-aid/dynamic-forms", s.apiProjectFirstAidDynamicForms)
	// PUT /first-aid/dynamic-forms/{formId}：完整更新院前急救动态表单。
	project.Put("/first-aid/dynamic-forms/{formId}", s.apiProjectFirstAidDynamicForm)
	// DELETE /first-aid/dynamic-forms/{formId}：删除院前急救动态表单。
	project.Delete("/first-aid/dynamic-forms/{formId}", s.apiProjectFirstAidDynamicForm)
	// GET /first-aid/dynamic-form-records：查询院前急救动态表单记录。
	project.Get("/first-aid/dynamic-form-records", s.apiProjectFirstAidDynamicFormRecords)
	// POST /first-aid/dynamic-form-records：创建或提交院前急救动态表单记录。
	project.Post("/first-aid/dynamic-form-records", s.apiProjectFirstAidDynamicFormRecords)
	// GET /first-aid/dynamic-form-records/{recordId}：查询院前急救动态表单记录。
	project.Get("/first-aid/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
	// PUT /first-aid/dynamic-form-records/{recordId}：完整更新院前急救动态表单记录。
	project.Put("/first-aid/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
	// DELETE /first-aid/dynamic-form-records/{recordId}：删除院前急救动态表单记录。
	project.Delete("/first-aid/dynamic-form-records/{recordId}", s.apiProjectFirstAidDynamicFormRecord)
}
