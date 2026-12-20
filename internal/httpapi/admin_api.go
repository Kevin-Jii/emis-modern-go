// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：admin_api.go
// 功能说明：装配 HTTP 服务依赖，并处理认证、兼容接口、请求解析、权限过滤和统一响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// apiAdmin 分派旧版管理资源接口，并统一执行资源解析、权限校验和增删改查处理。
func (s *Server) apiAdmin(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录已失效")
		return
	}
	resource := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/admin/"), "/")
	parts := strings.Split(resource, "/")
	resource = parts[0]
	if resource == "resources" && r.Method == http.MethodGet {
		s.apiAdminResources(w, r, user)
		return
	}
	info, exists := store.AdminResource(resource)
	if !exists {
		s.writeMessage(w, 404, "管理资源不存在")
		return
	}
	action := apihelper.ActionForMethod(r.Method)
	if action == "" || (info.ReadOnly && action != "read") {
		return
	}
	var rolePayload url.Values
	if (resourceUsesCampusScope(resource) || platformScopedAdminResource(resource)) && r.Method != http.MethodGet {
		var err error
		rolePayload, err = parsePayload(r)
		if err != nil {
			s.writeMessage(w, http.StatusBadRequest, "请求参数格式错误")
			return
		}
	}
	projectID := int64(0)
	if resourceUsesCampusScope(resource) || platformScopedAdminResource(resource) {
		if rolePayload != nil {
			projectID = int64Value(firstValue(rolePayload, "projectId", "project_id"))
		}
		if projectID <= 0 {
			projectID = int64Value(firstValue(r.URL.Query(), "project_id", "projectId"))
		}
	}
	if resourceUsesCampusScope(resource) {
		if !s.requirePermissionForProject(w, r, user, info.Permission, action, projectID) {
			return
		}
	} else if !s.requirePermission(w, r, user, info.Permission, action) {
		return
	}
	// 三期平台隔离：字典/配置/文件/药品注入当前院区，汇总权限显式放行；
	// values 补 projectId 供 store 落章与可见性校验（客户端已传则不覆盖）。
	if platformScopedAdminResource(resource) {
		if !apihelper.AttachCampusContextForProject(w, r, user, projectID) {
			return
		}
		if rolePayload != nil && projectID > 0 && firstValue(rolePayload, "projectId", "project_id") == "" {
			rolePayload.Set("projectId", strconv.FormatInt(projectID, 10))
		}
	}
	if resource == "departments" && projectID <= 0 {
		s.writeMessage(w, http.StatusBadRequest, "项目 ID 无效")
		return
	}
	if resource == "departments" && len(parts) == 2 && parts[1] == "options" && r.Method == http.MethodGet {
		departments, err := s.store.ListDepartments(r.Context(), projectID)
		if err != nil {
			s.writeMessage(w, http.StatusInternalServerError, "部门数据加载失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
			"departments": departmentsAssignableByUser(user, projectID, departments),
			"permissions": resourcePermissionsForProject(user, "departments", projectID),
		}})
		return
	}
	if resource == "users" && len(parts) == 2 && parts[1] == "options" && r.Method == http.MethodGet {
		if projectID <= 0 {
			s.writeMessage(w, http.StatusBadRequest, "项目 ID 无效")
			return
		}
		departments, departmentErr := s.store.ListDepartments(r.Context(), projectID)
		roles, roleErr := s.store.AssignableRoles(r.Context(), user, projectID)
		if departmentErr != nil || roleErr != nil {
			s.writeMessage(w, http.StatusInternalServerError, "用户部门或角色数据加载失败")
			return
		}
		departments = departmentsAssignableByUser(user, projectID, departments)
		permissions := resourcePermissionsForProject(user, "users", projectID)
		permissions.Create = permissions.Create && apihelper.IsSuperAdmin(user)
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
			"departments": departments, "roles": roles, "permissions": permissions,
		}})
		return
	}
	if resource == "roles" && len(parts) == 2 && parts[1] == "options" && r.Method == http.MethodGet {
		if projectID <= 0 {
			s.writeMessage(w, http.StatusBadRequest, "项目 ID 无效")
			return
		}
		data, err := s.loadRoleOptions(r.Context(), user, projectID)
		if err != nil {
			s.writeMessage(w, http.StatusInternalServerError, "角色授权数据加载失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": data})
		return
	}
	if resource == "roles" && len(parts) == 3 && parts[2] == "policy" && r.Method == http.MethodGet {
		if projectID <= 0 {
			s.writeMessage(w, http.StatusBadRequest, "项目 ID 无效")
			return
		}
		roleID, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || roleID <= 0 {
			s.writeMessage(w, http.StatusBadRequest, "角色 ID 无效")
			return
		}
		data, err := s.loadNativeRolePolicy(r.Context(), user, projectID, roleID)
		if err != nil {
			s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": data})
		return
	}
	if len(parts) == 1 && r.Method == http.MethodGet {
		var rows []map[string]any
		var err error
		if (resourceUsesCampusScope(resource) || platformScopedAdminResource(resource)) && projectID > 0 {
			rows, err = s.store.ListTableForProject(r.Context(), resourceTable(resource), projectID)
		} else {
			rows, err = s.store.ListTable(r.Context(), resourceTable(resource))
		}
		if err != nil {
			s.writeMessage(w, 500, "查询管理资源失败")
			return
		}
		// 二期：显式声明 campusId 时按当前院区收窄部门/用户行
		// （部门院区限定不符不可见）；未声明保持管理全量视角。
		currentCampusID, campusNarrowing, campusErr := explicitCampusScope(user, r)
		if campusErr != nil {
			s.writeCampusError(w, campusErr)
			return
		}
		var departmentCampuses map[int64][]int64
		if campusNarrowing && (resource == "users" || resource == "departments") {
			departmentCampuses = s.store.DepartmentCampusAssignments(r.Context())
		}
		if resource == "users" {
			filtered := make([]map[string]any, 0, len(rows))
			for _, row := range rows {
				departmentID := int64Value(fmt.Sprint(row["dept_id"]))
				if campusNarrowing {
					if authz.CanAccessRowInCampus(user, projectID, departmentID, int64Value(fmt.Sprint(row["user_id"])), currentCampusID, departmentCampuses[departmentID]) {
						filtered = append(filtered, row)
					}
				} else if authz.CanAccessRow(user, projectID, departmentID, int64Value(fmt.Sprint(row["user_id"]))) {
					filtered = append(filtered, row)
				}
			}
			rows = filtered
		} else if resource == "departments" {
			if campusNarrowing {
				rows = filterSlice(rows, func(row map[string]any) bool {
					departmentID := int64Value(fmt.Sprint(row["dept_id"]))
					return departmentID > 0 && authz.CanAccessRowInCampus(user, projectID, departmentID, 0, currentCampusID, departmentCampuses[departmentID])
				})
			} else {
				rows = departmentRowsAccessibleByUser(user, projectID, rows)
			}
		}
		for _, row := range rows {
			delete(row, "password_hash")
		}
		if resource == "users" {
			s.attachUserCampusRows(r.Context(), rows)
		}
		if resource == "roles" {
			s.attachRoleCampusRows(r.Context(), rows)
		}
		if resource == "departments" {
			s.attachDepartmentCampusRows(r.Context(), rows)
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": rows, "total": len(rows)})
		return
	}
	if len(parts) == 1 && r.Method == http.MethodPost {
		var values map[string]string
		if rolePayload != nil {
			values = formValuesFromPayload(rolePayload)
		} else {
			var err error
			values, err = payloadValues(r)
			if err != nil {
				s.writeMessage(w, 400, "请求参数格式错误")
				return
			}
		}
		if resource == "roles" {
			if err := s.prepareRoleMutation(r.Context(), user, projectID, "create", 0, values); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
		}
		if resource == "departments" {
			if err := s.authorizeDepartmentMutation(r.Context(), user, projectID, "create", 0, int64Value(values["parentId"])); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
		}
		if resource == "users" {
			if !apihelper.IsSuperAdmin(user) {
				s.writeMessage(w, http.StatusForbidden, "只有平台管理员可以创建全局账号")
				return
			}
			if err := validateAdminUserPassword(values["password"], true); err != nil {
				s.writeMessage(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := s.validateUserMutation(r.Context(), user, projectID, 0, values); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
		}
		id, err := s.store.CreateAdminResource(r.Context(), resource, values)
		if err != nil {
			s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "创建失败", "detail": err.Error()})
			return
		}
		s.audit(r, user, resource, "create", "创建资源")
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "创建成功", "data": map[string]any{"id": id}})
		return
	}
	if len(parts) != 2 {
		s.writeMessage(w, 404, "资源路径无效")
		return
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		s.writeMessage(w, 400, "资源 ID 无效")
		return
	}
	if r.Method == http.MethodGet {
		var rows []map[string]any
		var listErr error
		if (resourceUsesCampusScope(resource) || platformScopedAdminResource(resource)) && projectID > 0 {
			rows, listErr = s.store.ListTableForProject(r.Context(), resourceTable(resource), projectID)
		} else {
			rows, listErr = s.store.ListTable(r.Context(), resourceTable(resource))
		}
		if listErr != nil {
			s.writeMessage(w, 500, "查询管理资源失败")
			return
		}
		currentCampusID, campusNarrowing, campusErr := explicitCampusScope(user, r)
		if campusErr != nil {
			s.writeCampusError(w, campusErr)
			return
		}
		var departmentCampuses map[int64][]int64
		if campusNarrowing && (resource == "users" || resource == "departments") {
			departmentCampuses = s.store.DepartmentCampusAssignments(r.Context())
		}
		key := resourceIDField(resource)
		for _, row := range rows {
			if fmt.Sprint(row[key]) == strconv.FormatInt(id, 10) {
				if resource == "users" {
					departmentID := int64Value(fmt.Sprint(row["dept_id"]))
					accessible := authz.CanAccessRow(user, projectID, departmentID, id)
					if campusNarrowing {
						accessible = authz.CanAccessRowInCampus(user, projectID, departmentID, id, currentCampusID, departmentCampuses[departmentID])
					}
					if !accessible {
						s.writeMessage(w, http.StatusNotFound, "资源不存在")
						return
					}
				}
				if resource == "departments" {
					accessible := authz.CanAccessRow(user, projectID, id, 0)
					if campusNarrowing {
						accessible = authz.CanAccessRowInCampus(user, projectID, id, 0, currentCampusID, departmentCampuses[id])
					}
					if !accessible {
						s.writeMessage(w, http.StatusNotFound, "资源不存在")
						return
					}
				}
				delete(row, "password_hash")
				if resource == "users" {
					s.attachUserCampusRows(r.Context(), []map[string]any{row})
				}
				if resource == "roles" {
					s.attachRoleCampusRows(r.Context(), []map[string]any{row})
				}
				if resource == "departments" {
					s.attachDepartmentCampusRows(r.Context(), []map[string]any{row})
				}
				s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": row})
				return
			}
		}
		s.writeMessage(w, 404, "资源不存在")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var values map[string]string
		if rolePayload != nil {
			values = formValuesFromPayload(rolePayload)
		} else {
			var parseErr error
			values, parseErr = payloadValues(r)
			if parseErr != nil {
				s.writeMessage(w, 400, "请求参数格式错误")
				return
			}
		}
		if resource == "roles" {
			if err := s.prepareRoleMutation(r.Context(), user, projectID, "update", id, values); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
		}
		if resource == "departments" {
			if err := s.authorizeDepartmentMutation(r.Context(), user, projectID, "update", id, int64Value(values["parentId"])); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
		}
		if resource == "users" {
			if err := validateAdminUserPassword(values["password"], false); err != nil {
				s.writeMessage(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := s.validateUserMutation(r.Context(), user, projectID, id, values); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
			if !apihelper.IsSuperAdmin(user) {
				if err := s.store.UpdateUserProjectRoles(r.Context(), id, projectID, adminRoleIDs(values["roleIds"])); err != nil {
					s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "项目角色更新失败", "detail": err.Error()})
					return
				}
				s.audit(r, user, resource, "update", fmt.Sprintf("更新用户 %d 的项目角色", id))
				s.writeMessage(w, http.StatusOK, "项目角色已更新；全局账号资料未修改")
				return
			}
		}
		if err := s.store.UpdateAdminResource(r.Context(), resource, id, values); err != nil {
			s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "更新失败", "detail": err.Error()})
			return
		}
		s.audit(r, user, resource, "update", fmt.Sprintf("更新资源 %d", id))
		s.writeMessage(w, 200, "更新成功")
	case http.MethodDelete:
		var deleteErr error
		if resource == "roles" {
			if err := s.prepareRoleMutation(r.Context(), user, projectID, "delete", id, map[string]string{}); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
			deleteErr = s.store.DeleteRole(r.Context(), projectID, id)
		} else if resource == "departments" {
			if err := s.authorizeDepartmentMutation(r.Context(), user, projectID, "delete", id, 0); err != nil {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": err.Error()})
				return
			}
			deleteErr = s.store.DeleteDepartment(r.Context(), projectID, id)
		} else if resource == "medications" {
			deleteErr = s.store.DeleteMedication(r.Context(), projectID, id)
		} else if resource == "users" {
			if allowed, err := s.userManageableInProject(r.Context(), user, projectID, id); err != nil || !allowed {
				s.writeJSON(w, http.StatusForbidden, map[string]any{"code": http.StatusForbidden, "message": "不能移除当前数据范围或项目之外的用户"})
				return
			}
			deleteErr = s.store.RemoveUserFromProject(r.Context(), id, projectID)
		} else {
			deleteErr = s.store.DeleteAdminResource(r.Context(), resource, id)
		}
		if deleteErr != nil {
			s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "删除失败", "detail": deleteErr.Error()})
			return
		}
		s.audit(r, user, resource, "delete", fmt.Sprintf("删除资源 %d", id))
		s.writeMessage(w, 200, "删除成功")
	default:
		s.writeMessage(w, 405, "请求方法不允许")
	}
}

// apiAdminResources 处理资源接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiAdminResources(w http.ResponseWriter, r *http.Request, user model.User) {
	resources := make([]map[string]any, 0)
	projectPermissions := map[string]bool{}
	for _, action := range []string{"read", "create", "update", "delete"} {
		projectPermissions[action] = apihelper.ResourcePermissionAllowedForProject(user, "projects", action, 0)
	}
	resources = append(resources, map[string]any{"key": "projects", "label": "项目管理", "readOnly": false, "permissions": projectPermissions})
	for _, key := range []string{"campuses", "users", "roles", "departments", "dictionaries", "dictionary-items", "medications", "files", "configs", "logs"} {
		info, _ := store.AdminResource(key)
		read, create, update, remove := false, false, false, false
		if key == "campuses" {
			read = apihelper.IsSuperAdmin(user)
			create, update, remove = read, read, read
		} else if resourceUsesCampusScope(key) {
			object := apihelper.AuthorizationObject(key, 1)
			read, _ = authz.AuthorizeInAnyProject(user, object, "read")
			create, _ = authz.AuthorizeInAnyProject(user, object, "create")
			update, _ = authz.AuthorizeInAnyProject(user, object, "update")
			remove, _ = authz.AuthorizeInAnyProject(user, object, "delete")
			if key == "users" {
				create = create && apihelper.IsSuperAdmin(user)
			}
		} else {
			object := apihelper.AuthorizationObject(key, 0)
			read, _ = authz.Authorize(user, object, "read")
			create, _ = authz.Authorize(user, object, "create")
			update, _ = authz.Authorize(user, object, "update")
			remove, _ = authz.Authorize(user, object, "delete")
		}
		resources = append(resources, map[string]any{"key": info.Key, "label": info.Label, "readOnly": info.ReadOnly, "permissions": map[string]bool{"read": read, "create": create, "update": update, "delete": remove}})
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": resources})
}
