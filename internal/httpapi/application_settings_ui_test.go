package httpapi

import (
	"context"
	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"strings"
	"testing"
)

func TestPlatformAdministratorCanConfigureNewProjectApplications(t *testing.T) {
	const projectID int64 = 108
	user := model.User{ProjectAdmins: map[int64]bool{0: true}}
	if !apihelper.UserCanAccessProject(user, projectID) {
		t.Fatal("platform administrator must be able to access a newly created project")
	}
	for _, permission := range []uint64{authz.PermQuery, authz.PermCreate, authz.PermUpdate, authz.PermDelete} {
		if !authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, permission) {
			t.Fatalf("platform administrator is missing application-center permission bit %d", permission)
		}
	}
}

func TestProjectApplicationSettingsRouteAndRowAction(t *testing.T) {
	if got := uiResourcePath("/project-applications"); got != "project-applications" {
		t.Fatalf("application settings page path is not registered: %q", got)
	}

	data := views.ResourcePageData{
		Resource:                    "projects",
		Title:                       "项目管理",
		Permissions:                 views.ResourcePermissions{Read: true},
		Columns:                     []views.ResourceColumn{{Key: "name", Label: "项目名称"}},
		Rows:                        []map[string]any{{"project_id": int64(8), "name": "医美管理中心"}},
		ApplicationSettingsProjects: map[int64]bool{8: true},
	}
	var rendered strings.Builder
	if err := views.ResourcePage(data).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	if !strings.Contains(html, `href="/project-applications?project_id=8"`) || !strings.Contains(html, "配置业务中心") {
		t.Fatalf("project row is missing application settings action: %s", html)
	}
}

func TestApplicationSettingsPageKeepsProjectScopeAndCapabilityFlags(t *testing.T) {
	data := views.ApplicationSettingsPageData{
		User:        model.User{ID: 1, RealName: "系统管理员"},
		UserInitial: "系",
		Project:     model.Project{ID: 8, Code: "PRJ-A9C0", Name: "医美管理中心"},
		Permissions: views.ResourcePermissions{Read: true, Create: true, Update: true},
	}
	var rendered strings.Builder
	if err := views.ApplicationSettingsPage(data).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	for _, expected := range []string{
		`data-project-id="8"`,
		`data-can-create="true"`,
		`data-can-update="true"`,
		`data-can-delete="false"`,
		"医美管理中心",
		"业务中心配置",
		"筛选已有应用",
		`data-application-filter`,
		"新增业务应用",
		"跨院区应用库",
		"搜索已有应用",
		"复制菜单与按钮权限",
		`data-application-library-results`,
		"新增菜单",
		"/static/application-settings.js",
	} {
		if !strings.Contains(html, expected) {
			t.Fatalf("application settings page is missing %q", expected)
		}
	}
}

func TestPlatformProjectManagerCanBootstrapApplicationSettings(t *testing.T) {
	manager := model.User{
		Username:    "platform-operator",
		Permissions: []string{"system:projects:update"},
	}
	if !platformCanConfigureProjectApplications(manager) {
		t.Fatal("platform project maintainer should be able to initialize application settings")
	}
	if !userCanReadApplicationCenterConfiguration(manager, 8) {
		t.Fatal("new project application settings must not require project membership before initialization")
	}

	viewer := model.User{
		Username:    "viewer",
		Permissions: []string{"system:projects:read"},
	}
	if platformCanConfigureProjectApplications(viewer) || userCanReadApplicationCenterConfiguration(viewer, 8) {
		t.Fatal("read-only project viewers must not receive application configuration access")
	}

	projectConfigurator := model.User{
		Username: "project-configurator",
		ProjectPermissions: map[int64][]string{
			8: {authz.BusinessCode(8, model.ApplicationCenterConfigModule, authz.PermissionMaskCode(authz.PermQuery|authz.PermUpdate))},
		},
	}
	allowed, err := authz.Authorize(projectConfigurator, "system:projects", "update")
	if err != nil || allowed {
		t.Fatalf("empty platform permission set unexpectedly authorized project maintenance: allowed=%t err=%v", allowed, err)
	}
	if platformCanConfigureProjectApplications(projectConfigurator) {
		t.Fatal("project business permissions must not be treated as platform project maintenance")
	}
}
