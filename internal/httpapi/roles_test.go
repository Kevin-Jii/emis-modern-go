package httpapi

import (
	"slices"
	"testing"

	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/model"
)

func TestRoleOptionsContractScopesNativeGrantChoices(t *testing.T) {
	const projectID int64 = 101
	user := model.User{
		ProjectMenuGrants: map[int64]map[int64]uint64{projectID: {2: 5}},
		ProjectDataScopes: map[int64][]model.DataScopeGrant{projectID: {{Scope: "DEPARTMENT", DepartmentIDs: []int64{12}}}},
	}
	menus := []model.Menu{
		{ID: 1, ProjectID: projectID, Name: "父菜单", MenuType: "M"},
		{ID: 2, ProjectID: projectID, ParentID: 1, Name: "可授权菜单", MenuType: "C"},
		{ID: 3, ProjectID: projectID, Name: "链外菜单", MenuType: "C"},
	}
	departments := []model.Department{
		{ID: 10, ProjectID: projectID, Name: "医院"},
		{ID: 11, ProjectID: projectID, ParentID: 10, Name: "急诊中心"},
		{ID: 12, ProjectID: projectID, ParentID: 11, Name: "分诊科"},
		{ID: 20, ProjectID: projectID, Name: "链外科室"},
	}
	manageable := []model.Role{{ID: 8, ProjectID: projectID, Name: "下级角色"}}
	parents := []model.Role{{ID: 7, ProjectID: projectID, Name: "当前角色", CanDelegate: true}}

	contract := roleOptionsContract(user, projectID, manageable, parents, menus, departments, nil)
	menuTree := contract["menuTree"].([]roleMenuOption)
	if len(menuTree) != 1 || menuTree[0].Menu.ID != 1 || len(menuTree[0].Children) != 1 {
		t.Fatalf("menu tree leaked an out-of-chain menu: %#v", menuTree)
	}
	if menuTree[0].Grantable || menuTree[0].AvailableMask != 0 || !menuTree[0].Children[0].Grantable || menuTree[0].Children[0].AvailableMask != 5 {
		t.Fatalf("unexpected scoped menu masks or grantability: %#v", menuTree)
	}
	if scopes := contract["allowedDataScopes"].([]string); len(scopes) != 3 || slices.Contains(scopes, "DEPARTMENT_TREE") || slices.Contains(scopes, "ALL") {
		t.Fatalf("department-only user received escalating data scope choices: %#v", scopes)
	}
	departmentTree := contract["departments"].([]roleDepartmentOption)
	if len(departmentTree) != 1 || departmentTree[0].Department.ID != 10 || departmentTree[0].Available {
		t.Fatalf("department ancestors must be display-only: %#v", departmentTree)
	}
	if departmentTree[0].Children[0].Available || !departmentTree[0].Children[0].Children[0].Available {
		t.Fatalf("only directly scoped department should be grantable: %#v", departmentTree)
	}
	if got := contract["manageableRoles"].([]model.Role); len(got) != 1 || got[0].ID != 8 {
		t.Fatalf("unexpected manageable roles: %#v", got)
	}
}

func TestRoleOptionsContractAllowsTreeOnlyToTreeScopedDelegate(t *testing.T) {
	const projectID int64 = 101
	user := model.User{
		ProjectMenuGrants: map[int64]map[int64]uint64{projectID: {}},
		ProjectDataScopes: map[int64][]model.DataScopeGrant{projectID: {{Scope: "DEPARTMENT_TREE", DepartmentIDs: []int64{11, 12}}}},
	}
	contract := roleOptionsContract(user, projectID, nil, nil, nil, []model.Department{{ID: 11, ProjectID: projectID}, {ID: 12, ProjectID: projectID, ParentID: 11}}, nil)
	if scopes := contract["allowedDataScopes"].([]string); len(scopes) != 4 || scopes[0] != "DEPARTMENT_TREE" || slices.Contains(scopes, "ALL") {
		t.Fatalf("tree-scoped user lost safe delegated tree choice: %#v", scopes)
	}
}

func TestScopeRolePolicySelectionsRemovesOutOfChainPolicy(t *testing.T) {
	const projectID int64 = 101
	user := model.User{
		ProjectMenuGrants: map[int64]map[int64]uint64{projectID: {2: 3}},
		ProjectDataScopes: map[int64][]model.DataScopeGrant{projectID: {{Scope: "DEPARTMENT", DepartmentIDs: []int64{11}}}},
	}
	grants, departments := scopeRolePolicySelections(user, projectID, map[int64]uint64{2: 7, 8: 1}, map[int64]bool{11: true, 21: true})
	if len(grants) != 1 || grants[2] != 3 {
		t.Fatalf("policy grants were not intersected with actor scope: %#v", grants)
	}
	if len(departments) != 1 || !departments[11] {
		t.Fatalf("policy departments leaked actor-inaccessible values: %#v", departments)
	}
}

func TestRolePolicySelectionsChangedDetectsMaskedPermissionWithoutBreakingZeroGrant(t *testing.T) {
	departments := map[int64]bool{11: true}
	if !rolePolicySelectionsChanged(map[int64]uint64{2: 7}, map[int64]uint64{2: 3}, departments, departments) {
		t.Fatal("菜单权限位被裁剪时未拒绝编辑")
	}
	if rolePolicySelectionsChanged(map[int64]uint64{9: 0}, map[int64]uint64{9: 0}, departments, departments) {
		t.Fatal("合法的零掩码存在性授权被误判为裁剪")
	}
}

func TestRoleMenuOptionsKeepZeroMaskButtonGrant(t *testing.T) {
	nodes := []views.MenuPermissionNode{{Menu: model.Menu{ID: 9, Name: "打印", MenuType: "F"}}}
	options := roleMenuOptions(nodes, false, map[int64]uint64{9: 0})
	if len(options) != 1 || !options[0].Grantable || options[0].AvailableMask != 0 {
		t.Fatalf("按钮节点的零掩码存在性授权丢失: %#v", options)
	}
}

func TestRolePolicyContractProducesStableEditableSelection(t *testing.T) {
	role := model.Role{ID: 9, ProjectID: 101, ParentRoleID: 7, DataScope: "DEPARTMENT", ValidFrom: "2026-01-01T08:00", ValidUntil: "2026-12-31T18:00", CampusIDs: []int64{1, 2}}
	detail := rolePolicyContract(role, map[int64]uint64{8: 3, 2: 1}, map[int64]bool{21: true, 13: false, 11: true})
	if detail.Role.ID != role.ID || detail.Role.ProjectID != role.ProjectID || detail.Role.ParentRoleID != role.ParentRoleID ||
		detail.Role.DataScope != role.DataScope || detail.Role.ValidFrom != role.ValidFrom || detail.Role.ValidUntil != role.ValidUntil ||
		len(detail.Role.CampusIDs) != 2 || detail.Role.CampusIDs[0] != 1 || detail.Role.CampusIDs[1] != 2 {
		t.Fatalf("role policy lost role fields: %#v", detail.Role)
	}
	if len(detail.MenuGrants) != 2 || detail.MenuGrants[0].MenuID != 2 || detail.MenuGrants[1].MenuID != 8 {
		t.Fatalf("menu grants are not stable: %#v", detail.MenuGrants)
	}
	if len(detail.DepartmentIDs) != 2 || detail.DepartmentIDs[0] != 11 || detail.DepartmentIDs[1] != 21 {
		t.Fatalf("department selection is not stable: %#v", detail.DepartmentIDs)
	}
}
