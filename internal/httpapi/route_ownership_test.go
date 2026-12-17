package httpapi

import (
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// projectRouteOwnership 是项目级路由第一段路径的显式归属登记表。
// 新增项目级路由时必须在此登记归属，并注册到对应 profile 的注册函数；
// 未登记或注册到错误 profile 会让本测试失败。
var projectRouteOwnership = map[string]Profile{
	// platform
	"application-center":     ProfilePlatform,
	"dictionaries":           ProfilePlatform,
	"files":                  ProfilePlatform,
	"knowledge-base":         ProfilePlatform,
	"not-menu-iframe":        ProfilePlatform,
	"not-menu-iframe-print":  ProfilePlatform,
	"not-menu-imitate-login": ProfilePlatform,
	"not-third-login":        ProfilePlatform,
	"third-login-for-szyyy":  ProfilePlatform,
	"third-party-exchanges":  ProfilePlatform,
	"disease-dictionary":     ProfilePlatform,
	"notifications":          ProfilePlatform,
	"surgery-dictionary":     ProfilePlatform,
	"users":                  ProfilePlatform,
	// firstaid
	"dynamic-form-records": ProfileFirstAid,
	"dynamic-forms":        ProfileFirstAid,
	"first-aid":            ProfileFirstAid,
	// emergency
	"base-data":                 ProfileEmergency,
	"consultation-registration": ProfileEmergency,
	"doctor-workstation":        ProfileEmergency,
	"document-center":           ProfileEmergency,
	"emergency-coordination":    ProfileEmergency,
	"frist":                     ProfileEmergency,
	"personnel":                 ProfileEmergency,
	"rescue-observation":        ProfileEmergency,
	"equipment":                 ProfileEmergency,
	"gradeforms":                ProfileEmergency,
	"nurse-workstation":         ProfileEmergency,
	"nursing-management":        ProfileEmergency,
	"patients":                  ProfileEmergency,
	"pre-triage":                ProfileEmergency,
	"quality":                   ProfileEmergency,
	"registrations":             ProfileEmergency,
	"room-observation":          ProfileEmergency,
	"timeline-maintenance":      ProfileEmergency,
	"triage":                    ProfileEmergency,
	"triage-room":               ProfileEmergency,
}

// profileProjectPatterns 枚举某 profile 项目级注册函数的全部模式。
func profileProjectPatterns(server *Server, profile Profile) []routePattern {
	switch profile {
	case ProfilePlatform:
		return projectRoutePatterns(server.registerPlatformProjectRoutes)
	case ProfileEmergency:
		return projectRoutePatterns(server.registerEmergencyProjectRoutes)
	case ProfileFirstAid:
		return projectRoutePatterns(server.firstAidAPI.RegisterProjectRoutes)
	}
	return nil
}

func TestProfileRouteRegistrationOwnership(t *testing.T) {
	server := &Server{}
	byProfile := map[Profile][]routePattern{}
	seen := map[routePattern]Profile{}
	for _, profile := range []Profile{ProfilePlatform, ProfileEmergency, ProfileFirstAid} {
		patterns := profileProjectPatterns(server, profile)
		byProfile[profile] = patterns
		for _, pattern := range patterns {
			segment, ok := projectSegment(pattern.pattern)
			if !ok {
				t.Errorf("%s 注册了非项目级模式 %s %s", profile, pattern.method, pattern.pattern)
				continue
			}
			owner, registered := projectRouteOwnership[segment]
			if !registered {
				t.Errorf("未登记归属的项目级路由段 %s（%s %s），请在 projectRouteOwnership 登记", segment, pattern.method, pattern.pattern)
				continue
			}
			// application-center 内部按子路径分属 platform/emergency，
			// 注册函数已拆分，这里只校验其余段。
			if segment != "application-center" && owner != profile {
				t.Errorf("路由段 %s 登记归属 %s，却注册在 %s（%s %s）", segment, owner, profile, pattern.method, pattern.pattern)
			}
			if previous, exists := seen[pattern]; exists && previous != profile {
				t.Errorf("路由 %s %s 同时注册在 %s 与 %s", pattern.method, pattern.pattern, previous, profile)
			}
			seen[pattern] = profile
		}
	}
	// 登记表每段都必须有实际注册（application-center 两侧都有）。
	registeredSegments := map[string]map[Profile]bool{}
	for profile, patterns := range byProfile {
		for _, pattern := range patterns {
			segment, _ := projectSegment(pattern.pattern)
			if registeredSegments[segment] == nil {
				registeredSegments[segment] = map[Profile]bool{}
			}
			registeredSegments[segment][profile] = true
		}
	}
	for segment, owner := range projectRouteOwnership {
		if !registeredSegments[segment][owner] {
			t.Errorf("登记段 %s（%s）无实际注册", segment, owner)
		}
	}
	if !registeredSegments["application-center"][ProfileEmergency] {
		t.Errorf("application-center 急诊入口未注册")
	}
}

func TestUnifiedRoutesEqualProfileUnion(t *testing.T) {
	server := &Server{}
	union := map[routePattern]bool{}
	for _, profile := range []Profile{ProfilePlatform, ProfileEmergency, ProfileFirstAid} {
		for _, pattern := range profileProjectPatterns(server, profile) {
			union[pattern] = true
		}
	}
	unifiedServer := &Server{profile: ProfileUnified}
	router, ok := unifiedServer.routes().(chi.Routes)
	if !ok {
		t.Fatal("routes() does not expose chi.Routes")
	}
	unified := map[routePattern]bool{}
	for _, pattern := range collectRoutePatterns(router) {
		if _, isProject := projectSegment(pattern.pattern); isProject {
			unified[pattern] = true
		}
	}
	// unified 额外含医美通配代理两条。
	delete(unified, routePattern{method: "GET", pattern: "/api/v1/projects/{projectId}/aesthetic"})
	var missing, extra []string
	for pattern := range union {
		if !unified[pattern] {
			missing = append(missing, pattern.method+" "+pattern.pattern)
		}
	}
	for pattern := range unified {
		if !union[pattern] && !strings.Contains(pattern.pattern, "/aesthetic") {
			extra = append(extra, pattern.method+" "+pattern.pattern)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 {
		t.Fatalf("unified 缺少 profile 路由:\n%s", strings.Join(missing, "\n"))
	}
	if len(extra) > 0 {
		t.Fatalf("unified 多出未归属路由:\n%s", strings.Join(extra, "\n"))
	}
}

func TestPlatformProxyRoutesMatchEmergencyRegistration(t *testing.T) {
	server := &Server{profile: ProfilePlatform}
	router, ok := server.routes().(chi.Routes)
	if !ok {
		t.Fatal("routes() does not expose chi.Routes")
	}
	platform := map[routePattern]bool{}
	for _, pattern := range collectRoutePatterns(router) {
		platform[pattern] = true
	}
	for _, profile := range []Profile{ProfileEmergency, ProfileFirstAid} {
		for _, pattern := range profileProjectPatterns(server, profile) {
			if !platform[pattern] {
				t.Errorf("platform 缺少 %s 代理路由 %s %s", profile, pattern.method, pattern.pattern)
			}
		}
	}
}
