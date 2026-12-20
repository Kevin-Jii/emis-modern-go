package formsapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/forms"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/model"
)

// AuditFunc 写审计日志（动态表单独立进程写本库 audit_logs）。
type AuditFunc func(r *http.Request, user model.User, module, action, detail string)

// Handler 组装动态表单独立进程（cmd/forms，默认端口 8900）的路由：
// 健康检查、全局与项目级动态表单路由。认证走 platform introspection
// （identity.Verifier，含 JWKS 本地验签与缓存）。
func Handler(service *forms.Service, verifier identity.Verifier, audit AuditFunc) http.Handler {
	server := New(service, func(r *http.Request) (model.User, bool) {
		if verifier == nil {
			return model.User{}, false
		}
		principal, err := verifier.Verify(r.Context(), apihelper.BearerToken(r))
		if err != nil {
			return model.User{}, false
		}
		return model.UserFromPrincipal(principal), true
	}, audit)
	router := chi.NewRouter()
	router.Use(httpresponse.Middleware)
	router.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		server.writeJSON(w, http.StatusOK, map[string]any{
			"code": http.StatusOK, "service": "emis-forms", "status": "ok",
		})
	})
	server.RegisterGlobalRoutes(router)
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		server.writeAPIError(w, http.StatusNotFound, "SERVICE_ROUTE_NOT_FOUND", "接口不属于动态表单服务")
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		server.writeAPIError(w, http.StatusNotFound, "SERVICE_ROUTE_NOT_FOUND", "接口不属于动态表单服务")
	})
	return router
}

// authenticatedUser 是动态表单服务的认证入口：校验登录后注入三期
// 当前院区上下文（X-Campus-ID 头优先、campusId/campus_id 兼容，
// 按用户归属校验，非法/越界 403），handler 后续 r.Context() 带院区。
func (s *Server) authenticatedUser(w http.ResponseWriter, r *http.Request) (model.User, bool) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return model.User{}, false
	}
	if !apihelper.AttachCampusContext(w, r, user) {
		return model.User{}, false
	}
	return user, true
}
