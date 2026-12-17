// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：ui_resource_data.go
// 功能说明：负责管理页面的数据准备、表单处理、权限校验、状态提示和服务端组件渲染。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// resourcePageData 构建资源页面数据，并保持调用方约定的输入、输出和错误边界。
func (s *Server) resourcePageData(ctx context.Context, user model.User, resource string, selectedProjectID int64) views.ResourcePageData {
	definition := uiResourceDefinition(resource)
	data := views.ResourcePageData{
		User:        user,
		UserInitial: userInitial(user),
		Title:       definition.Title,
		Description: definition.Description,
		Resource:    resource,
		Columns:     definition.Columns,
		Fields:      definition.Fields,
		FormValues:  resourceFormDefaults(definition.Fields),
	}
	if resourceUsesCampusScope(resource) {
		projects, err := s.store.ListProjects(ctx)
		if err != nil {
			data.Error = "项目列表加载失败，请检查数据库连接"
		} else {
			data.Projects = accessibleProjects(user, projects)
			for _, project := range data.Projects {
				if project.ID == selectedProjectID {
					data.ProjectID = project.ID
					break
				}
			}
			if data.ProjectID == 0 && len(data.Projects) > 0 {
				data.ProjectID = data.Projects[0].ID
			}
		}
	}
	if resource == "campuses" {
		projects, err := s.store.ListProjects(ctx)
		if err != nil {
			data.Error = "项目列表加载失败，请检查数据库连接"
		} else {
			data.Projects = projects
		}
	}
	data.IsSuperAdmin = apihelper.IsSuperAdmin(user)
	if resource == "projects" {
		data.ApplicationSettingsProjects = make(map[int64]bool)
		projects, err := s.store.ListProjects(ctx)
		if err != nil {
			data.Error = "项目列表加载失败，请检查数据库连接"
		} else {
			for _, project := range projects {
				if userCanReadApplicationCenterConfiguration(user, project.ID) {
					data.ApplicationSettingsProjects[project.ID] = true
				}
			}
		}
	}
	if resource == "departments" && data.ProjectID > 0 {
		departments, err := s.store.ListDepartments(ctx, data.ProjectID)
		if err != nil {
			data.Error = "部门树加载失败，请检查数据库连接"
		} else {
			data.DepartmentOptions = departmentsAssignableByUser(user, data.ProjectID, departments)
		}
	}
	if resource == "users" && data.ProjectID > 0 {
		departments, departmentErr := s.store.ListDepartments(ctx, data.ProjectID)
		roles, roleErr := s.store.AssignableRoles(ctx, user, data.ProjectID)
		if departmentErr != nil || roleErr != nil {
			data.Error = "用户部门或角色数据加载失败，请检查数据库连接"
		} else {
			data.DepartmentOptions = departmentsAssignableByUser(user, data.ProjectID, departments)
			data.RoleOptions = roles
		}
	}
	if resource == "roles" && data.ProjectID > 0 {
		menus, menuErr := s.store.ListProjectMenus(ctx, data.ProjectID)
		departments, departmentErr := s.store.ListDepartments(ctx, data.ProjectID)
		parents, parentErr := s.store.DelegatableRoles(ctx, user, data.ProjectID)
		if menuErr != nil || departmentErr != nil || parentErr != nil {
			data.Error = "角色授权数据加载失败，请检查菜单、部门和委托关系"
		} else {
			menus = menusAssignableByUser(user, data.ProjectID, menus)
			departments = departmentsAssignableByUser(user, data.ProjectID, departments)
			data.RoleMenuTree = views.BuildMenuPermissionTree(menus, nil)
			if !data.IsSuperAdmin && !user.ProjectAdmins[data.ProjectID] {
				data.RoleMenuTree.Available = user.ProjectMenuGrants[data.ProjectID]
			}
			data.RoleDepartmentTree = views.BuildDepartmentPermissionTree(departments, nil)
			if !data.IsSuperAdmin && !user.ProjectAdmins[data.ProjectID] {
				data.RoleDepartmentTree.Available = make(map[int64]bool)
				for _, department := range departments {
					data.RoleDepartmentTree.Available[department.ID] = authz.CanAccessRow(user, data.ProjectID, department.ID, 0)
				}
			}
			data.RoleParents = parents
			if data.FormValues["dataScope"] == "" {
				data.FormValues["dataScope"] = "DEPARTMENT"
			}
			if !data.IsSuperAdmin && !user.ProjectAdmins[data.ProjectID] && data.FormValues["parentRoleId"] == "" && len(parents) > 0 {
				data.FormValues["parentRoleId"] = strconv.FormatInt(parents[0].ID, 10)
			}
		}
	}
	data.Permissions = resourcePermissionsForProject(user, resource, data.ProjectID)
	if resource == "dictionaries" {
		data.RelatedPermissions = resourcePermissionsForProject(user, "dictionary-items", 0)
	}
	groups, err := s.portalMenuGroups(ctx, user)
	if err != nil {
		data.Error = "平台菜单加载失败，请稍后重试"
	} else {
		data.MenuGroups = filterMenuGroups(groups, uiResourceGroupKey(resource))
	}
	return data
}

// projectMenusPageData 构建菜单页面数据，并保持调用方约定的输入、输出和错误边界。
func (s *Server) projectMenusPageData(ctx context.Context, user model.User, selectedProjectID int64) views.ProjectMenusPageData {
	data := views.ProjectMenusPageData{
		User:        user,
		UserInitial: userInitial(user),
		FormValues:  projectMenuFormDefaults(),
	}
	groups, err := s.portalMenuGroups(ctx, user)
	if err != nil {
		data.Error = "平台菜单加载失败，请稍后重试"
	} else {
		data.MenuGroups = filterMenuGroups(groups, "assets")
	}
	projects, err := s.store.ListProjects(ctx)
	if err != nil {
		data.Error = "项目列表加载失败，请检查数据库连接"
		return data
	}
	data.Projects = accessibleProjects(user, projects)
	for _, project := range data.Projects {
		if project.ID == selectedProjectID {
			data.ProjectID = project.ID
			data.SelectedProjectName = project.Name
			break
		}
	}
	if data.ProjectID == 0 && len(data.Projects) > 0 {
		data.ProjectID = data.Projects[0].ID
		data.SelectedProjectName = data.Projects[0].Name
	}
	if data.ProjectID == 0 {
		data.Error = "暂无可管理项目，请先创建项目"
		return data
	}
	data.Permissions = resourcePermissionsForProject(user, "menus", data.ProjectID)
	menus, err := s.store.ListProjectMenus(ctx, data.ProjectID)
	if err != nil {
		data.Error = "项目菜单加载失败，请检查数据库连接"
		return data
	}
	data.Menus = menus
	data.ParentOptions = menus
	return data
}

// loadProjectMenuForm 加载菜单表单，并保持调用方约定的输入、输出和错误边界。
func (s *Server) loadProjectMenuForm(r *http.Request, data *views.ProjectMenusPageData) {
	mode := r.URL.Query().Get("form")
	if mode != "create" && mode != "edit" {
		return
	}
	if data.ProjectID == 0 {
		data.FormError = "请先选择项目"
		return
	}
	if mode == "create" {
		if !data.Permissions.Create {
			data.FormError = "当前账号没有新增项目菜单权限"
			return
		}
		data.FormMode = mode
		return
	}
	if !data.Permissions.Update {
		data.FormError = "当前账号没有编辑项目菜单权限"
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		data.FormError = "编辑菜单不存在"
		return
	}
	for _, menu := range data.ParentOptions {
		if menu.ID == id {
			data.FormMode = mode
			data.FormID = id
			data.FormValues = projectMenuFormValues(menu)
			return
		}
	}
	data.FormError = "编辑菜单不存在"
}

// projectMenuFormDefaults 执行菜单表单，并保持调用方约定的输入、输出和错误边界。
func projectMenuFormDefaults() map[string]string {
	return map[string]string{"parentId": "0", "menuType": "C", "icon": "layout-grid", "orderNum": "0", "visible": "0", "status": "0"}
}

// projectMenuFormValues 执行菜单表单，并保持调用方约定的输入、输出和错误边界。
func projectMenuFormValues(menu model.Menu) map[string]string {
	return map[string]string{
		"parentId":     strconv.FormatInt(menu.ParentID, 10),
		"menuName":     menu.Name,
		"path":         menu.Path,
		"component":    menu.Component,
		"menuType":     defaultString(menu.MenuType, "C"),
		"moduleCode":   menu.ModuleCode,
		"customAction": menu.CustomAction,
		"icon":         defaultString(menu.Icon, "layout-grid"),
		"orderNum":     strconv.Itoa(menu.OrderNum),
		"visible":      defaultString(menu.Visible, "0"),
		"status":       defaultString(menu.Status, "0"),
	}
}

// projectMenuFormValuesFromPayload 构建菜单表单，并保持调用方约定的输入、输出和错误边界。
func projectMenuFormValuesFromPayload(values url.Values) map[string]string {
	result := projectMenuFormDefaults()
	for key := range values {
		result[key] = values.Get(key)
	}
	return result
}

// filterProjectMenus 执行筛选菜单，并保持调用方约定的输入、输出和错误边界。
func filterProjectMenus(menus []model.Menu, query string) []model.Menu {
	if strings.TrimSpace(query) == "" {
		return menus
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	return filterSlice(menus, func(menu model.Menu) bool {
		text := strings.ToLower(strings.Join([]string{menu.Name, menu.Path, menu.Component, menu.ModuleCode, menu.CustomAction, menu.Permission, menu.Icon}, " "))
		return strings.Contains(text, needle)
	})
}

// projectMenuActionLabel 生成菜单操作标签，并保持调用方约定的输入、输出和错误边界。
func projectMenuActionLabel(action string) string { return actionLabel(action, "项目菜单") }
