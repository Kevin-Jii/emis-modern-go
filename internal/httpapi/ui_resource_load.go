// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：ui_resource_load.go
// 功能说明：负责管理页面的数据准备、表单处理、权限校验、状态提示和服务端组件渲染。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// loadResourceRows 加载资源，并保持调用方约定的输入、输出和错误边界。
func (s *Server) loadResourceRows(ctx context.Context, data *views.ResourcePageData) {
	rows, err := s.store.ListTableForProject(ctx, resourceTable(data.Resource), data.ProjectID)
	if err != nil {
		data.Error = "查询资源失败，请检查数据库连接"
		return
	}
	if data.Resource != "roles" || data.IsSuperAdmin || data.User.ProjectAdmins[data.ProjectID] {
		for _, row := range rows {
			row["_manageable"] = true
			if data.Resource == "roles" && !data.IsSuperAdmin && data.User.ProjectAdmins[data.ProjectID] && rowBool(row["is_admin"]) {
				row["_manageable"] = false
			}
		}
		data.Rows = rows
		return
	}
	filtered := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		roleID := int64Value(fmt.Sprint(row["role_id"]))
		owned := slices.Contains(data.User.ProjectRoleIDs[data.ProjectID], roleID)
		manageable, manageErr := s.store.CanManageRole(ctx, data.User, data.ProjectID, roleID)
		if owned || (manageErr == nil && manageable) {
			row["_manageable"] = manageErr == nil && manageable
			filtered = append(filtered, row)
		}
	}
	data.Rows = filtered
}

// applyDictionaryTypeContext 应用字典上下文，并保持调用方约定的输入、输出和错误边界。
func applyDictionaryTypeContext(data *views.ResourcePageData, r *http.Request) {
	if data.Resource != "dictionary-items" {
		return
	}
	data.DictionaryType = strings.TrimSpace(r.URL.Query().Get("dict_type"))
	if data.DictionaryType != "" && data.FormValues["dictType"] == "" {
		data.FormValues["dictType"] = data.DictionaryType
	}
}

// filterDictionaryTypeRows 构建筛选字典，并保持调用方约定的输入、输出和错误边界。
func filterDictionaryTypeRows(rows []map[string]any, dictType string) []map[string]any {
	dictType = strings.TrimSpace(dictType)
	if dictType == "" {
		return rows
	}
	filtered := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(fmt.Sprint(row["dict_type"])) == dictType {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

// rowBool 把数据库行中的任意值转换为布尔状态，仅接受 1 或 true 表示启用。
func rowBool(value any) bool {
	text := strings.ToLower(strings.TrimSpace(fmt.Sprint(value)))
	return text == "1" || text == "true"
}

// loadResourceForm 加载资源表单，并保持调用方约定的输入、输出和错误边界。
func (s *Server) loadResourceForm(r *http.Request, data *views.ResourcePageData) {
	mode := r.URL.Query().Get("form")
	if mode != "create" && mode != "edit" {
		return
	}
	if mode == "create" {
		if !data.Permissions.Create {
			data.FormError = "当前账号没有新增权限"
			return
		}
		data.FormMode = mode
		return
	}
	if !data.Permissions.Update {
		data.FormError = "当前账号没有编辑权限"
		return
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id <= 0 {
		data.FormError = "编辑记录不存在"
		return
	}
	key := resourceIDField(data.Resource)
	for _, row := range data.Rows {
		if fmt.Sprint(row[key]) == strconv.FormatInt(id, 10) {
			data.FormMode = mode
			data.FormID = id
			data.FormValues = resourceFormValues(row, data.Fields)
			if data.Resource == "roles" {
				s.loadRolePolicy(r.Context(), data)
			}
			return
		}
	}
	data.FormError = "编辑记录不存在"
}

// loadRolePolicy 加载角色，并保持调用方约定的输入、输出和错误边界。
func (s *Server) loadRolePolicy(ctx context.Context, data *views.ResourcePageData) {
	grants, grantErr := s.store.RoleMenuGrants(ctx, data.ProjectID, data.FormID)
	departmentIDs, departmentErr := s.store.RoleDepartmentIDs(ctx, data.ProjectID, data.FormID)
	if grantErr != nil || departmentErr != nil {
		data.FormError = "角色菜单或部门权限加载失败"
		return
	}
	data.RoleMenuTree.Selected = grants
	data.RoleDepartmentTree.Selected = departmentIDs
}

// resourcePermissionsForProject 执行资源权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func resourcePermissionsForProject(user model.User, resource string, projectID int64) views.ResourcePermissions {
	return views.ResourcePermissions{
		Read:   resourcePermissionAllowedForProject(user, resource, "read", projectID),
		Create: resourcePermissionAllowedForProject(user, resource, "create", projectID),
		Update: resourcePermissionAllowedForProject(user, resource, "update", projectID),
		Delete: resourcePermissionAllowedForProject(user, resource, "delete", projectID),
	}
}

// resourcePermissionAllowed 执行资源权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func resourcePermissionAllowed(user model.User, resource, action string) bool {
	allowed, err := authz.Authorize(user, authorizationObject(resource, 0), action)
	return err == nil && allowed
}

// resourcePermissionAllowedForProject 执行资源权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func resourcePermissionAllowedForProject(user model.User, resource, action string, projectID int64) bool {
	if resource == "campuses" {
		return isSuperAdmin(user)
	}
	allowed, err := authz.AuthorizeForProject(user, projectID, authorizationObject(resource, projectID), action)
	return err == nil && allowed
}

// authorizationObject 执行授权，并保持调用方约定的输入、输出和错误边界。
func authorizationObject(resource string, projectID int64) string {
	if resource == "menus" {
		return "system:project-menus"
	}
	if resource == "dictionary-items" {
		return "system:dictionaries"
	}
	if projectID > 0 && (resource == "roles" || resource == "departments") {
		return "project:" + resource
	}
	return "system:" + resource
}

// resourceUsesCampusScope 执行资源数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func resourceUsesCampusScope(resource string) bool {
	return resource == "users" || resource == "roles" || resource == "departments" || resource == "medications"
}

// isSuperAdmin 同时兼容平台级项目管理员标记和旧版 admin 角色标识。
func isSuperAdmin(user model.User) bool {
	return user.ProjectAdmins[0] || slices.Contains(user.Roles, "admin")
}

func roleMutationAllowed(role model.Role, superAdmin bool) bool {
	return superAdmin || !role.IsAdmin
}
