package httpapi

import (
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
