// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：ui_validation.go
// 功能说明：负责管理页面的数据准备、表单处理、权限校验、状态提示和服务端组件渲染。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"fmt"
	"strings"
	"unicode/utf8"
)

// prepareRoleMutation 准备角色变更，并保持调用方约定的输入、输出和错误边界。
func (s *Server) prepareRoleMutation(ctx context.Context, user model.User, projectID int64, action string, roleID int64, values map[string]string) error {
	values["actorIsSuperAdmin"] = "0"
	if apihelper.IsSuperAdmin(user) {
		values["actorIsSuperAdmin"] = "1"
	}
	if action == "create" {
		allowed, err := s.store.CanDelegateFromRole(ctx, user, projectID, int64Value(values["parentRoleId"]))
		if err != nil || !allowed {
			return fmt.Errorf("只能在自己的有效委托链下创建角色")
		}
	} else {
		allowed, err := s.store.CanManageRole(ctx, user, projectID, roleID)
		if err != nil || !allowed {
			return fmt.Errorf("不能管理当前委托层级之外的角色")
		}
		if !apihelper.IsSuperAdmin(user) {
			roles, listErr := s.store.ListRoles(ctx, projectID)
			if listErr != nil {
				return fmt.Errorf("角色策略加载失败")
			}
			for _, role := range roles {
				if role.ID == roleID && !roleMutationAllowed(role, false) {
					return fmt.Errorf("项目管理员角色只能由平台管理员维护")
				}
			}
		}
		if action == "update" {
			allowed, err = s.store.CanDelegateFromRole(ctx, user, projectID, int64Value(values["parentRoleId"]))
			if err != nil || !allowed {
				return fmt.Errorf("上级角色不在当前账号的委托范围内")
			}
		}
	}
	if action != "delete" {
		if err := s.store.ValidateDelegatedRolePolicy(ctx, user, projectID, values); err != nil {
			return err
		}
	}
	return nil
}

func validateAdminUserPassword(password string, required bool) error {
	if password == "" {
		if required {
			return fmt.Errorf("密码不能为空")
		}
		return nil
	}
	if utf8.RuneCountInString(password) < 8 {
		return fmt.Errorf("密码至少需要8个字符")
	}
	if len([]byte(password)) > accountPasswordMax {
		return fmt.Errorf("密码不能超过72个字节")
	}
	return nil
}

func adminRoleIDs(value string) []int64 {
	result := make([]int64, 0)
	seen := make(map[int64]bool)
	for item := range strings.SplitSeq(value, ",") {
		roleID := int64Value(strings.TrimSpace(item))
		if roleID > 0 && !seen[roleID] {
			seen[roleID] = true
			result = append(result, roleID)
		}
	}
	return result
}

// validateUserMutation 校验用户目标、部门数据范围和可分配角色，防止跨项目或委托链提权。
func (s *Server) validateUserMutation(ctx context.Context, user model.User, projectID, targetUserID int64, values map[string]string) error {
	if targetUserID > 0 {
		allowed, err := s.userManageableInProject(ctx, user, projectID, targetUserID)
		if err != nil || !allowed {
			return fmt.Errorf("不能管理当前数据范围或项目之外的用户")
		}
	}
	departmentID := int64Value(values["deptId"])
	if departmentID <= 0 || !authz.CanAccessRow(user, projectID, departmentID, targetUserID) {
		return fmt.Errorf("不能将用户分配到当前数据范围之外的部门")
	}
	roles, err := s.store.AssignableRoles(ctx, user, projectID)
	if err != nil {
		return fmt.Errorf("用户角色授权范围加载失败")
	}
	assignable := make(map[int64]bool, len(roles))
	for _, role := range roles {
		assignable[role.ID] = true
	}
	selected := 0
	for item := range strings.SplitSeq(values["roleIds"], ",") {
		roleID := int64Value(strings.TrimSpace(item))
		if roleID <= 0 {
			continue
		}
		selected++
		if !assignable[roleID] {
			return fmt.Errorf("不能分配当前委托范围之外的角色")
		}
	}
	if selected == 0 {
		return fmt.Errorf("请至少选择一个可分配角色")
	}
	return nil
}

func (s *Server) userManageableInProject(ctx context.Context, user model.User, projectID, targetUserID int64) (bool, error) {
	member, err := s.store.UserInProject(ctx, targetUserID, projectID)
	if err != nil || !member {
		return false, err
	}
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true, nil
	}
	rows, err := s.store.ListTableForProject(ctx, resourceTable("users"), projectID)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if int64Value(fmt.Sprint(row["user_id"])) == targetUserID {
			return authz.CanAccessRow(user, projectID, int64Value(fmt.Sprint(row["dept_id"])), targetUserID), nil
		}
	}
	return false, nil
}

// accessibleProjects 执行项目，并保持调用方约定的输入、输出和错误边界。
func accessibleProjects(user model.User, projects []model.Project) []model.Project {
	projects = enabledProjects(projects)
	if resourcePermissionAllowed(user, "projects", "read") {
		return projects
	}
	filtered := make([]model.Project, 0, len(projects))
	for _, project := range projects {
		if _, hasRoles := user.ProjectRoles[project.ID]; hasRoles {
			filtered = append(filtered, project)
			continue
		}
		if _, hasPermissions := user.ProjectPermissions[project.ID]; hasPermissions {
			filtered = append(filtered, project)
		}
	}
	return filtered
}

// menusAssignableByUser 执行菜单用户，并保持调用方约定的输入、输出和错误边界。
func menusAssignableByUser(user model.User, projectID int64, menus []model.Menu) []model.Menu {
	if apihelper.IsSuperAdmin(user) || user.ProjectAdmins[projectID] {
		return menus
	}
	grants := user.ProjectMenuGrants[projectID]
	if len(grants) == 0 {
		return nil
	}
	byID := make(map[int64]model.Menu, len(menus))
	selected := make(map[int64]bool, len(grants))
	for _, menu := range menus {
		byID[menu.ID] = menu
	}
	for menuID := range grants {
		for menuID > 0 && !selected[menuID] {
			selected[menuID] = true
			menuID = byID[menuID].ParentID
		}
	}
	filtered := make([]model.Menu, 0, len(selected))
	for _, menu := range menus {
		if selected[menu.ID] {
			filtered = append(filtered, menu)
		}
	}
	return filtered
}

// departmentRowsAccessibleByUser 只保留用户按数据范围可直接访问的部门行。
// 与 options 树不同，这里不补齐祖先，避免把仅用于展示的祖先误认为可读写目标。
func departmentRowsAccessibleByUser(user model.User, projectID int64, rows []map[string]any) []map[string]any {
	return filterSlice(rows, func(row map[string]any) bool {
		departmentID := int64Value(fmt.Sprint(row["dept_id"]))
		return departmentID > 0 && authz.CanAccessRow(user, projectID, departmentID, 0)
	})
}

// validateDepartmentMutation 校验部门写入边界，确保仅用于树展示的祖先不会获得写权限。
// departments 必须是 projectID 下的权威部门集合，因此也会拒绝跨项目目标。
func validateDepartmentMutation(user model.User, projectID int64, action string, targetID, parentID int64, departments []model.Department) error {
	if projectID <= 0 {
		return fmt.Errorf("项目 ID 无效")
	}
	byID := make(map[int64]model.Department, len(departments))
	for _, department := range departments {
		if department.ProjectID == projectID {
			byID[department.ID] = department
		}
	}
	var target model.Department
	if action != "create" {
		var exists bool
		target, exists = byID[targetID]
		if targetID <= 0 || !exists || !authz.CanAccessRow(user, projectID, targetID, 0) {
			return fmt.Errorf("不能管理当前数据范围或项目之外的部门")
		}
	}
	if action == "create" || action == "update" {
		unchangedParent := action == "update" && target.ParentID == parentID
		if parentID > 0 {
			if _, exists := byID[parentID]; !exists || (!unchangedParent && !authz.CanAccessRow(user, projectID, parentID, 0)) {
				return fmt.Errorf("上级部门不在当前数据范围或项目内")
			}
		} else if !unchangedParent && !authz.CanAccessRow(user, projectID, 0, 0) {
			return fmt.Errorf("只有全项目数据范围可以维护根部门")
		}
	}
	return nil
}

func (s *Server) authorizeDepartmentMutation(ctx context.Context, user model.User, projectID int64, action string, targetID, parentID int64) error {
	departments, err := s.store.ListDepartments(ctx, projectID)
	if err != nil {
		return fmt.Errorf("部门数据范围加载失败")
	}
	return validateDepartmentMutation(user, projectID, action, targetID, parentID, departments)
}

// departmentsAssignableByUser 返回可访问部门，并补齐祖先供树形选项展示。
func departmentsAssignableByUser(user model.User, projectID int64, departments []model.Department) []model.Department {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return departments
	}
	byID := make(map[int64]model.Department, len(departments))
	selected := make(map[int64]bool)
	for _, department := range departments {
		byID[department.ID] = department
		if authz.CanAccessRow(user, projectID, department.ID, 0) {
			selected[department.ID] = true
		}
	}
	for departmentID := range selected {
		parentID := byID[departmentID].ParentID
		for parentID > 0 && !selected[parentID] {
			selected[parentID] = true
			parentID = byID[parentID].ParentID
		}
	}
	filtered := make([]model.Department, 0, len(selected))
	for _, department := range departments {
		if selected[department.ID] {
			filtered = append(filtered, department)
		}
	}
	return filtered
}

// enabledProjects 执行项目，并保持调用方约定的输入、输出和错误边界。
func enabledProjects(projects []model.Project) []model.Project {
	return filterSlice(projects, func(p model.Project) bool { return p.Enabled })
}
