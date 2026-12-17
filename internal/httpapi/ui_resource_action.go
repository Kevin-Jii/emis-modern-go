// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：ui_resource_action.go
// 功能说明：负责管理页面的数据准备、表单处理、权限校验、状态提示和服务端组件渲染。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/model"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// pageProjectMenus 处理菜单页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageProjectMenus(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	projectID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("project_id")), 10, 64)
	data := s.projectMenusPageData(r.Context(), user, projectID)
	if !apihelper.ResourcePermissionAllowedForProject(user, "menus", "read", data.ProjectID) {
		http.Error(w, "没有访问该项目菜单的权限", http.StatusForbidden)
		return
	}
	data.Query = strings.TrimSpace(r.URL.Query().Get("q"))
	s.loadProjectMenuForm(r, &data)
	data.Menus = filterProjectMenus(data.Menus, data.Query)
	writeComponent(w, http.StatusOK, views.ProjectMenusPage(data), r)
}

// pageProjectMenuAction 处理菜单操作页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageProjectMenuAction(w http.ResponseWriter, r *http.Request, projectID, menuID int64, action string) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	if !apihelper.ResourcePermissionAllowedForProject(user, "menus", action, projectID) {
		http.Error(w, "没有执行该操作的权限", http.StatusForbidden)
		return
	}

	values, err := payloadValues(r)
	if err != nil {
		s.renderProjectMenuActionError(w, r, user, projectID, menuID, action, nil, "请求参数格式错误")
		return
	}
	payload := stringValuesToURLValues(values)
	var menu model.Menu
	switch action {
	case "create":
		menu = menuFromPayload(payload)
		menu.ProjectID = projectID
		_, err = s.store.CreateMenu(r.Context(), menu)
	case "update":
		menu = menuFromPayload(payload)
		menu.ID = menuID
		menu.ProjectID = projectID
		err = s.store.UpdateMenu(r.Context(), menu)
	case "delete":
		err = s.store.DeleteMenu(r.Context(), projectID, menuID)
	}
	if err != nil {
		message := mutationFailureMessage(action, err)
		s.renderProjectMenuActionError(w, r, user, projectID, menuID, action, payload, message)
		return
	}

	s.audit(r, user, "projects", action, projectMenuActionLabel(action))
	redirect := "/project-menus?project_id=" + strconv.FormatInt(projectID, 10)
	http.Redirect(w, r, redirectWithNotice(redirect, mutationSuccessMessage(action)), http.StatusSeeOther)
}

// renderProjectMenuActionError 渲染菜单操作错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) renderProjectMenuActionError(w http.ResponseWriter, r *http.Request, user model.User, projectID, menuID int64, action string, values url.Values, message string) {
	data := s.projectMenusPageData(r.Context(), user, projectID)
	data.Query = strings.TrimSpace(r.URL.Query().Get("q"))
	data.FormError = message
	if action == "create" || action == "update" {
		data.FormMode = resourceFormMode(action)
		data.FormID = menuID
		data.FormValues = projectMenuFormValuesFromPayload(values)
	}
	data.Menus = filterProjectMenus(data.Menus, data.Query)
	writeComponent(w, http.StatusBadRequest, views.ProjectMenusPage(data), r)
}

// pageResourceAction 处理资源操作页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageResourceAction(w http.ResponseWriter, r *http.Request, resource, action string, id int64) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	values, err := payloadValues(r)
	if err != nil {
		projectID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("project_id")), 10, 64)
		s.renderResourceActionError(w, r, user, resource, action, id, projectID, nil, "请求参数格式错误")
		return
	}
	projectID := int64Value(values["projectId"])
	if projectID == 0 {
		projectID, _ = strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("project_id")), 10, 64)
	}
	if !apihelper.ResourcePermissionAllowedForProject(user, resource, action, projectID) {
		http.Error(w, "没有执行该操作的权限", http.StatusForbidden)
		return
	}
	if resource == "roles" {
		if err := s.prepareRoleMutation(r.Context(), user, projectID, action, id, values); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
	}

	switch action {
	case "create":
		if resource == "projects" {
			var created model.Project
			created, err = s.store.CreateProject(r.Context(), projectFromPayload(stringValuesToURLValues(values)))
			if err == nil {
				s.ensureProjectKnowledgeDictionaries(r.Context(), created.ID)
			}
		} else {
			_, err = s.store.CreateAdminResource(r.Context(), resource, values)
		}
	case "update":
		if resource == "projects" {
			project := projectFromPayload(stringValuesToURLValues(values))
			project.ID = id
			err = s.store.UpdateProject(r.Context(), project)
		} else {
			err = s.store.UpdateAdminResource(r.Context(), resource, id, values)
		}
	case "delete":
		if resource == "projects" {
			err = s.store.DeleteProject(r.Context(), id)
		} else if resource == "roles" {
			err = s.store.DeleteRole(r.Context(), projectID, id)
		} else if resource == "departments" {
			err = s.store.DeleteDepartment(r.Context(), projectID, id)
		} else if resource == "medications" {
			err = s.store.DeleteMedication(r.Context(), projectID, id)
		} else {
			err = s.store.DeleteAdminResource(r.Context(), resource, id)
		}
	}
	if err != nil {
		message := mutationFailureMessage(action, err)
		s.renderResourceActionError(w, r, user, resource, action, id, projectID, stringValuesToURLValues(values), message)
		return
	}

	s.audit(r, user, resource, action, resourceActionLabel(action))
	redirect := "/" + resource
	if resourceUsesCampusScope(resource) && projectID > 0 {
		redirect += "?project_id=" + strconv.FormatInt(projectID, 10)
	}
	if resource == "dictionary-items" {
		dictType := strings.TrimSpace(values["dictType"])
		if dictType == "" {
			dictType = strings.TrimSpace(values["dict_type"])
		}
		if dictType != "" {
			redirect += "?dict_type=" + url.QueryEscape(dictType)
		}
	}
	http.Redirect(w, r, redirectWithNotice(redirect, mutationSuccessMessage(action)), http.StatusSeeOther)
}

// renderResourceActionError 渲染资源操作错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) renderResourceActionError(w http.ResponseWriter, r *http.Request, user model.User, resource, action string, id, projectID int64, values url.Values, message string) {
	data := s.resourcePageData(r.Context(), user, resource, projectID)
	data.FormMode = resourceFormMode(action)
	data.FormID = id
	data.FormError = message
	data.FormValues = formValuesFromPayload(values)
	applyDictionaryTypeContext(&data, r)
	if resource == "roles" {
		applyPostedRolePolicy(&data, data.FormValues)
	}
	data.Query = strings.TrimSpace(r.URL.Query().Get("q"))
	s.loadResourceRows(r.Context(), &data)
	data.Rows = filterDictionaryTypeRows(data.Rows, data.DictionaryType)
	data.Rows = filterResourceRows(resource, data.Rows, data.Query)
	writeComponent(w, http.StatusBadRequest, views.ResourcePage(data), r)
}

// applyPostedRolePolicy 应用角色，并保持调用方约定的输入、输出和错误边界。
func applyPostedRolePolicy(data *views.ResourcePageData, values map[string]string) {
	grants := make(map[int64]uint64)
	for item := range strings.SplitSeq(values["menuGrants"], ",") {
		parts := strings.Split(strings.TrimSpace(item), "|")
		if len(parts) != 2 {
			continue
		}
		menuID := int64Value(parts[0])
		mask, err := strconv.ParseUint(parts[1], 10, 64)
		if err == nil && menuID > 0 {
			grants[menuID] = mask
		}
	}
	departments := make(map[int64]bool)
	for item := range strings.SplitSeq(values["departmentIds"], ",") {
		if departmentID := int64Value(item); departmentID > 0 {
			departments[departmentID] = true
		}
	}
	data.RoleMenuTree.Selected = grants
	data.RoleDepartmentTree.Selected = departments
}
