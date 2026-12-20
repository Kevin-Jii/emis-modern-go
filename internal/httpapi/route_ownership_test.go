package httpapi

import (
	"emis-unified-go/internal/formsapi"
	"github.com/go-chi/chi/v5"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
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
	// 动态表单独立服务（cmd/forms，默认 8900）：
	// dynamic-forms/dynamic-form-records 归 forms 直服，platform 只代理；
	// first-aid 段下同名别名亦 forms 直服，其余 first-aid/*
	// 仍归 firstaid（双注册段，校验时单独放行）。
	"dynamic-form-records": ProfileForms,
	"dynamic-forms":        ProfileForms,
	// firstaid
	"first-aid": ProfileFirstAid,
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
	"health-education":          ProfileEmergency,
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
	case ProfileForms:
		return projectRoutePatterns(formsapi.New(nil, nil, nil).RegisterProjectRoutes)
	}
	return nil
}

func TestProfileRouteRegistrationOwnership(t *testing.T) {
	server := &Server{}
	byProfile := map[Profile][]routePattern{}
	seen := map[routePattern]Profile{}
	for _, profile := range []Profile{ProfilePlatform, ProfileEmergency, ProfileFirstAid, ProfileForms} {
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
			// first-aid 段下动态表单别名归 forms、其余归 firstaid，
			// 注册函数已拆分，这里只校验其余段。
			if segment != "application-center" && segment != "first-aid" && owner != profile {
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
	if registeredSegments["application-center"][ProfileEmergency] {
		t.Errorf("application-center 不得注册在急诊（根入口读平台库）")
	}
}

func TestUnifiedRoutesEqualProfileUnion(t *testing.T) {
	server := &Server{}
	union := map[routePattern]bool{}
	for _, profile := range []Profile{ProfilePlatform, ProfileEmergency, ProfileFirstAid, ProfileForms} {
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
		if !union[pattern] && !strings.Contains(pattern.pattern, "/aesthetic") &&
			!strings.HasSuffix(pattern.pattern, "/dynamic-forms/*") &&
			!strings.HasSuffix(pattern.pattern, "/dynamic-form-records/*") {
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
	for _, profile := range []Profile{ProfileEmergency, ProfileFirstAid, ProfileForms} {
		for _, pattern := range profileProjectPatterns(server, profile) {
			if !platform[pattern] {
				t.Errorf("platform 缺少 %s 代理路由 %s %s", profile, pattern.method, pattern.pattern)
			}
		}
	}
}

// TestNginxGatewaySegmentsMatchOwnership 校验 deploy/nginx-emis-locations.conf
// 的项目级段清单与登记表一致：emergency/firstaid 段必须出现在对应端口的
// 正则组里（application-center 全段归平台、平台规则在前），
// platform 段不得出现在业务端口规则里，多余段同样失败。
func TestNginxGatewaySegmentsMatchOwnership(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "deploy", "nginx-emis-locations.conf"))
	if err != nil {
		t.Fatalf("读取 nginx 草案失败: %v", err)
	}
	conf := string(raw)
	// 项目级正则组：/projects/[^/]+/(段|段)(/|$) 后跟 proxy_pass 端口。
	groupPattern := regexp.MustCompile(`projects/\[\^/\]\+/\(([^)]+)\)\(/\|\$\) \{\s*\n\s*proxy_pass http://127\.0\.0\.1:(\d+);`)
	byPort := map[string]map[string]bool{}
	for _, match := range groupPattern.FindAllStringSubmatch(conf, -1) {
		port := match[2]
		if byPort[port] == nil {
			byPort[port] = map[string]bool{}
		}
		for _, segment := range strings.Split(match[1], "|") {
			byPort[port][segment] = true
		}
	}
	expect := map[string]Profile{"8922": ProfileEmergency, "8923": ProfileFirstAid, "8900": ProfileForms}
	for port, profile := range expect {
		for segment, owner := range projectRouteOwnership {
			if owner == profile && !byPort[port][segment] {
				t.Errorf("nginx 草案 %s 规则缺段 %s", port, segment)
			}
		}
		for segment := range byPort[port] {
			if projectRouteOwnership[segment] != profile {
				t.Errorf("nginx 草案 %s 规则多出段 %s（登记归属 %s）", port, segment, projectRouteOwnership[segment])
			}
		}
	}
	// application-center 平台子路径规则必须在急诊规则之前。
	platformRule := strings.Index(conf, "application-center($|/(applications")
	emergencyRule := strings.Index(conf, ":8922")
	if platformRule < 0 || emergencyRule < 0 || platformRule > emergencyRule {
		t.Errorf("application-center 平台子路径规则必须位于急诊规则之前")
	}
	// SSE 关缓冲与默认 platform 兜底必须存在。
	if !strings.Contains(conf, "/api/v1/notifications/stream") || !strings.Contains(conf, "proxy_buffering off;") {
		t.Errorf("nginx 草案缺通知 SSE 关缓冲规则")
	}
	if !strings.Contains(conf, "location /api/ { proxy_pass http://127.0.0.1:8921; }") {
		t.Errorf("nginx 草案缺 platform 兜底规则")
	}
}
