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
	// GET /first-aid/encounters/{encounterId}/events：查询就诊操作时间轴。
	project.Get("/first-aid/encounters/{encounterId}/events", s.apiProjectFirstAidEncounterEvents)
	// Deprecated: dynamic-forms / dynamic-form-records（含 first-aid/
	// 别名）已迁独立 forms 服务（cmd/forms，默认 8900，独立库 emis_forms），
	// 本服务不再注册；旧 handler 保留至数据迁移完成以便回滚。

}
