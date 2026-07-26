package httpapi

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/model"
)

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

func TestAuthorizationObjectsKeepSystemAndProjectDomainsSeparate(t *testing.T) {
	if got := authorizationObject("projects", 0); got != "system:projects" {
		t.Fatalf("unexpected project object: %s", got)
	}
	if got := authorizationObject("menus", 101); got != "system:project-menus" {
		t.Fatalf("unexpected project menu catalog object: %s", got)
	}
	if got := authorizationObject("roles", 101); got != "project:roles" {
		t.Fatalf("unexpected project role object: %s", got)
	}
	if got := authorizationObject("users", 101); got != "system:users" {
		t.Fatalf("unexpected user identity object: %s", got)
	}
	if got := authorizationObject("dictionary-items", 0); got != "system:dictionaries" {
		t.Fatalf("dictionary item maintenance must use the dictionary permission domain: %s", got)
	}
}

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

func TestProjectConfigurationFormDoesNotExposeGeneratedIdentifiers(t *testing.T) {
	definition := uiResourceDefinition("projects")
	for _, field := range definition.Fields {
		if field.Key == "code" || field.Key == "systemId" {
			t.Fatalf("generated identifier must not be editable in project form: %s", field.Key)
		}
	}
}

func TestCampusConfigurationFormDoesNotExposeGeneratedCode(t *testing.T) {
	definition := uiResourceDefinition("campuses")
	for _, field := range definition.Fields {
		if field.Key == "code" {
			t.Fatal("generated campus code must not be editable")
		}
	}
}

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

func TestLoginPageUsesEmployeeNumberAndGlobalFeedback(t *testing.T) {
	var rendered strings.Builder
	if err := views.LoginPage("").Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	html := rendered.String()
	for _, expected := range []string{"使用工号继续", "请输入工号", "id=\"global-loading\"", "/static/gsap.min.js", "/static/app.js"} {
		if !strings.Contains(html, expected) {
			t.Fatalf("login page is missing %q", expected)
		}
	}
}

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
