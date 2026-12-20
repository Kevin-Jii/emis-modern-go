// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：router.go
// 功能说明：负责统一注册 HTTP 中间件、公共接口、项目级接口及旧版兼容回退入口。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"crypto/rand"
	"emis-unified-go/internal/formsapi"
	"emis-unified-go/internal/httpresponse"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/patientapi"
	"emis-unified-go/internal/registrationapi"
	"encoding/hex"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

const requestIDHeader = "X-Request-ID"

var fallbackRequestID atomic.Uint64

// routes 按 profile 显式注册路由：platform 只注册平台路由并代理业务路由，
// emergency 只注册急诊路由，unified 注册全部（医美始终代理）。
func (s *Server) routes() http.Handler {
	router := chi.NewRouter()
	router.Use(s.accessLogMiddleware)
	router.Use(httpresponse.Middleware)
	router.Use(s.corsMiddleware)
	router.Use(s.recoveryMiddleware)
	router.Get("/healthz", s.apiServiceHealth)
	profile := normalizeProfile(s.profile)
	switch profile {
	case ProfilePlatform:
		s.registerPlatformGlobalRoutes(router)
		s.registerLegacyProxyRoutes(router, []string{"/emis", "/cdr/emis"}, s.config.Services.EmergencyURL)
		// 动态表单为独立服务（cmd/forms，默认 8900）：全局与项目级
		// 路由均代理到 forms 服务。
		s.registerFormsProxyGlobalRoutes(router)
		s.registerLegacyProxyRoutes(router, []string{"/firstaid", "/cdr/firstaid"}, s.config.Services.FirstAidURL)
		router.Route("/api/v1/projects/{projectId}", func(project chi.Router) {
			s.registerPlatformProjectRoutes(project)
			s.registerBusinessProxyProjectRoutes(project)
		})
		router.NotFound(s.ServeHTTP)
		router.MethodNotAllowed(s.ServeHTTP)
	case ProfileEmergency:
		router.Route("/api/v1/projects/{projectId}", s.registerEmergencyProjectRoutes)
		router.NotFound(s.emergencyNotFound)
		router.MethodNotAllowed(s.emergencyNotFound)
	case ProfileFirstAid:
		router.Route("/api/v1/projects/{projectId}", s.firstAidAPI.RegisterProjectRoutes)
		router.NotFound(s.serviceNotFound("急救"))
		router.MethodNotAllowed(s.serviceNotFound("急救"))
	case ProfileAesthetic:
		router.NotFound(s.serviceNotFound("医美"))
		router.MethodNotAllowed(s.serviceNotFound("医美"))
	default: // unified
		s.registerPlatformGlobalRoutes(router)
		s.registerFormsProxyGlobalRoutes(router)
		router.Route("/api/v1/projects/{projectId}", func(project chi.Router) {
			s.registerPlatformProjectRoutes(project)
			s.registerEmergencyProjectRoutes(project)
			s.firstAidAPI.RegisterProjectRoutes(project)
			s.registerFormsProxyProjectRoutes(project)
			s.registerAestheticProxyProjectRoutes(project)
		})
		router.NotFound(s.ServeHTTP)
		router.MethodNotAllowed(s.ServeHTTP)
	}
	return router
}

// registerPlatformGlobalRoutes 注册 platform 全局路由。
func (s *Server) registerPlatformGlobalRoutes(router chi.Router) {
	router.Handle("/.well-known/jwks.json", http.HandlerFunc(s.apiJWKS))
	router.Post("/oauth2/introspect", s.apiTokenIntrospection)
	router.Handle("/api/v1/modules/not-menu-permission", http.HandlerFunc(s.apiNotMenuPermission))
	router.Get("/api/v1/notifications", s.notificationAPI.ApiNotifications)
	router.Get("/api/v1/notifications/stream", s.notificationAPI.ApiNotificationStream)
	router.Put("/api/v1/notifications/read-all", s.notificationAPI.ApiNotificationsReadAll)
	router.Put("/api/v1/notifications/{notificationId}/read", s.notificationAPI.ApiNotificationRead)
	// 桌面端版本发布：公开接口（未登录也要查更新/拉清单），
	// 只注册在 platform/unified，不进业务服务。
	router.Get("/api/v1/desktop/version", s.apiDesktopVersion)
	router.Get("/api/v1/desktop/updates/{file}", s.apiDesktopUpdateFile)
	router.Head("/api/v1/desktop/updates/{file}", s.apiDesktopUpdateFile)
	s.registerKnowledgePages(router)
}

// registerKnowledgePages 注册知识库与字典的平台页面路由。
func (s *Server) registerKnowledgePages(router chi.Router) {
	router.Get("/knowledge-base", s.pageKnowledgeBase)
	router.Post("/knowledge-base/libraries/create", s.pageKnowledgeBaseLibraryCreate)
	router.Post("/knowledge-base/libraries/{knowledgeBaseId}/update", s.pageKnowledgeBaseLibraryUpdate)
	router.Post("/knowledge-base/libraries/{knowledgeBaseId}/delete", s.pageKnowledgeBaseLibraryDelete)
	router.Post("/knowledge-base/nodes/create", s.pageKnowledgeBaseNodeCreate)
	router.Post("/knowledge-base/nodes/{nodeId}/update", s.pageKnowledgeBaseNodeUpdate)
	router.Post("/knowledge-base/nodes/{nodeId}/delete", s.pageKnowledgeBaseNodeDelete)
	router.Post("/knowledge-base/departments/{departmentId}/permissions", s.pageKnowledgeBaseDepartmentPermissions)
	router.Post("/knowledge-base/import", s.pageKnowledgeBaseExcelImport)
	router.Get("/knowledge-base/libraries/{knowledgeBaseId}/export", s.pageKnowledgeBaseLibraryExport)
	router.Get("/knowledge-base/nodes/{nodeId}/options/export", s.pageKnowledgeBaseNodeOptionsExport)
	router.Get("/surgery-dictionary", s.pageSurgeryDictionary)
	router.Post("/surgery-dictionary/create", s.pageSurgeryDictionaryCreate)
	router.Post("/surgery-dictionary/{entryId}/update", s.pageSurgeryDictionaryUpdate)
	router.Post("/surgery-dictionary/{entryId}/delete", s.pageSurgeryDictionaryDelete)
	router.Post("/surgery-dictionary/import", s.pageSurgeryDictionaryImport)
	router.Get("/surgery-dictionary/export", s.pageSurgeryDictionaryExport)
	router.Get("/disease-dictionary", s.pageDiseaseDictionary)
	router.Post("/disease-dictionary/create", s.pageDiseaseDictionaryCreate)
	router.Post("/disease-dictionary/{entryId}/update", s.pageDiseaseDictionaryUpdate)
	router.Post("/disease-dictionary/{entryId}/delete", s.pageDiseaseDictionaryDelete)
	router.Post("/disease-dictionary/import", s.pageDiseaseDictionaryImport)
	router.Get("/disease-dictionary/export", s.pageDiseaseDictionaryExport)
}

// registerPlatformProjectRoutes 注册 platform 项目级路由。
func (s *Server) registerPlatformProjectRoutes(project chi.Router) {
	s.registerPlatformFileRoutes(project)
	project.Get("/knowledge-base/libraries", s.apiProjectKnowledgeBaseLibraries)
	project.Get("/knowledge-base/libraries/{knowledgeBaseId}/nodes", s.apiProjectKnowledgeBaseNodes)
	s.registerKnowledgeDictionaryRoutes(project)
	s.registerKnowledgeBaseManagementRoutes(project)
	s.applicationAPI.RegisterPlatformProjectRoutes(project)
	s.notificationAPI.RegisterProjectRoutes(project)
	s.thirdPartyAPI.RegisterProjectRoutes(project)
	project.Get("/dictionaries/items", s.apiProjectDictionaryItems)
	project.Get("/users", s.apiProjectUserDirectory)
	project.Get("/users/roles", s.apiProjectUserRoles)
	project.Handle("/not-menu-imitate-login/entry", http.HandlerFunc(s.apiProjectImitateLogin))
	project.Handle("/not-third-login/entry", http.HandlerFunc(s.apiProjectNotThirdLogin))
	project.Handle("/third-login-for-szyyy/entry", http.HandlerFunc(s.apiProjectThirdLoginForSzyyy))
	project.Get("/not-menu-iframe", s.apiProjectNotMenuIframe)
	project.Handle("/not-menu-iframe-print/capability", http.HandlerFunc(s.apiProjectIframePrintCapability))
}

// registerEmergencyProjectRoutes 注册急诊项目级路由（各域 API）。
func (s *Server) registerEmergencyProjectRoutes(project chi.Router) {
	s.applicationAPI.RegisterEmergencyProjectRoutes(project)
	s.coordinationAPI.RegisterProjectRoutes(project)
	s.timelineAPI.RegisterProjectRoutes(project)
	s.documentAPI.RegisterProjectRoutes(project)
	s.baseDataAPI.RegisterProjectRoutes(project)
	s.nursingAPI.RegisterProjectRoutes(project)
	s.personnelAPI.RegisterProjectRoutes(project)
	s.qualityAPI.RegisterProjectRoutes(project)
	s.registrationAPI.RegisterProjectRoutes(project)
	s.triageAPI.RegisterProjectRoutes(project)
	s.equipmentAPI.RegisterProjectRoutes(project)
	s.roomAPI.RegisterProjectRoutes(project)
	s.patientAPI.RegisterProjectRoutes(project)
	s.workstationAPI.RegisterProjectRoutes(project)
}

// registerBusinessProxyProjectRoutes 为 platform 注册业务服务项目级代理路由：
// 模式由 emergency/firstaid 实际注册表枚举生成，不再维护独立前缀清单。
func (s *Server) registerBusinessProxyProjectRoutes(project chi.Router) {
	platformSegments := map[string]bool{}
	for _, pattern := range projectRoutePatterns(s.registerPlatformProjectRoutes) {
		if segment, ok := projectSegment(pattern.pattern); ok {
			platformSegments[segment] = true
		}
	}
	s.registerProxyRoutes(project, projectRoutePatterns(s.registerEmergencyProjectRoutes), s.config.Services.EmergencyURL, platformSegments)
	s.registerFormsProxyProjectRoutes(project)
	s.registerProxyRoutes(project, projectRoutePatterns(s.firstAidAPI.RegisterProjectRoutes), s.config.Services.FirstAidURL, platformSegments)
	s.registerAestheticProxyProjectRoutes(project)
}

// registerFormsProxyGlobalRoutes 把全局动态表单路由代理到 forms
// 独立服务（cmd/forms，默认 http://127.0.0.1:8900）。
func (s *Server) registerFormsProxyGlobalRoutes(router chi.Router) {
	handler := s.proxyHandler(s.config.Services.FormsURL)
	router.Handle("/api/v1/dynamic-forms", handler)
	router.Handle("/api/v1/dynamic-forms/*", handler)
}

// registerFormsProxyProjectRoutes 把项目级动态表单路由（含
// first-aid/dynamic-forms 旧别名）代理到 forms 独立服务。模式由
// formsapi 实际注册表枚举生成；first-aid 段不注册通配，避免吞掉
// 其余 first-aid/* 急救路由（静态别名优先于急救通配命中）。
func (s *Server) registerFormsProxyProjectRoutes(project chi.Router) {
	patterns := projectRoutePatterns(formsapi.New(nil, nil, nil).RegisterProjectRoutes)
	s.registerProxyRoutes(project, patterns, s.config.Services.FormsURL, map[string]bool{"first-aid": true})
}

// registerAestheticProxyProjectRoutes 注册医美项目级通配代理（医美始终独立服务）。
func (s *Server) registerAestheticProxyProjectRoutes(project chi.Router) {
	handler := s.proxyHandler(s.config.Services.AestheticURL)
	project.Handle("/aesthetic", handler)
	project.Handle("/aesthetic/*", handler)
}

// emergencyNotFound 处理 emergency 未注册路径：旧版急诊入口仍走兼容分发，其余 404。
func (s *Server) emergencyNotFound(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/emis/") || strings.HasPrefix(r.URL.Path, "/cdr/emis/") ||
		patientapi.IsProjectPatientPath(r.URL.Path) || registrationapi.IsProjectRegistrationPath(r.URL.Path) {
		s.ServeHTTP(w, r)
		return
	}
	s.serviceNotFound("急诊")(w, r)
}

func (s *Server) serviceNotFound(service string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		s.writeAPIError(w, http.StatusNotFound, "SERVICE_ROUTE_NOT_FOUND", "接口不属于"+service+"服务")
	}
}

// corsMiddleware 执行跨域访问，并保持调用方约定的输入、输出和错误边界。
func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.writeCORS(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// recoveryMiddleware 捕获路由处理中的异常，记录包含调用栈的结构化日志，并返回统一的服务端错误响应。
func (s *Server) recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.requestLogger(r).Error("panic handling HTTP request",
					zap.Any("panic", recovered),
					zap.String("method", r.Method),
					zap.String("path", r.URL.Path),
					zap.Stack("stack"),
				)
				s.writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// accessLogMiddleware 为请求生成或校验请求标识，记录状态码、耗时、响应字节数和客户端信息，并按响应级别输出结构化日志。
func (s *Server) accessLogMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := now()
		requestID := incomingRequestID(r.Header.Get(requestIDHeader))
		requestLogger := s.zapLogger().With(zap.String("request_id", requestID))
		ctx := logging.WithRequestID(r.Context(), requestID)
		ctx = logging.WithLogger(ctx, requestLogger)
		r = r.WithContext(ctx)
		w.Header().Set(requestIDHeader, requestID)

		response := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(response, r)

		status := response.Status()
		if status == 0 {
			status = http.StatusOK
		}
		fields := []zap.Field{
			zap.String("method", r.Method),
			zap.String("path", r.URL.Path),
			zap.Int("status", status),
			zap.Duration("duration", now().Sub(startedAt)),
			zap.Int("response_bytes", response.BytesWritten()),
			zap.String("client_ip", remoteIP(r.RemoteAddr)),
			zap.String("user_agent", r.UserAgent()),
		}
		switch {
		case status >= http.StatusInternalServerError:
			requestLogger.Error("HTTP request completed", fields...)
		case status >= http.StatusBadRequest:
			requestLogger.Warn("HTTP request completed", fields...)
		default:
			requestLogger.Info("HTTP request completed", fields...)
		}
	})
}

// incomingRequestID 校验客户端请求标识仅包含允许字符且长度受限；无效时生成新的服务端请求标识。
func incomingRequestID(value string) string {
	value = strings.TrimSpace(value)
	if value != "" && len(value) <= 128 {
		valid := true
		for _, char := range value {
			if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || strings.ContainsRune("-_.:", char) {
				continue
			}
			valid = false
			break
		}
		if valid {
			return value
		}
	}
	return newRequestID()
}

// newRequestID 优先使用安全随机数生成请求标识，随机源不可用时使用时间与原子序号保证进程内不重复。
func newRequestID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err == nil {
		return hex.EncodeToString(value[:])
	}
	return strconv.FormatInt(time.Now().UTC().UnixNano(), 36) + "-" + strconv.FormatUint(fallbackRequestID.Add(1), 36)
}

// remoteIP 从远端地址中安全提取客户端主机地址，无法拆分端口时保留原始值。
func remoteIP(remoteAddress string) string {
	remoteAddress = strings.TrimSpace(remoteAddress)
	if host, _, err := net.SplitHostPort(remoteAddress); err == nil {
		return host
	}
	return remoteAddress
}
