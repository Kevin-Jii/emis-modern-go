package firstaidapi

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/firstaid"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/model"
)

// AuditFunc 写审计日志（急救独立进程写本库 audit_logs）。
type AuditFunc func(r *http.Request, user model.User, module, action, detail string)

// Handler 组装急救独立进程的路由：健康检查、全局动态表单、项目级急救路由。
// 认证走 platform introspection（identity.Verifier，含 JWKS 本地验签与缓存）。
func Handler(service *firstaid.Service, verifier identity.Verifier, audit AuditFunc) http.Handler {
	server := New(service, func(r *http.Request) (model.User, bool) {
		if verifier == nil {
			return model.User{}, false
		}
		principal, err := verifier.Verify(r.Context(), bearerToken(r))
		if err != nil {
			return model.User{}, false
		}
		return model.UserFromPrincipal(principal), true
	}, audit)
	router := chi.NewRouter()
	router.Use(httpresponse.Middleware)
	router.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		server.writeJSON(w, http.StatusOK, map[string]any{
			"code": http.StatusOK, "service": "emis-firstaid", "status": "ok",
		})
	})
	router.Get("/api/v1/dynamic-forms", server.ApiGlobalDynamicForms)
	router.Put("/api/v1/dynamic-forms/{formId}", server.ApiGlobalDynamicForm)
	router.Delete("/api/v1/dynamic-forms/{formId}", server.ApiGlobalDynamicForm)
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	return router
}

func bearerToken(r *http.Request) string {
	if token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")); token != "" {
		return token
	}
	if token := strings.TrimSpace(r.URL.Query().Get("access_token")); token != "" {
		return token
	}
	if cookie, err := r.Cookie("emis_access_token"); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}
