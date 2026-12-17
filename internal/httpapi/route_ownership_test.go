package httpapi

import (
	"sort"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// projectRouteOwnership 是项目级路由第一段路径的显式归属登记表。
// 新增项目级路由时必须在此登记归属；未登记的段会让本测试失败，
// 避免 serviceForPath 把新路由静默默认到 platform。
var projectRouteOwnership = map[string]Profile{
	// platform
	"application-center":     ProfilePlatform,
	"dictionaries":           ProfilePlatform,
	"files":                  ProfilePlatform,
	"knowledge-base":         ProfilePlatform,
	"knowledge-dictionaries": ProfilePlatform,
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
	// emergency（与 profile.go serviceForPath 前缀清单保持一致）
	"base-data":                 ProfileEmergency,
	"consultation-registration": ProfileEmergency,
	"doctor-workstation":        ProfileEmergency,
	"document-center":           ProfileEmergency,
	"emergency-coordination":    ProfileEmergency,
	"emergency-homepage":        ProfileEmergency,
	"frist":                     ProfileEmergency,
	"personnel":                 ProfileEmergency,
	"rescue-observation":        ProfileEmergency,
	"equipment":                 ProfileEmergency,
	"gradeforms":                ProfileEmergency,
	"notification-maintenance":  ProfileEmergency,
	"nurse-workstation":         ProfileEmergency,
	"nursing-management":        ProfileEmergency,
	"patient-operations":        ProfileEmergency,
	"patients":                  ProfileEmergency,
	"personnel-maintenance":     ProfileEmergency,
	"pre-triage":                ProfileEmergency,
	"quality":                   ProfileEmergency,
	"registration-edit":         ProfileEmergency,
	"registrations":             ProfileEmergency,
	"room-observation":          ProfileEmergency,
	"timeline-maintenance":      ProfileEmergency,
	"triage":                    ProfileEmergency,
	"triage-room":               ProfileEmergency,
}

func TestAllProjectRoutesHaveExplicitOwnership(t *testing.T) {
	server := &Server{}
	router, ok := server.routes().(chi.Routes)
	if !ok {
		t.Fatalf("routes() does not expose chi.Routes")
	}
	unknown := map[string]bool{}
	mismatched := map[string]bool{}
	var walk func(routes []chi.Route, prefix string)
	walk = func(routes []chi.Route, prefix string) {
		for _, route := range routes {
			pattern := prefix + route.Pattern
			if route.SubRoutes != nil {
				walk(route.SubRoutes.Routes(), pattern)
				continue
			}
			const marker = "/api/v1/projects/{projectId}/*/"
			if !strings.HasPrefix(pattern, marker) {
				continue
			}
			segment := strings.SplitN(strings.TrimPrefix(pattern, marker), "/", 2)[0]
			owner, registered := projectRouteOwnership[segment]
			if !registered {
				unknown[segment+" ("+pattern+")"] = true
				continue
			}
			// application-center 内部按子路径分属 platform/emergency，
			// serviceForPath 已单独处理，这里只校验其余段。
			if segment == "application-center" {
				continue
			}
			sample := "/api/v1/projects/1/" + segment
			if got := serviceForPath(sample); got != owner {
				mismatched[segment+": registered "+string(owner)+", serviceForPath="+string(got)] = true
			}
		}
	}
	walk(router.Routes(), "")
	if len(unknown) > 0 {
		list := make([]string, 0, len(unknown))
		for item := range unknown {
			list = append(list, item)
		}
		sort.Strings(list)
		t.Fatalf("未登记归属的项目级路由段（请在 projectRouteOwnership 登记并确认 serviceForPath）:\n%s", strings.Join(list, "\n"))
	}
	if len(mismatched) > 0 {
		list := make([]string, 0, len(mismatched))
		for item := range mismatched {
			list = append(list, item)
		}
		sort.Strings(list)
		t.Fatalf("登记归属与 serviceForPath 不一致:\n%s", strings.Join(list, "\n"))
	}
}
