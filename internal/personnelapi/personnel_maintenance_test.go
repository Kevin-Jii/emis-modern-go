// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：personnel_maintenance_test.go
// 功能说明：验证人员维护的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package personnelapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestPersonnelMaintenancePermissionsStayWithinProjectAndModule 验证人员维护权限模块的预期行为、异常边界和回归约束。
func TestPersonnelMaintenancePermissionsStayWithinProjectAndModule(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.PersonnelScheduleModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
	}}
	if !server.requirePersonnelPermission(httptest.NewRecorder(), user, 12, model.PersonnelScheduleModule, authz.PermQuery) {
		t.Fatal("schedule query permission should be accepted in its project")
	}
	if server.requirePersonnelPermission(httptest.NewRecorder(), user, 13, model.PersonnelScheduleModule, authz.PermQuery) {
		t.Fatal("personnel permission must not cross project boundaries")
	}
	if server.requirePersonnelPermission(httptest.NewRecorder(), user, 12, model.PersonnelShiftMaintenanceModule, authz.PermQuery) {
		t.Fatal("schedule permission must not grant shift maintenance")
	}
	if server.requirePersonnelPermission(httptest.NewRecorder(), user, 12, model.PersonnelScheduleModule, authz.PermDelete) {
		t.Fatal("query and update bits must not grant delete")
	}
}

// TestPersonnelMaintenanceRegistersReviewedContractPaths 验证人员维护契约的预期行为、异常边界和回归约束。
func TestPersonnelMaintenanceRegistersReviewedContractPaths(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	paths := make([]string, 0)
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method != "" {
			paths = append(paths, route)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	joined := strings.Join(paths, "\n")
	for _, path := range []string{
		"/personnel/jz-emp-list",
		"/personnel/empl-list",
		"/personnel/jz-emp-info",
		"/personnel/jizhen-paiban-list",
		"/personnel/banci-sort-num",
		"/personnel/banci-use-flag",
		"/personnel/banci",
		"/personnel/staff-paiban-sort-by-name-or-id",
		"/personnel/or-update-staff-paiban-sort",
		"/personnel/chjj-inf-by-time",
		"/personnel/save-morning-meeting-api",
		"/personnel/jian-cha-or-tsqk-info-by-emg-seq",
		"/personnel/import-in-bed-emg",
		"/personnel/delete-morning-meeting-api",
		"/personnel/pai-ban-by-date",
		"/personnel/update-pai-ban-by-date",
		"/personnel/emis-jj-ban-list",
		"/personnel/hzqk-list-by-bc-time",
		"/personnel/emis-jj-ban",
		"/personnel/jian-jie-ban-mx-by-jjid",
		"/personnel/burglary-record",
		"/personnel/jiao-jie-ban-mx-by-jjid-of-jin-yun",
		"/personnel/jin-yun-emis-jj-ban",
		"/personnel/jin-yun-emis-jj-ban-list",
		"/personnel/jin-yun-jiao-jie-ban-mx-by-jjid",
		"/personnel/jiao-jie-search-ys",
		"/personnel/successor-list",
		"/personnel/successor-affirm-time",
	} {
		if !strings.Contains(joined, "/api/v1/projects/{projectId}"+path) {
			t.Fatalf("missing reviewed personnel route %s", path)
		}
	}
}

// TestPersonnelMaintenanceUsesRESTMethodsAndVersions 验证人员维护REST版本的预期行为、异常边界和回归约束。
func TestPersonnelMaintenanceUsesRESTMethodsAndVersions(t *testing.T) {
	if personnelMethodPermission(http.MethodGet) != authz.PermQuery ||
		personnelMethodPermission(http.MethodPost) != authz.PermCreate ||
		personnelMethodPermission(http.MethodPut) != authz.PermUpdate ||
		personnelMethodPermission(http.MethodDelete) != authz.PermDelete {
		t.Fatal("personnel REST methods must map to CRUD permission bits")
	}
	request := httptest.NewRequest(http.MethodDelete, "/personnel/banci?banciId=8&version=3", nil)
	id, version, err := personnelDeleteIdentity(request, "banciId")
	if err != nil || id != 8 || version != 3 {
		t.Fatalf("unexpected versioned delete identity: id=%d version=%d err=%v", id, version, err)
	}
}

// TestPersonnelWeekDatesAcceptSupportedConsecutiveRanges 验证人员日期的预期行为、异常边界和回归约束。
func TestPersonnelWeekDatesAcceptSupportedConsecutiveRanges(t *testing.T) {
	valid := []string{"2026-07-19", "2026-07-20", "2026-07-21", "2026-07-22", "2026-07-23", "2026-07-24", "2026-07-25"}
	if _, err := personnelWeekDates(valid); err != nil {
		t.Fatalf("valid week rejected: %v", err)
	}
	twoWeeks := append(append([]string{}, valid...), "2026-07-26", "2026-07-27", "2026-07-28", "2026-07-29", "2026-07-30", "2026-07-31", "2026-08-01")
	if _, err := personnelWeekDates(twoWeeks); err != nil {
		t.Fatalf("valid two-week range rejected: %v", err)
	}
	month := make([]string, 31)
	for index := range month {
		month[index] = time.Date(2026, time.July, index+1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	if _, err := personnelWeekDates(month); err != nil {
		t.Fatalf("valid natural month rejected: %v", err)
	}
	invalid := append([]string{}, valid...)
	invalid[4] = "2026-07-25"
	if _, err := personnelWeekDates(invalid); err == nil {
		t.Fatal("non-consecutive week must be rejected")
	}
	if _, err := personnelWeekDates(month[1:]); err == nil {
		t.Fatal("partial month must be rejected")
	}
}

// TestPersonnelIncidentAndStandardsHaveNoReviewedREST 验证不良事件与人员标准在缺少本地契约时不会注册推断路由。
func TestPersonnelIncidentAndStandardsHaveNoReviewedREST(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	paths := make([]string, 0)
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method != "" {
			paths = append(paths, route)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(paths, "\n")
	for _, blocked := range []string{"/personnel/incidents", "/personnel/standards", "/personnel/incident", "/personnel/standard"} {
		if strings.Contains(joined, blocked) {
			t.Fatalf("personnel routes must not invent blocked path %s", blocked)
		}
	}
	openapi, err := os.ReadFile("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	openapiText := string(openapi)
	for _, blocked := range []string{"/personnel/incidents", "/personnel/standards", "PERSONNEL_INCIDENT", "PERSONNEL_STANDARD"} {
		if strings.Contains(openapiText, blocked) {
			t.Fatalf("openapi must not invent blocked contract %s", blocked)
		}
	}
}

// TestPersonnelExternalClinicalRoutesDeclareDependencyErrors 验证人员外部系统临床路由错误的预期行为、异常边界和回归约束。
func TestPersonnelExternalClinicalRoutesDeclareDependencyErrors(t *testing.T) {
	server := &Server{}
	response := httptest.NewRecorder()
	server.writeAPIError(response, http.StatusServiceUnavailable, "EXTERNAL_SYSTEM_UNAVAILABLE", "HIS 外部依赖未配置")
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "EXTERNAL_SYSTEM_UNAVAILABLE") || !strings.Contains(response.Body.String(), "HIS") {
		t.Fatalf("unexpected external dependency response: %d %s", response.Code, response.Body.String())
	}
}

// TestPersonnelHandoverMenusRegisterVueComponents 验证交接班菜单切换到 Vue 3 组件键。
func TestPersonnelHandoverMenusRegisterVueComponents(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "092_personnel_handover_menus.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"'/personnel/doctor-handover'",
		"'personnel-doctor-handover'",
		"'/personnel/shift-changes'",
		"'personnel-shift-change'",
		"'/personnel/meeting-handover'",
		"'personnel-meeting-handover'",
		"'/personnel/shift-document-changes'",
		"'personnel-shift-document'",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("personnel handover menu migration is missing %q", required)
		}
	}
}
