package httpapi

import (
	"context"
	"fmt"
	"sort"

	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

type roleMenuOption struct {
	Menu          model.Menu       `json:"menu"`
	Grantable     bool             `json:"grantable"`
	AvailableMask uint64           `json:"availableMask"`
	Children      []roleMenuOption `json:"children"`
}

type roleDepartmentOption struct {
	Department model.Department       `json:"department"`
	Available  bool                   `json:"available"`
	Children   []roleDepartmentOption `json:"children"`
}

type roleMenuGrant struct {
	MenuID         int64  `json:"menuId"`
	PermissionMask uint64 `json:"permissionMask"`
}

type rolePolicyDetail struct {
	Role          model.Role      `json:"role"`
	MenuGrants    []roleMenuGrant `json:"menuGrants"`
	DepartmentIDs []int64         `json:"departmentIds"`
}

// roleOptionsContract 将服务端模板使用的授权树转换为原生客户端可直接消费的 JSON 契约。
// roleOptionsContract 授权树数据带院区信息可分组（二期）：角色/部门/菜单
// 节点各自带 campusIds（空 = 通用），campuses 为院区目录供分组标题。
func roleOptionsContract(user model.User, projectID int64, manageable, parents []model.Role, menus []model.Menu, departments []model.Department, campuses []model.Campus) map[string]any {
	menus = menusAssignableByUser(user, projectID, menus)
	departments = departmentsAssignableByUser(user, projectID, departments)
	menuTree := views.BuildMenuPermissionTree(menus, nil)
	departmentTree := views.BuildDepartmentPermissionTree(departments, nil)
	administrator := user.ProjectAdmins[0] || user.ProjectAdmins[projectID]
	availableMenus := user.ProjectMenuGrants[projectID]
	availableDepartments := make(map[int64]bool, len(departments))
	for _, department := range departments {
		availableDepartments[department.ID] = administrator || authz.CanAccessRow(user, projectID, department.ID, 0)
	}
	dataScopes := []string{"DEPARTMENT", "CUSTOM", "SELF"}
	if administrator {
		dataScopes = append([]string{"ALL", "DEPARTMENT_TREE"}, dataScopes...)
	} else {
		for _, grant := range user.ProjectDataScopes[projectID] {
			if grant.Scope == "ALL" || grant.Scope == "DEPARTMENT_TREE" {
				dataScopes = append([]string{"DEPARTMENT_TREE"}, dataScopes...)
				break
			}
		}
	}
	if campuses == nil {
		campuses = []model.Campus{}
	}
	return map[string]any{
		"campuses":          campuses,
		"manageableRoles":   manageable,
		"parentRoles":       parents,
		"menuTree":          roleMenuOptions(menuTree.Nodes, administrator, availableMenus),
		"departments":       roleDepartmentOptions(departmentTree.Nodes, availableDepartments),
		"allowedDataScopes": dataScopes,
		"permissions":       resourcePermissionsForProject(user, "roles", projectID),
	}
}

func roleMenuOptions(nodes []views.MenuPermissionNode, administrator bool, available map[int64]uint64) []roleMenuOption {
	result := make([]roleMenuOption, 0, len(nodes))
	for _, node := range nodes {
		mask, grantable := available[node.Menu.ID]
		if administrator {
			mask, grantable = authz.StandardPermissionMask, true
		}
		result = append(result, roleMenuOption{Menu: node.Menu, Grantable: grantable, AvailableMask: mask, Children: roleMenuOptions(node.Children, administrator, available)})
	}
	return result
}

func roleDepartmentOptions(nodes []views.DepartmentPermissionNode, available map[int64]bool) []roleDepartmentOption {
	result := make([]roleDepartmentOption, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, roleDepartmentOption{Department: node.Department, Available: available[node.Department.ID], Children: roleDepartmentOptions(node.Children, available)})
	}
	return result
}

func rolePolicyContract(role model.Role, grants map[int64]uint64, departments map[int64]bool) rolePolicyDetail {
	menuIDs := make([]int64, 0, len(grants))
	for menuID := range grants {
		menuIDs = append(menuIDs, menuID)
	}
	sort.Slice(menuIDs, func(i, j int) bool { return menuIDs[i] < menuIDs[j] })
	menuGrants := make([]roleMenuGrant, 0, len(menuIDs))
	for _, menuID := range menuIDs {
		menuGrants = append(menuGrants, roleMenuGrant{MenuID: menuID, PermissionMask: grants[menuID]})
	}
	departmentIDs := make([]int64, 0, len(departments))
	for departmentID, selected := range departments {
		if selected {
			departmentIDs = append(departmentIDs, departmentID)
		}
	}
	sort.Slice(departmentIDs, func(i, j int) bool { return departmentIDs[i] < departmentIDs[j] })
	return rolePolicyDetail{Role: role, MenuGrants: menuGrants, DepartmentIDs: departmentIDs}
}

// scopeRolePolicySelections 限制策略选择值为操作者可以再次委托的范围，避免详情接口泄露链外授权。
func scopeRolePolicySelections(user model.User, projectID int64, grants map[int64]uint64, departments map[int64]bool) (map[int64]uint64, map[int64]bool) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return grants, departments
	}
	scopedGrants := make(map[int64]uint64)
	for menuID, mask := range grants {
		if actorMask, available := user.ProjectMenuGrants[projectID][menuID]; available {
			scopedGrants[menuID] = mask & actorMask
		}
	}
	scopedDepartments := make(map[int64]bool)
	for departmentID, selected := range departments {
		if selected && authz.CanAccessRow(user, projectID, departmentID, 0) {
			scopedDepartments[departmentID] = true
		}
	}
	return scopedGrants, scopedDepartments
}

func rolePolicySelectionsChanged(grants, scopedGrants map[int64]uint64, departments, scopedDepartments map[int64]bool) bool {
	if len(scopedGrants) != len(grants) || len(scopedDepartments) != len(departments) {
		return true
	}
	for menuID, mask := range grants {
		if scopedMask, exists := scopedGrants[menuID]; !exists || scopedMask != mask {
			return true
		}
	}
	return false
}

func (s *Server) loadRoleOptions(ctx context.Context, user model.User, projectID int64) (map[string]any, error) {
	manageable, manageableErr := s.store.ManageableRoles(ctx, user, projectID)
	parents, parentErr := s.store.DelegatableRoles(ctx, user, projectID)
	menus, menuErr := s.store.ListProjectMenus(ctx, projectID)
	departments, departmentErr := s.store.ListDepartments(ctx, projectID)
	if manageableErr != nil || parentErr != nil || menuErr != nil || departmentErr != nil {
		return nil, fmt.Errorf("load role options")
	}
	campuses, campusErr := s.store.ListCampuses(ctx)
	if campusErr != nil {
		campuses = []model.Campus{}
	}
	return roleOptionsContract(user, projectID, manageable, parents, menus, departments, campuses), nil
}

func (s *Server) loadNativeRolePolicy(ctx context.Context, user model.User, projectID, roleID int64) (rolePolicyDetail, error) {
	allowed, err := s.store.CanManageRole(ctx, user, projectID, roleID)
	if err != nil || !allowed {
		return rolePolicyDetail{}, fmt.Errorf("不能查看当前委托层级之外的角色策略")
	}
	roles, err := s.store.ManageableRoles(ctx, user, projectID)
	if err != nil {
		return rolePolicyDetail{}, err
	}
	var role model.Role
	found := false
	for _, candidate := range roles {
		if candidate.ID == roleID {
			role, found = candidate, true
			break
		}
	}
	if !found {
		return rolePolicyDetail{}, fmt.Errorf("角色不存在")
	}
	grants, grantErr := s.store.RoleMenuGrants(ctx, projectID, roleID)
	departments, departmentErr := s.store.RoleDepartmentIDs(ctx, projectID, roleID)
	if grantErr != nil || departmentErr != nil {
		return rolePolicyDetail{}, fmt.Errorf("角色策略加载失败")
	}
	scopedGrants, scopedDepartments := scopeRolePolicySelections(user, projectID, grants, departments)
	if rolePolicySelectionsChanged(grants, scopedGrants, departments, scopedDepartments) {
		return rolePolicyDetail{}, fmt.Errorf("角色含当前账号不可委托的策略，不能编辑")
	}
	return rolePolicyContract(role, scopedGrants, scopedDepartments), nil
}
