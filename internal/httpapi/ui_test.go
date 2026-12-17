// Package httpapi（HTTP 接口层）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：ui_test.go
// 功能说明：验证HTTP 接口层的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/model"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestRoleMutationAllowedProtectsAdministratorRole(t *testing.T) {
	administrator := model.Role{ID: 1, IsAdmin: true}
	if roleMutationAllowed(administrator, false) {
		t.Fatal("项目管理员不得通过服务端页面或 API 维护管理员角色")
	}
	if !roleMutationAllowed(administrator, true) || !roleMutationAllowed(model.Role{ID: 2}, false) {
		t.Fatal("平台管理员或普通角色被错误拒绝")
	}
}

// TestPortalProjectPagesKeepEightSlotsAndTwoRows 验证门户页面的预期行为、异常边界和回归约束。
func TestPortalProjectPagesKeepEightSlotsAndTwoRows(t *testing.T) {
	pages := portalProjectPages([]views.ProjectCard{{Name: "急诊综合系统"}, {Name: "项目管理平台"}})
	if len(pages) != 1 {
		t.Fatalf("expected one project page, got %#v", pages)
	}
	if len(pages[0].Rows) != 2 {
		t.Fatalf("expected two project rows, got %#v", pages[0].Rows)
	}
	for index, row := range pages[0].Rows {
		if len(row) != 4 {
			t.Fatalf("row %d should contain four slots, got %d", index, len(row))
		}
	}
	if pages[0].Rows[0][1].Name != "急诊综合系统" || pages[0].Rows[1][2].Name != "项目管理平台" {
		t.Fatalf("the first project should be above and the second below: %#v", pages[0].Rows)
	}
	placeholderCount := 0
	for _, row := range pages[0].Rows {
		for _, card := range row {
			if card.Placeholder {
				placeholderCount++
			}
		}
	}
	if placeholderCount != 6 {
		t.Fatalf("expected six non-interactive placeholders, got %d", placeholderCount)
	}

	threeProjectPages := portalProjectPages([]views.ProjectCard{{Name: "项目一"}, {Name: "项目二"}, {Name: "项目三"}})
	if threeProjectPages[0].Rows[0][1].Name != "项目一" || threeProjectPages[0].Rows[1][2].Name != "项目二" || threeProjectPages[0].Rows[1][1].Name != "项目三" {
		t.Fatalf("three projects should form a centered one-over-two group: %#v", threeProjectPages[0].Rows)
	}
}

// TestMenusAssignableByUserKeepsGrantedMenuAncestors 验证菜单用户菜单的预期行为、异常边界和回归约束。
func TestMenusAssignableByUserKeepsGrantedMenuAncestors(t *testing.T) {
	menus := []model.Menu{
		{ID: 1, Name: "急诊工作台", MenuType: "M"},
		{ID: 2, ParentID: 1, Name: "患者列表", MenuType: "C"},
		{ID: 3, ParentID: 1, Name: "系统配置", MenuType: "C"},
	}
	user := model.User{ProjectMenuGrants: map[int64]map[int64]uint64{101: {2: 3}}}
	filtered := menusAssignableByUser(user, 101, menus)
	if len(filtered) != 2 || filtered[0].ID != 1 || filtered[1].ID != 2 {
		t.Fatalf("expected granted menu and its ancestor, got %#v", filtered)
	}
}

func TestValidateAdminUserPasswordAndRoleIDs(t *testing.T) {
	if err := validateAdminUserPassword("", true); err == nil {
		t.Fatal("创建账号必须要求密码")
	}
	if err := validateAdminUserPassword("short", false); err == nil {
		t.Fatal("重置密码必须至少8个字符")
	}
	if err := validateAdminUserPassword(strings.Repeat("密", 25), false); err == nil {
		t.Fatal("密码不得超过72字节")
	}
	if err := validateAdminUserPassword("secure-密码", false); err != nil {
		t.Fatalf("合法密码被拒绝: %v", err)
	}
	if got := adminRoleIDs("9, 10,9,bad"); len(got) != 2 || got[0] != 9 || got[1] != 10 {
		t.Fatalf("角色解析未去重或过滤非法值: %#v", got)
	}
}

func TestDepartmentsAssignableByUserKeepsScopedAncestors(t *testing.T) {
	departments := []model.Department{
		{ID: 1, Name: "全院"},
		{ID: 2, ParentID: 1, Name: "急诊中心"},
		{ID: 3, ParentID: 2, Name: "急诊科"},
		{ID: 4, ParentID: 1, Name: "门诊部"},
	}
	user := model.User{ProjectDataScopes: map[int64][]model.DataScopeGrant{
		101: {{Scope: "CUSTOM", DepartmentIDs: []int64{3}}},
	}}
	filtered := departmentsAssignableByUser(user, 101, departments)
	if len(filtered) != 3 || filtered[0].ID != 1 || filtered[1].ID != 2 || filtered[2].ID != 3 {
		t.Fatalf("部门范围应保留可访问部门及其祖先: %#v", filtered)
	}
	if got := departmentsAssignableByUser(user, 202, departments); len(got) != 0 {
		t.Fatalf("不得泄漏其他项目部门: %#v", got)
	}

	administrator := model.User{ProjectAdmins: map[int64]bool{101: true}}
	if got := departmentsAssignableByUser(administrator, 101, departments); len(got) != len(departments) {
		t.Fatalf("项目管理员应可分配全部部门: %#v", got)
	}
}

func TestDepartmentRowsExcludeDisplayOnlyAncestors(t *testing.T) {
	user := model.User{ProjectDataScopes: map[int64][]model.DataScopeGrant{
		101: {{Scope: "CUSTOM", DepartmentIDs: []int64{3}}},
	}}
	rows := []map[string]any{
		{"dept_id": int64(1), "dept_name": "全院"},
		{"dept_id": int64(2), "dept_name": "急诊中心"},
		{"dept_id": int64(3), "dept_name": "急诊科"},
		{"dept_id": int64(4), "dept_name": "门诊部"},
	}
	filtered := departmentRowsAccessibleByUser(user, 101, rows)
	if len(filtered) != 1 || filtered[0]["dept_id"] != int64(3) {
		t.Fatalf("列表只能包含直接可访问部门，不能包含树展示祖先: %#v", filtered)
	}
	if got := departmentRowsAccessibleByUser(user, 202, rows); len(got) != 0 {
		t.Fatalf("不得泄漏其他项目部门: %#v", got)
	}
}

func TestDepartmentMutationRejectsDisplayAncestorsAndCrossProjectTargets(t *testing.T) {
	departments := []model.Department{
		{ID: 1, ProjectID: 101, Name: "全院"},
		{ID: 2, ProjectID: 101, ParentID: 1, Name: "急诊中心"},
		{ID: 3, ProjectID: 101, ParentID: 2, Name: "急诊科"},
		{ID: 9, ProjectID: 202, Name: "其他项目"},
	}
	user := model.User{ProjectDataScopes: map[int64][]model.DataScopeGrant{
		101: {{Scope: "CUSTOM", DepartmentIDs: []int64{3}}},
	}}
	if err := validateDepartmentMutation(user, 101, "update", 3, 2, departments); err != nil {
		t.Fatalf("仅展示的现有上级不应阻止名称或排序更新: %v", err)
	}
	if err := validateDepartmentMutation(user, 101, "delete", 2, 0, departments); err == nil {
		t.Fatal("options 中保留的祖先不得成为可删除目标")
	}
	if err := validateDepartmentMutation(user, 101, "update", 3, 1, departments); err == nil {
		t.Fatal("options 中保留的祖先不得成为新的可写上级")
	}
	if err := validateDepartmentMutation(user, 101, "update", 9, 3, departments); err == nil {
		t.Fatal("不得修改其他项目部门")
	}
	if err := validateDepartmentMutation(user, 101, "create", 0, 9, departments); err == nil {
		t.Fatal("不得将其他项目部门设为上级")
	}
	if err := validateDepartmentMutation(user, 101, "create", 0, 0, departments); err == nil {
		t.Fatal("受限数据范围不得创建根部门")
	}
	administrator := model.User{ProjectAdmins: map[int64]bool{101: true}}
	if err := validateDepartmentMutation(administrator, 101, "create", 0, 0, departments); err != nil {
		t.Fatalf("项目管理员应可创建根部门: %v", err)
	}
}

// TestProjectPermissionCodesUseExtendedMaskAndCustomButtons 验证权限编码的预期行为、异常边界和回归约束。
func TestProjectPermissionCodesUseExtendedMaskAndCustomButtons(t *testing.T) {
	menus := []model.Menu{
		{ID: 2, ProjectID: 101, MenuType: "C", ModuleCode: "PATIENT"},
		{ID: 3, ProjectID: 101, MenuType: "F", ModuleCode: "PATIENT", CustomAction: "PRINT"},
	}
	user := model.User{ProjectMenuGrants: map[int64]map[int64]uint64{101: {2: 17, 3: 0}}}
	codes := projectPermissionCodes(user, 101, menus)
	if len(codes) != 2 || codes[0] != "101:PATIENT:10001" || codes[1] != "101:PATIENT:PRINT" {
		t.Fatalf("unexpected project permission codes: %#v", codes)
	}
}

// TestAuthorizationObjectsKeepSystemAndProjectDomainsSeparate 验证授权系统的预期行为、异常边界和回归约束。
func TestAuthorizationObjectsKeepSystemAndProjectDomainsSeparate(t *testing.T) {
	if got := apihelper.AuthorizationObject("projects", 0); got != "system:projects" {
		t.Fatalf("unexpected project object: %s", got)
	}
	if got := apihelper.AuthorizationObject("menus", 101); got != "system:project-menus" {
		t.Fatalf("unexpected project menu catalog object: %s", got)
	}
	if got := apihelper.AuthorizationObject("roles", 101); got != "project:roles" {
		t.Fatalf("unexpected project role object: %s", got)
	}
	if got := apihelper.AuthorizationObject("users", 101); got != "system:users" {
		t.Fatalf("unexpected user identity object: %s", got)
	}
	if got := apihelper.AuthorizationObject("dictionary-items", 0); got != "system:dictionaries" {
		t.Fatalf("dictionary item maintenance must use the dictionary permission domain: %s", got)
	}
}

// TestDictionaryTypePageProvidesItemMaintenanceLink 验证字典页面维护的预期行为、异常边界和回归约束。
func TestDictionaryTypePageProvidesItemMaintenanceLink(t *testing.T) {
	data := views.ResourcePageData{
		Title:              "数据字典",
		Description:        "维护字典类型",
		Resource:           "dictionaries",
		Permissions:        views.ResourcePermissions{Read: true},
		RelatedPermissions: views.ResourcePermissions{Read: true},
		Columns:            []views.ResourceColumn{{Key: "dict_type", Label: "字典类型"}},
		Rows:               []map[string]any{{"dict_type": "LEASE_DEVICE_TYPE"}},
	}
	var rendered strings.Builder
	if err := views.ResourcePage(data).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	if !strings.Contains(html, `href="/dictionary-items?dict_type=LEASE_DEVICE_TYPE"`) {
		t.Fatalf("dictionary type row is missing item maintenance link: %s", html)
	}
	if !strings.Contains(html, "维护字典数据") {
		t.Fatal("dictionary type row is missing item maintenance tooltip")
	}
}

// TestCampusConfigurationRequiresSuperAdmin 验证配置的预期行为、异常边界和回归约束。
func TestCampusConfigurationRequiresSuperAdmin(t *testing.T) {
	delegatedUser := model.User{
		Username:    "operator",
		Roles:       []string{"operator"},
		Permissions: []string{"system:campuses:*"},
	}
	permissions := resourcePermissionsForProject(delegatedUser, "campuses", 0)
	if permissions.Read || permissions.Create || permissions.Update || permissions.Delete {
		t.Fatalf("non-super user must not receive campus configuration permissions: %+v", permissions)
	}
	menu := model.PortalMenu{Path: "/campuses", Permission: "system:campuses:read"}
	if portalMenuAllowedForUser(delegatedUser, menu) {
		t.Fatal("non-super user must not see campus configuration menu")
	}
	projectMenu := model.PortalMenu{Path: "/projects", Permission: "system:projects:read"}
	developer := model.User{Username: "developer", Roles: []string{"developer"}, Permissions: []string{"system:projects:*"}}
	if !portalMenuAllowedForUser(developer, projectMenu) {
		t.Fatal("platform developer should see project management without seeing campus configuration")
	}

	superAdmin := model.User{Username: "admin", Roles: []string{"admin"}, ProjectAdmins: map[int64]bool{0: true}}
	permissions = resourcePermissionsForProject(superAdmin, "campuses", 0)
	if !permissions.Read || !permissions.Create || !permissions.Update || !permissions.Delete {
		t.Fatalf("super admin should receive all campus configuration permissions: %+v", permissions)
	}
	if !portalMenuAllowedForUser(superAdmin, menu) {
		t.Fatal("super admin should see campus configuration menu")
	}
}

// TestProjectConfigurationFormDoesNotExposeGeneratedIdentifiers 验证配置表单的预期行为、异常边界和回归约束。
func TestProjectConfigurationFormDoesNotExposeGeneratedIdentifiers(t *testing.T) {
	definition := uiResourceDefinition("projects")
	for _, field := range definition.Fields {
		if field.Key == "code" || field.Key == "systemId" {
			t.Fatalf("generated identifier must not be editable in project form: %s", field.Key)
		}
	}
}

// TestCampusConfigurationFormDoesNotExposeGeneratedCode 验证配置表单编码的预期行为、异常边界和回归约束。
func TestCampusConfigurationFormDoesNotExposeGeneratedCode(t *testing.T) {
	definition := uiResourceDefinition("campuses")
	for _, field := range definition.Fields {
		if field.Key == "code" {
			t.Fatal("generated campus code must not be editable")
		}
	}
}

// TestDepartmentSelectTreeKeepsThreeLevelsAndExcludesCurrentSubtree 验证部门当前的预期行为、异常边界和回归约束。
func TestDepartmentSelectTreeKeepsThreeLevelsAndExcludesCurrentSubtree(t *testing.T) {
	departments := []model.Department{
		{ID: 1, Name: "门诊临床科室"},
		{ID: 2, ParentID: 1, Name: "内科门诊"},
		{ID: 3, ParentID: 2, Name: "呼吸内科门诊"},
		{ID: 4, ParentID: 3, Name: "不应出现的第四级"},
	}
	tree := views.BuildDepartmentSelectTree(departments, 0)
	if len(tree) != 1 || tree[0].Depth != 1 || len(tree[0].Children) != 1 {
		t.Fatalf("unexpected first and second level tree: %#v", tree)
	}
	thirdLevel := tree[0].Children[0].Children
	if len(thirdLevel) != 1 || thirdLevel[0].Depth != 3 || len(thirdLevel[0].Children) != 0 {
		t.Fatalf("third level must be visible and terminal: %#v", thirdLevel)
	}
	excluded := views.BuildDepartmentSelectTree(departments, 2)
	if len(excluded) != 1 || len(excluded[0].Children) != 0 {
		t.Fatalf("editing a department must exclude itself and descendants: %#v", excluded)
	}
}

// TestPortalProjectPagesPaginateAndPadLastPage 验证门户页面的预期行为、异常边界和回归约束。
func TestPortalProjectPagesPaginateAndPadLastPage(t *testing.T) {
	projects := make([]views.ProjectCard, 13)
	for index := range projects {
		projects[index].Name = "项目"
	}
	pages := portalProjectPages(projects)
	if len(pages) != 2 {
		t.Fatalf("expected two project pages, got %d", len(pages))
	}
	placeholderCount := 0
	for _, row := range pages[1].Rows {
		for _, card := range row {
			if card.Placeholder {
				placeholderCount++
			}
		}
	}
	if placeholderCount != 3 {
		t.Fatalf("expected the last page to be padded with three placeholders, got %d", placeholderCount)
	}
}

// TestDepartmentTableTreeKeepsParentChildOrder 验证部门表格医嘱的预期行为、异常边界和回归约束。
func TestDepartmentTableTreeKeepsParentChildOrder(t *testing.T) {
	rows := []map[string]any{
		{"dept_id": int64(1), "parent_id": int64(0), "dept_name": "门诊临床科室"},
		{"dept_id": int64(2), "parent_id": int64(1), "dept_name": "内科门诊"},
		{"dept_id": int64(3), "parent_id": int64(2), "dept_name": "内分泌门诊"},
		{"dept_id": int64(4), "parent_id": int64(0), "dept_name": "急诊科"},
	}
	tree := views.BuildDepartmentTableTree(rows)
	if len(tree) != 2 || tree[0].ID != 1 || tree[1].ID != 4 {
		t.Fatalf("unexpected department roots: %#v", tree)
	}
	if len(tree[0].Children) != 1 || tree[0].Children[0].ID != 2 || tree[0].Children[0].Depth != 2 {
		t.Fatalf("unexpected second level: %#v", tree[0].Children)
	}
	third := tree[0].Children[0].Children
	if len(third) != 1 || third[0].ID != 3 || third[0].Depth != 3 || len(third[0].AncestorIDs) != 2 {
		t.Fatalf("unexpected third level: %#v", third)
	}
}

// TestDepartmentSearchKeepsMatchingAncestors 验证部门检索的预期行为、异常边界和回归约束。
func TestDepartmentSearchKeepsMatchingAncestors(t *testing.T) {
	rows := []map[string]any{
		{"dept_id": int64(1), "parent_id": int64(0), "dept_name": "门诊临床科室"},
		{"dept_id": int64(2), "parent_id": int64(1), "dept_name": "内科门诊"},
		{"dept_id": int64(3), "parent_id": int64(2), "dept_name": "内分泌门诊"},
		{"dept_id": int64(4), "parent_id": int64(0), "dept_name": "急诊科"},
	}
	filtered := filterResourceRows("departments", rows, "内分泌")
	if len(filtered) != 3 {
		t.Fatalf("expected matching department and two ancestors, got %#v", filtered)
	}
	for index, id := range []int64{1, 2, 3} {
		if filtered[index]["dept_id"] != id {
			t.Fatalf("department search lost hierarchy: %#v", filtered)
		}
	}
}

// TestMutationFailureMessageKeepsSafeReason 验证变更消息的预期行为、异常边界和回归约束。
func TestMutationFailureMessageKeepsSafeReason(t *testing.T) {
	message := mutationFailureMessage("update", errors.New("上级部门不存在或不属于当前项目"))
	if message != "保存失败：上级部门不存在或不属于当前项目" {
		t.Fatalf("unexpected validation message: %q", message)
	}
	databaseMessage := mutationFailureMessage("create", errors.New("Error 1062: Duplicate entry 'A' for key 'name'"))
	if !strings.Contains(databaseMessage, "存在重复数据") || strings.Contains(databaseMessage, "1062") {
		t.Fatalf("database details must be converted to a safe reason: %q", databaseMessage)
	}
}

// TestLoginPageUsesEmployeeNumberAndGlobalFeedback 验证登录页面员工的预期行为、异常边界和回归约束。
func TestLoginPageUsesEmployeeNumberAndGlobalFeedback(t *testing.T) {
	var rendered strings.Builder
	if err := views.LoginPage("").Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	for _, expected := range []string{
		"使用工号继续", "请输入工号", "data-login-password-toggle", "aria-label=\"显示密码\"",
		"<form method=\"post\" action=\"/login\" name=\"login\" autocomplete=\"on\"",
		"data-login-slider", "name=\"sliderVerification\"", "向右滑动完成验证", "安全验证",
		"data-login-remember", "记住账号密码", "data-login-error", "/static/login.js",
		"id=\"global-loading\"", "/static/gsap.min.js", "/static/app.js", "/static/emis-logo.png",
		"rel=\"icon\" type=\"image/png\" sizes=\"32x32\" href=\"/static/favicon-32.png\"",
		"rel=\"apple-touch-icon\" sizes=\"180x180\" href=\"/static/apple-touch-icon.png\"",
	} {
		if !strings.Contains(html, expected) {
			t.Fatalf("login page is missing %q", expected)
		}
	}
}

// TestLoginSliderVerificationRequiresCompleteValue 验证页面登录只接受滑块终点值，拒绝缺失、部分和伪装值。
func TestLoginSliderVerificationRequiresCompleteValue(t *testing.T) {
	for value, expected := range map[string]bool{
		"": false, "0": false, "99": false, "100": true, " 100 ": true, "100.0": false, "101": false,
	} {
		if actual := loginSliderVerified(value); actual != expected {
			t.Fatalf("loginSliderVerified(%q)=%t, want %t", value, actual, expected)
		}
	}
}

// TestPageLoginPostRejectsIncompleteSlider 验证页面登录在认证账号密码前拒绝未完成的滑块。
func TestPageLoginPostRejectsIncompleteSlider(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("username=admin&password=secret&sliderVerification=99"))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	new(Server).pageLoginPost(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("incomplete slider status=%d, want %d", response.Code, http.StatusBadRequest)
	}
	if !strings.Contains(response.Body.String(), "请先完成滑动验证") {
		t.Fatal("incomplete slider response must explain how to continue")
	}
}

// TestProjectMenuFormUsesShoelaceDialogControls 验证菜单表单的预期行为、异常边界和回归约束。
func TestProjectMenuFormUsesShoelaceDialogControls(t *testing.T) {
	data := views.ProjectMenusPageData{
		ProjectID:           101,
		SelectedProjectName: "急诊综合系统",
		FormMode:            "create",
		FormValues:          projectMenuFormDefaults(),
		Permissions:         views.ResourcePermissions{Read: true, Create: true, Update: true},
	}
	var rendered strings.Builder
	if err := views.ProjectMenusPage(data).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	formStart := strings.Index(html, `id="project-menu-form"`)
	if formStart < 0 {
		t.Fatal("project menu form was not rendered")
	}
	formEnd := strings.Index(html[formStart:], "</form>")
	if formEnd < 0 {
		t.Fatal("project menu form closing tag was not rendered")
	}
	formHTML := html[formStart : formStart+formEnd]
	for _, expected := range []string{"<sl-dialog", "<sl-input", "<sl-select", "<sl-tree", "<sl-radio-group", "<sl-radio-button", "/static/shoelace.css", "/static/shoelace.js"} {
		if !strings.Contains(html, expected) {
			t.Fatalf("project menu dialog is missing %q", expected)
		}
	}
	for _, input := range regexp.MustCompile(`<input\b[^>]*>`).FindAllString(formHTML, -1) {
		if !strings.Contains(input, `type="hidden"`) {
			t.Fatalf("project menu dialog must only use native inputs for hidden submitted values: %s", input)
		}
	}
	if strings.Contains(formHTML, "<select") {
		t.Fatalf("project menu dialog must not contain native select controls: %s", formHTML)
	}
	if data.FormValues["icon"] != "layout-grid" {
		t.Fatalf("new project menus should have a Shoelace-selectable default icon: %#v", data.FormValues)
	}
	states := strings.Index(formHTML, `class="project-menu-dialog-states`)
	name := strings.Index(formHTML, `name="menuName"`)
	if states < 0 || name < 0 || states > name {
		t.Fatal("menu type, visibility, and status controls must be rendered in the first form row")
	}
}

// TestUserFormUsesEmployeeIdentityAndNamedProjectOptions 验证用户表单员工选项的预期行为、异常边界和回归约束。
func TestUserFormUsesEmployeeIdentityAndNamedProjectOptions(t *testing.T) {
	if !resourceUsesCampusScope("users") {
		t.Fatal("user management must be scoped to the selected project for department and role options")
	}
	definition := uiResourceDefinition("users")
	for _, field := range definition.Fields {
		if field.Key == "userName" {
			t.Fatal("user form must not expose a separate login account")
		}
	}
	data := views.ResourcePageData{
		User:        model.User{ID: 1, RealName: "系统管理员"},
		UserInitial: "系",
		Title:       definition.Title,
		Description: definition.Description,
		Resource:    "users",
		ProjectID:   101,
		Projects:    []model.Project{{ID: 101, Name: "急诊综合系统", Code: "emis"}},
		Permissions: views.ResourcePermissions{Read: true, Create: true, Update: true},
		Columns:     definition.Columns,
		Fields:      definition.Fields,
		FormMode:    "create",
		FormValues:  resourceFormDefaults(definition.Fields),
		DepartmentOptions: []model.Department{
			{ID: 1, ProjectID: 101, Name: "门诊临床科室"},
			{ID: 2, ProjectID: 101, ParentID: 1, Name: "急诊科"},
		},
		RoleOptions: []model.Role{{ID: 9, ProjectID: 101, Name: "急诊护士", Key: "triage_nurse", Status: "0"}},
	}
	var rendered strings.Builder
	if err := views.ResourcePage(data).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	for _, expected := range []string{"<sl-dialog", `name="employeeNo"`, `name="deptId"`, `name="roleIds"`, "门诊临床科室", "急诊科", "急诊护士", "triage_nurse", "请选择部门"} {
		if !strings.Contains(html, expected) {
			t.Fatalf("user dialog is missing %q", expected)
		}
	}
	if strings.Contains(html, `name="userName"`) || strings.Contains(html, "角色 ID") || strings.Contains(html, "部门 ID") {
		t.Fatal("user dialog must expose names instead of account, department IDs, or role IDs")
	}
}

// TestMedicationResourceIsProjectScopedAndMaintainsDrugMasterFields 验证药品资源用药字段的预期行为、异常边界和回归约束。
func TestMedicationResourceIsProjectScopedAndMaintainsDrugMasterFields(t *testing.T) {
	if uiResourcePath("/medications") != "medications" {
		t.Fatal("medication page path must be registered")
	}
	if !resourceUsesCampusScope("medications") {
		t.Fatal("medication management must be scoped to the selected project")
	}
	definition := uiResourceDefinition("medications")
	if definition.Title != "药品管理" {
		t.Fatalf("unexpected medication page title: %q", definition.Title)
	}
	fields := make(map[string]bool, len(definition.Fields))
	for _, field := range definition.Fields {
		fields[field.Key] = true
	}
	for _, expected := range []string{"drugCode", "drugName", "genericName", "specification", "dosageForm", "unit", "manufacturer", "approvalNumber", "category", "status"} {
		if !fields[expected] {
			t.Fatalf("medication form is missing %q", expected)
		}
	}
}
