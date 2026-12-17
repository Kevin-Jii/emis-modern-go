// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：notifications_test.go
// 功能说明：验证通知的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package notificationapi

import (
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestNotificationQueryDefaultsToUnreadAndSupportsCategory 验证通知查询分类的预期行为、异常边界和回归约束。
func TestNotificationQueryDefaultsToUnreadAndSupportsCategory(t *testing.T) {
	request := httptest.NewRequest("GET", "/api/v1/notifications?category=CONSULTATION&pageSize=50", nil)
	query, err := notificationQuery(request)
	if err != nil {
		t.Fatal(err)
	}
	if !query.UnreadOnly || query.Category != "CONSULTATION" || query.PageNum != 1 || query.PageSize != 50 {
		t.Fatalf("unexpected notification query: %+v", query)
	}
}

// TestNotificationQueryRejectsUnknownStatusAndCategory 验证通知查询状态分类的预期行为、异常边界和回归约束。
func TestNotificationQueryRejectsUnknownStatusAndCategory(t *testing.T) {
	for _, target := range []string{
		"/api/v1/notifications?status=archived",
		"/api/v1/notifications?category=OTHER",
		"/api/v1/notifications?pageSize=101",
	} {
		if _, err := notificationQuery(httptest.NewRequest("GET", target, nil)); err == nil {
			t.Fatalf("invalid notification query accepted: %s", target)
		}
	}
}

// TestNotificationMaintenanceRegistersCRUDRoutes 验证通知维护增删改查路由的预期行为、异常边界和回归约束。
func TestNotificationMaintenanceRegistersCRUDRoutes(t *testing.T) {
	server := &Server{}
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerNotificationMaintenanceRoutes)
	paths := make([]string, 0)
	if err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		paths = append(paths, method+" "+route)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	joined := strings.Join(paths, "\n")
	for _, route := range []string{
		"GET /api/v1/projects/{projectId}/notifications",
		"POST /api/v1/projects/{projectId}/notifications",
		"GET /api/v1/projects/{projectId}/notifications/{notificationId}",
		"PUT /api/v1/projects/{projectId}/notifications/{notificationId}",
		"DELETE /api/v1/projects/{projectId}/notifications/{notificationId}",
	} {
		if !strings.Contains(joined, route) {
			t.Fatalf("missing notification maintenance route %s", route)
		}
	}
}

// TestNotificationMaintenancePermissionsStayProjectScoped 验证通知维护权限的预期行为、异常边界和回归约束。
func TestNotificationMaintenancePermissionsStayProjectScoped(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.NotificationManagementModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermCreate))},
	}}
	if !server.requireNotificationMaintenancePermission(httptest.NewRecorder(), user, 12, authz.PermQuery) {
		t.Fatal("notification query permission should be accepted")
	}
	if server.requireNotificationMaintenancePermission(httptest.NewRecorder(), user, 13, authz.PermQuery) {
		t.Fatal("notification permission must not cross project boundaries")
	}
	if server.requireNotificationMaintenancePermission(httptest.NewRecorder(), user, 12, authz.PermDelete) {
		t.Fatal("query and create permissions must not grant delete")
	}
}

// TestNotificationMaintenanceQuerySupportsManagementFilters 验证通知维护查询管理筛选的预期行为、异常边界和回归约束。
func TestNotificationMaintenanceQuerySupportsManagementFilters(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/projects/12/notifications?recipientUserId=8&category=bed&severity=warning&status=all&keyword=%E5%BA%8A%E4%BD%8D&pageNum=2&pageSize=40", nil)
	query, err := notificationMaintenanceQuery(request)
	if err != nil {
		t.Fatal(err)
	}
	if query.RecipientUserID != 8 || query.Category != model.NotificationBed || query.Severity != model.NotificationSeverityWarning ||
		query.Status != "ALL" || query.Keyword != "床位" || query.PageNum != 2 || query.PageSize != 40 {
		t.Fatalf("unexpected maintenance query: %+v", query)
	}
	for _, target := range []string{
		"/notifications?status=ARCHIVED",
		"/notifications?severity=URGENT",
		"/notifications?recipientUserId=0",
		"/notifications?pageSize=101",
	} {
		if _, err := notificationMaintenanceQuery(httptest.NewRequest(http.MethodGet, target, nil)); err == nil {
			t.Fatalf("invalid maintenance query accepted: %s", target)
		}
	}
}

// TestNotificationMaintenanceInputParsesSupportedTimes 验证通知维护输入的预期行为、异常边界和回归约束。
func TestNotificationMaintenanceInputParsesSupportedTimes(t *testing.T) {
	for _, value := range []string{"2026-07-27 08:30:00", "2026-07-27 08:30", "2026-07-27T08:30:00+08:00"} {
		parsed, err := notificationOccurredAt(value)
		if err != nil || parsed.IsZero() {
			t.Fatalf("valid notification time rejected: %s err=%v", value, err)
		}
	}
	if parsed, err := notificationOccurredAt(""); err != nil || !parsed.Equal(time.Time{}) {
		t.Fatalf("empty notification time should use the store default: %v %v", parsed, err)
	}
	if _, err := notificationOccurredAt("2026/07/27"); err == nil {
		t.Fatal("invalid notification time accepted")
	}
	if notificationMaintenanceMethodPermission(http.MethodGet) != authz.PermQuery ||
		notificationMaintenanceMethodPermission(http.MethodPut) != authz.PermUpdate ||
		notificationMaintenanceMethodPermission(http.MethodDelete) != authz.PermDelete {
		t.Fatal("notification REST methods must map to CRUD permission bits")
	}
}
