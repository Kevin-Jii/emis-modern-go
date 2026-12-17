package httpapi

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
)

type Profile string

const (
	ProfileUnified   Profile = "unified"
	ProfilePlatform  Profile = "platform"
	ProfileEmergency Profile = "emergency"
	ProfileFirstAid  Profile = "firstaid"
	ProfileAesthetic Profile = "aesthetic"
	ProfileForms     Profile = "forms"
)

func normalizeProfile(profile Profile) Profile {
	switch profile {
	case ProfilePlatform, ProfileEmergency, ProfileFirstAid, ProfileAesthetic, ProfileForms:
		return profile
	default:
		return ProfileUnified
	}
}

// proxyBusinessRequest 把请求原样反向代理到业务服务。
func (s *Server) proxyBusinessRequest(w http.ResponseWriter, r *http.Request, rawTarget string) {
	target, err := url.Parse(strings.TrimSpace(rawTarget))
	if err != nil || target.Scheme == "" || target.Host == "" {
		s.writeAPIError(w, http.StatusServiceUnavailable, "BUSINESS_SERVICE_UNAVAILABLE", "业务服务地址未配置")
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(writer http.ResponseWriter, _ *http.Request, _ error) {
		s.writeAPIError(writer, http.StatusBadGateway, "BUSINESS_SERVICE_UNAVAILABLE", "业务服务暂时不可用")
	}
	proxy.ServeHTTP(w, r)
}

func (s *Server) proxyHandler(rawTarget string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.proxyBusinessRequest(w, r, rawTarget)
	}
}

// routePattern 是一条已注册路由的方法与路径模式。
type routePattern struct {
	method  string
	pattern string
}

// collectRoutePatterns 枚举路由器全部叶子路由（方法+模式），
// 模式中的 chi 路由组通配段 "/*/" 还原为 "/"。
func collectRoutePatterns(router chi.Routes) []routePattern {
	var patterns []routePattern
	var walk func(routes []chi.Route, prefix string)
	walk = func(routes []chi.Route, prefix string) {
		for _, route := range routes {
			pattern := prefix + route.Pattern
			if route.SubRoutes != nil {
				walk(route.SubRoutes.Routes(), pattern)
				continue
			}
			pattern = strings.ReplaceAll(pattern, "/*/", "/")
			for method := range route.Handlers {
				patterns = append(patterns, routePattern{method: method, pattern: pattern})
			}
		}
	}
	walk(router.Routes(), "")
	sort.Slice(patterns, func(i, j int) bool {
		if patterns[i].pattern != patterns[j].pattern {
			return patterns[i].pattern < patterns[j].pattern
		}
		return patterns[i].method < patterns[j].method
	})
	return patterns
}

// projectRoutePatterns 在临时路由器上注册项目级路由并枚举其模式，
// 作为 platform 代理路由的单一数据源（与 emergency/firstaid 实际注册一致）。
func projectRoutePatterns(register func(chi.Router)) []routePattern {
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", register)
	return collectRoutePatterns(router)
}

// registerProxyRoutes 按模式清单把代理 handler 注册到路由器；
// 纯业务段（不在 excludeSegments 内）额外注册段级通配，
// 使未登记子路径也走代理（与旧前缀分流行为一致）。
func (s *Server) registerProxyRoutes(router chi.Router, patterns []routePattern, rawTarget string, excludeSegments map[string]bool) {
	handler := s.proxyHandler(rawTarget)
	registered := map[routePattern]bool{}
	segments := map[string]bool{}
	for _, pattern := range patterns {
		if registered[pattern] {
			continue
		}
		registered[pattern] = true
		relative := strings.TrimPrefix(pattern.pattern, "/api/v1/projects/{projectId}")
		if pattern.method == "*" {
			router.Handle(relative, handler)
		} else {
			router.Method(pattern.method, relative, handler)
		}
		if segment, ok := projectSegment(pattern.pattern); ok && !excludeSegments[segment] {
			segments[segment] = true
		}
	}
	for segment := range segments {
		base := "/" + segment
		if !registered[routePattern{method: http.MethodGet, pattern: "/api/v1/projects/{projectId}" + base}] {
			router.Handle(base, handler)
		}
		router.Handle(base+"/*", handler)
	}
}

// projectSegment 取项目级路径模式的第一段。
func projectSegment(pattern string) (string, bool) {
	const marker = "/api/v1/projects/{projectId}/"
	if !strings.HasPrefix(pattern, marker) {
		return "", false
	}
	segment := strings.SplitN(strings.TrimPrefix(pattern, marker), "/", 2)[0]
	return segment, segment != ""
}

// registerLegacyProxyRoutes 注册旧版业务入口的通配代理。
func (s *Server) registerLegacyProxyRoutes(router chi.Router, prefixes []string, rawTarget string) {
	handler := s.proxyHandler(rawTarget)
	for _, prefix := range prefixes {
		router.Handle(prefix, handler)
		router.Handle(prefix+"/*", handler)
	}
}

func (s *Server) apiServiceHealth(w http.ResponseWriter, _ *http.Request) {
	service := "emis-unified"
	switch normalizeProfile(s.profile) {
	case ProfilePlatform:
		service = "emis-platform"
	case ProfileEmergency:
		service = "emis-emergency"
	case ProfileFirstAid:
		service = "emis-firstaid"
	case ProfileAesthetic:
		service = "emis-aesthetic"
	case ProfileForms:
		service = "emis-forms"
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "status": "ok", "service": service})
}
