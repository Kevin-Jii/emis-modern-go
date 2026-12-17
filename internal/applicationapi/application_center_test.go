// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：application_center_test.go
// 功能说明：验证应用中心的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package applicationapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// TestApplicationCenterCatalogFiltersMenusByProjectPermission 验证应用中心筛选菜单权限的预期行为、异常边界和回归约束。
func TestApplicationCenterCatalogFiltersMenusByProjectPermission(t *testing.T) {
	applications := []model.BusinessApplication{{
		ID: 1, ProjectID: 12, Key: "clinical", Name: "临床应用", DefaultPath: "/orders",
		Menus: []model.BusinessApplicationMenu{
			{ID: 1, ProjectID: 12, ApplicationID: 1, Key: "orders", Path: "/orders", PermissionModule: "DOCTOR_ORDER"},
			{ID: 2, ProjectID: 12, ApplicationID: 1, Key: "charges", Path: "/charges", PermissionModule: "DOCTOR_CHARGE"},
		},
	}, {
		ID: 2, ProjectID: 12, Key: "open", Name: "公共应用", DefaultPath: "/open",
		Menus: []model.BusinessApplicationMenu{{ID: 3, ProjectID: 12, ApplicationID: 2, Key: "open", Path: "/open"}},
	}}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, "DOCTOR_CHARGE", authz.PermissionMaskCode(authz.PermQuery))},
	}}
	result := authorizedBusinessApplications(user, 12, applications)
	if len(result) != 2 || len(result[0].Menus) != 1 || result[0].Menus[0].Path != "/charges" {
		t.Fatalf("catalog did not preserve the project permission boundary: %+v", result)
	}
	if result[0].DefaultPath != "/charges" {
		t.Fatalf("inaccessible default path was not replaced: %+v", result[0])
	}

	otherProject := authorizedBusinessApplications(user, 13, applications)
	if len(otherProject) != 1 || otherProject[0].Key != "open" {
		t.Fatalf("permission crossed projects: %+v", otherProject)
	}
}

// TestApplicationCenterConfigurationPermissionUsesCRUDMask 验证应用中心配置权限增删改查的预期行为、异常边界和回归约束。
func TestApplicationCenterConfigurationPermissionUsesCRUDMask(t *testing.T) {
	server := &Server{}
	user := model.User{ProjectPermissions: map[int64][]string{
		12: {authz.BusinessCode(12, model.ApplicationCenterConfigModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
	}}
	if !server.requireApplicationCenterPermission(httptest.NewRecorder(), user, 12, authz.PermQuery) {
		t.Fatal("query permission should authorize configuration reads")
	}
	response := httptest.NewRecorder()
	if server.requireApplicationCenterPermission(response, user, 12, authz.PermCreate) || response.Code != http.StatusForbidden {
		t.Fatalf("query/update mask must not authorize application creation: status=%d", response.Code)
	}
}

func TestApplicationCenterAdminPermissionsExposeExactCRUDMask(t *testing.T) {
	user := model.User{ProjectPermissions: map[int64][]string{12: {
		authz.BusinessCode(12, model.ApplicationCenterConfigModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate)),
	}}}
	permissions := applicationCenterAdminPermissions(user, 12)
	if !permissions["read"] || permissions["create"] || !permissions["update"] || permissions["delete"] {
		t.Fatalf("应用中心 CRUD 能力错误: %#v", permissions)
	}
	if other := applicationCenterAdminPermissions(user, 13); other["read"] || other["update"] {
		t.Fatalf("应用中心能力不得跨项目: %#v", other)
	}
}

// TestApplicationCenterRoutesRequireAuthentication 验证应用中心路由认证的预期行为、异常边界和回归约束。
func TestApplicationCenterRoutesRequireAuthentication(t *testing.T) {
	server := New(nil, nil, nil, nil)
	router := chi.NewRouter()
	// 路由组 /api/v1/projects/{projectId}：统一注册项目级接口，其中路径参数用于限定项目或父资源范围。
	router.Route("/api/v1/projects/{projectId}", server.registerApplicationCenterRoutes)
	for _, request := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/projects/12/application-center"},
		{http.MethodGet, "/api/v1/projects/12/application-center/applications"},
		{http.MethodGet, "/api/v1/projects/12/application-center/applications/options"},
		{http.MethodPost, "/api/v1/projects/12/application-center/applications"},
		{http.MethodGet, "/api/v1/projects/12/application-center/application-catalog"},
		{http.MethodPost, "/api/v1/projects/12/application-center/application-copies"},
		{http.MethodPut, "/api/v1/projects/12/application-center/applications/1"},
		{http.MethodPut, "/api/v1/projects/12/application-center/applications/1/menus/reorder"},
		{http.MethodDelete, "/api/v1/projects/12/application-center/applications/1/menus/1"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(request.method, request.path, nil))
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Body.String(), "AUTHENTICATION_REQUIRED") {
			t.Fatalf("%s %s: expected authentication error, status=%d body=%s", request.method, request.path, response.Code, response.Body.String())
		}
	}
}

// TestBusinessApplicationCopyValidationRequiresSourceAndTargetMetadata verifies that copy requests cannot
// omit their cross-campus source reference or submit an invalid editable target application.
func TestBusinessApplicationCopyValidationRequiresSourceAndTargetMetadata(t *testing.T) {
	input := model.BusinessApplicationCopyInput{
		SourceProjectID:     21,
		SourceApplicationID: 9,
		SourceVersion:       3,
		CopyMenus:           true,
		Application: model.BusinessApplication{
			Key: "nurse-workstation", Name: "护士工作站", IconKey: "user-filled",
			Color: "#16856F", SoftColor: "#E8F6F2", OrderNum: 20, Enabled: true,
			DefaultPath: "/nurse/orders",
		},
	}
	if err := validateBusinessApplicationCopyInput(input); err != nil {
		t.Fatalf("valid cross-campus copy input was rejected: %v", err)
	}
	input.SourceProjectID = 0
	if err := validateBusinessApplicationCopyInput(input); err == nil {
		t.Fatal("copy input without a source project must be rejected")
	}
	input.SourceProjectID = 21
	input.SourceVersion = 0
	if err := validateBusinessApplicationCopyInput(input); err == nil {
		t.Fatal("copy input without a source version must be rejected")
	}
	input.SourceVersion = 3
	input.Application.Key = "INVALID_KEY"
	if err := validateBusinessApplicationCopyInput(input); err == nil {
		t.Fatal("copy input with an invalid application key must be rejected")
	}
}

// TestApplicationCenterPayloadValidationRejectsExecutablePaths 验证应用中心的预期行为、异常边界和回归约束。
func TestApplicationCenterPayloadValidationRejectsExecutablePaths(t *testing.T) {
	application := model.BusinessApplication{
		Key: "doctor-workstation", Name: "医生工作站", IconKey: "first-aid-kit",
		Color: "#2878D0", SoftColor: "#EAF3FC", DefaultPath: "/doctor/orders",
	}
	if err := validateBusinessApplication(application, true); err != nil {
		t.Fatalf("valid application was rejected: %v", err)
	}
	menu := model.BusinessApplicationMenu{
		NodeType: model.BusinessApplicationMenuNodePage,
		Key:      "orders", Title: "医嘱管理", Path: "/doctor/orders", GroupName: "诊疗工作台",
		ComponentKey: "doctor-workstation", IconKey: "first-aid-kit", PermissionModule: "DOCTOR_ORDER",
	}
	if err := validateBusinessApplicationMenu(menu, true); err != nil {
		t.Fatalf("valid menu was rejected: %v", err)
	}
	menu.ComponentKey = "../../src/pages/Orders.vue"
	if err := validateBusinessApplicationMenu(menu, true); err == nil {
		t.Fatal("component import path must not be accepted as a symbolic component key")
	}
	menu.ComponentKey = "doctor-workstation"
	menu.Path = "https://outside.example.test"
	if err := validateBusinessApplicationMenu(menu, true); err == nil {
		t.Fatal("external URL must not be accepted as an application menu path")
	}
}

// TestApplicationCenterMenuValidationSupportsDirectoriesAndButtonPermissions 验证应用中心菜单权限的预期行为、异常边界和回归约束。
func TestApplicationCenterMenuValidationSupportsDirectoriesAndButtonPermissions(t *testing.T) {
	directory := model.BusinessApplicationMenu{
		NodeType: model.BusinessApplicationMenuNodeDirectory,
		Key:      "directory-nursing", Title: "护理业务", IconKey: "collection",
	}
	if err := validateBusinessApplicationMenu(directory, true); err != nil {
		t.Fatalf("valid directory was rejected: %v", err)
	}
	parentID := int64(9)
	page := model.BusinessApplicationMenu{
		ParentMenuID: &parentID,
		NodeType:     model.BusinessApplicationMenuNodePage,
		Key:          "nursing-records", Title: "护理记录", Path: "/nursing/records",
		ComponentKey: "nursing-records", IconKey: "memo", GroupName: "护理业务",
		PermissionModule: "NURSING_RECORDS", PermissionMask: 63,
		ButtonPermissions: []model.BusinessApplicationMenuButtonPermission{{Code: "PRINT_LABEL", Name: "打印标签"}},
	}
	if err := validateBusinessApplicationMenu(page, true); err != nil {
		t.Fatalf("valid page permissions were rejected: %v", err)
	}
	page.PermissionMask = 64
	if err := validateBusinessApplicationMenu(page, true); err == nil {
		t.Fatal("unsupported fixed permission bit must be rejected")
	}
	page.PermissionMask = 63
	page.ButtonPermissions = append(page.ButtonPermissions, model.BusinessApplicationMenuButtonPermission{Code: "PRINT_LABEL", Name: "重复编码"})
	if err := validateBusinessApplicationMenu(page, true); err == nil {
		t.Fatal("duplicate custom button codes must be rejected")
	}
}

// TestApplicationCenterMenuReorderValidation 验证应用中心菜单的预期行为、异常边界和回归约束。
func TestApplicationCenterMenuReorderValidation(t *testing.T) {
	parentID := int64(9)
	input := model.BusinessApplicationMenuReorderInput{Menus: []model.BusinessApplicationMenuReorderItem{
		{MenuID: 11, ParentMenuID: &parentID, OrderNum: 10, Version: 3},
		{MenuID: 12, OrderNum: 20, Version: 4},
	}}
	if err := validateBusinessApplicationMenuReorder(input); err != nil {
		t.Fatalf("valid reorder payload was rejected: %v", err)
	}
	input.Menus[1].MenuID = 11
	if err := validateBusinessApplicationMenuReorder(input); err == nil {
		t.Fatal("duplicate menu IDs must be rejected")
	}
	input.Menus[1].MenuID = 12
	input.Menus[1].Version = 0
	if err := validateBusinessApplicationMenuReorder(input); err == nil {
		t.Fatal("reorder payload must require optimistic-lock versions")
	}
}
