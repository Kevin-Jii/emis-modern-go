// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：ui.go
// 功能说明：负责管理页面的数据准备、表单处理、权限校验、状态提示和服务端组件渲染。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/a-h/templ"
	"go.uber.org/zap"

	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/model"
)

const authCookieName = "emis_access_token"

const loginSliderCompleteValue = "100"

// pageLogin 处理登录页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageLogin(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentUser(r); ok {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeComponent(w, http.StatusOK, views.LoginPage(""), r)
}

// pageLoginPost 处理登录页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageLoginPost(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeComponent(w, http.StatusBadRequest, views.LoginPage("请求参数格式错误"), r)
		return
	}
	if !loginSliderVerified(r.Form.Get("sliderVerification")) {
		writeComponent(w, http.StatusBadRequest, views.LoginPage("请先完成滑动验证"), r)
		return
	}
	user, token, err := s.authenticate(r.Context(), r.Form)
	if err != nil {
		writeComponent(w, http.StatusUnauthorized, views.LoginPage("工号或密码错误"), r)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    token.Value,
		Path:     "/",
		MaxAge:   int(time.Until(token.ExpiresAt).Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	_ = user
	redirect := r.URL.Query().Get("redirect")
	if redirect == "" || !strings.HasPrefix(redirect, "/") {
		redirect = "/dashboard"
	}
	http.Redirect(w, r, redirect, http.StatusSeeOther)
}

// loginSliderVerified 校验页面登录滑块是否提交了完整终点值；API 登录使用独立认证契约。
func loginSliderVerified(value string) bool {
	return strings.TrimSpace(value) == loginSliderCompleteValue
}

// pageLogout 吊销当前访问令牌、清除认证 Cookie，并重定向到登录页面。
func (s *Server) pageLogout(w http.ResponseWriter, r *http.Request) {
	if token := bearerToken(r); token != "" {
		_ = s.revokeAccessToken(r.Context(), token)
	}
	http.SetCookie(w, &http.Cookie{Name: authCookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// pageDashboard 处理工作台页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageDashboard(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		redirect := r.URL.RequestURI()
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(redirect), http.StatusSeeOther)
		return
	}
	data := views.PortalPageData{
		User:        user,
		UserInitial: userInitial(user),
		CurrentTime: time.Now().Format("2006年1月2日 15:04:05"),
	}
	projects, projectErr := s.store.ListBoundProjects(r.Context())
	if projectErr != nil {
		data.Error = "项目目录加载失败，请检查认证服务连接"
	} else {
		data.Projects = portalProjectCards(accessibleProjects(user, projects), bearerToken(r))
		data.ProjectPages = portalProjectPages(data.Projects)
	}
	groups, menuErr := s.portalMenuGroups(r.Context(), user)
	if menuErr != nil {
		if data.Error != "" {
			data.Error += "；平台菜单加载失败"
		} else {
			data.Error = "平台菜单加载失败，请稍后重试"
		}
	} else {
		data.MenuGroups = groups
	}
	writeComponent(w, http.StatusOK, views.DashboardPage(data), r)
}

// pagePortalMenus 处理门户菜单页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pagePortalMenus(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	groups, err := s.portalMenuGroups(r.Context(), user)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeComponent(w, http.StatusOK, views.PortalMenuGroups(groups), r)
}

// pageResource 处理资源页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageResource(w http.ResponseWriter, r *http.Request, resource string) {
	if resource == "project-applications" {
		s.pageProjectApplications(w, r)
		return
	}
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	projectID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("project_id")), 10, 64)
	data := s.resourcePageData(r.Context(), user, resource, projectID)
	if !resourcePermissionAllowedForProject(user, resource, "read", data.ProjectID) {
		http.Error(w, "没有访问该资源的权限", http.StatusForbidden)
		return
	}
	applyDictionaryTypeContext(&data, r)
	data.Query = strings.TrimSpace(r.URL.Query().Get("q"))
	s.loadResourceRows(r.Context(), &data)
	data.Rows = filterDictionaryTypeRows(data.Rows, data.DictionaryType)
	data.Rows = filterResourceRows(resource, data.Rows, data.Query)
	s.loadResourceForm(r, &data)
	writeComponent(w, http.StatusOK, views.ResourcePage(data), r)
}

// pageRegistration 处理登记页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageRegistration(w http.ResponseWriter, r *http.Request, resource string) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	projectID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("project_id")), 10, 64)
	data := s.registrationPageData(r.Context(), user, resource, projectID)
	if data.ProjectID == 0 || !data.Permissions.Read {
		http.Error(w, "没有访问该登记资源的权限", http.StatusForbidden)
		return
	}
	writeComponent(w, http.StatusOK, views.RegistrationPage(data), r)
}

type registrationPageDefinitionData struct {
	Title       string
	Description string
}

// registrationPageDefinition 执行登记页面定义，并保持调用方约定的输入、输出和错误边界。
func registrationPageDefinition(resource string) registrationPageDefinitionData {
	return map[string]registrationPageDefinitionData{
		model.RegistrationVaccination: {Title: "犬伤注射登记", Description: "查看犬伤门诊关联的疫苗、免疫球蛋白和抗血清注射记录。"},
		model.RegistrationDogInjury:   {Title: "犬伤门诊登记", Description: "登记伤人动物、暴露等级、伤口处置和后续注射安排。"},
		model.RegistrationGeneral:     {Title: "普通患者登记", Description: "记录普通急诊患者的基本信息、生命体征和患者去向。"},
		model.RegistrationFever:       {Title: "发热患者登记", Description: "记录发热预检症状、接触史、风险地区和分诊去向。"},
		model.RegistrationInfectious:  {Title: "传染病登记", Description: "记录传染病预检症状、暴露因素、分诊去向和核查人员。"},
	}[resource]
}

// registrationPageData 构建登记页面数据，并保持调用方约定的输入、输出和错误边界。
func (s *Server) registrationPageData(ctx context.Context, user model.User, resource string, selectedProjectID int64) views.RegistrationPageData {
	definition := registrationPageDefinition(resource)
	data := views.RegistrationPageData{
		User:        user,
		UserInitial: userInitial(user),
		Title:       definition.Title,
		Description: definition.Description,
		Resource:    resource,
	}
	projects, err := s.store.ListProjects(ctx)
	if err != nil {
		data.Error = "项目列表加载失败，请检查数据库连接"
		return data
	}
	for _, project := range accessibleProjects(user, projects) {
		permissions := registrationPermissionsForProject(user, project.ID, resource)
		if !permissions.Read {
			continue
		}
		data.Projects = append(data.Projects, views.RegistrationProjectOption{Project: project, Permissions: permissions})
		if project.ID == selectedProjectID {
			data.ProjectID = project.ID
			data.Permissions = permissions
		}
	}
	if data.ProjectID == 0 && len(data.Projects) > 0 {
		data.ProjectID = data.Projects[0].Project.ID
		data.Permissions = data.Projects[0].Permissions
	}
	groups, menuErr := s.portalMenuGroups(ctx, user)
	if menuErr != nil {
		data.Error = "平台菜单加载失败，请稍后重试"
	} else {
		data.MenuGroups = groups
		if registrationGroup, groupErr := s.registrationMenuGroup(ctx, user, data.ProjectID); groupErr == nil && len(registrationGroup.Items) > 0 {
			data.MenuGroups = append(data.MenuGroups, registrationGroup)
		}
	}
	return data
}

// registrationPermissionsForProject 执行登记权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func registrationPermissionsForProject(user model.User, projectID int64, resource string) views.ResourcePermissions {
	moduleCode, ok := registrationModules[resource]
	if !ok {
		return views.ResourcePermissions{}
	}
	return views.ResourcePermissions{
		Read:   authz.HasBusinessPermission(user, projectID, moduleCode, authz.PermQuery),
		Create: authz.HasBusinessPermission(user, projectID, moduleCode, authz.PermCreate),
		Update: authz.HasBusinessPermission(user, projectID, moduleCode, authz.PermUpdate),
		Delete: authz.HasBusinessPermission(user, projectID, moduleCode, authz.PermDelete),
	}
}

// registrationMenuGroup 执行登记菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Server) registrationMenuGroup(ctx context.Context, user model.User, projectID int64) (views.MenuGroup, error) {
	group := views.MenuGroup{Key: "registration", Name: "挂号表单"}
	if projectID <= 0 {
		return group, nil
	}
	menus, err := s.store.ListProjectMenus(ctx, projectID)
	if err != nil {
		return group, err
	}
	for _, menu := range menus {
		resource, ok := registrationResourceFromMenuPath(menu.Path)
		if !ok || menu.MenuType != "C" || menu.Visible != "0" || menu.Status != "0" {
			continue
		}
		if !authz.HasBusinessPermission(user, projectID, registrationModules[resource], authz.PermQuery) {
			continue
		}
		group.Items = append(group.Items, model.PortalMenu{
			ID:         menu.ID,
			GroupKey:   group.Key,
			GroupName:  group.Name,
			Name:       menu.Name,
			Path:       registrationPagePath(resource, projectID),
			Permission: menu.Permission,
			Icon:       menu.Icon,
			OrderNum:   menu.OrderNum,
		})
	}
	return group, nil
}

// pageProjectMenus 处理菜单页面请求，并组织渲染或表单操作所需的数据。
func (s *Server) pageProjectMenus(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	projectID, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("project_id")), 10, 64)
	data := s.projectMenusPageData(r.Context(), user, projectID)
	if !resourcePermissionAllowedForProject(user, "menus", "read", data.ProjectID) {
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
	if !resourcePermissionAllowedForProject(user, "menus", action, projectID) {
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
	if !resourcePermissionAllowedForProject(user, resource, action, projectID) {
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
	data.IsSuperAdmin = isSuperAdmin(user)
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
	filtered := make([]model.Menu, 0, len(menus))
	for _, menu := range menus {
		text := strings.ToLower(strings.Join([]string{menu.Name, menu.Path, menu.Component, menu.ModuleCode, menu.CustomAction, menu.Permission, menu.Icon}, " "))
		if strings.Contains(text, needle) {
			filtered = append(filtered, menu)
		}
	}
	return filtered
}

// projectMenuActionLabel 生成菜单操作标签，并保持调用方约定的输入、输出和错误边界。
func projectMenuActionLabel(action string) string {
	switch action {
	case "create":
		return "创建项目菜单"
	case "update":
		return "更新项目菜单"
	case "delete":
		return "删除项目菜单"
	default:
		return "维护项目菜单"
	}
}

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

// prepareRoleMutation 准备角色变更，并保持调用方约定的输入、输出和错误边界。
func (s *Server) prepareRoleMutation(ctx context.Context, user model.User, projectID int64, action string, roleID int64, values map[string]string) error {
	values["actorIsSuperAdmin"] = "0"
	if isSuperAdmin(user) {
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
		if !isSuperAdmin(user) {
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
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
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
	filtered := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		departmentID := int64Value(fmt.Sprint(row["dept_id"]))
		if departmentID > 0 && authz.CanAccessRow(user, projectID, departmentID, 0) {
			filtered = append(filtered, row)
		}
	}
	return filtered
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
	filtered := make([]model.Project, 0, len(projects))
	for _, project := range projects {
		if project.Enabled {
			filtered = append(filtered, project)
		}
	}
	return filtered
}

// resourceFormMode 执行资源表单，并保持调用方约定的输入、输出和错误边界。
func resourceFormMode(action string) string {
	if action == "create" {
		return "create"
	}
	return "edit"
}

// resourceActionLabel 生成资源操作标签，并保持调用方约定的输入、输出和错误边界。
func resourceActionLabel(action string) string {
	switch action {
	case "create":
		return "创建资源"
	case "update":
		return "更新资源"
	case "delete":
		return "删除资源"
	default:
		return "维护资源"
	}
}

// formValuesFromPayload 构建表单，并保持调用方约定的输入、输出和错误边界。
func formValuesFromPayload(values url.Values) map[string]string {
	result := make(map[string]string, len(values))
	for key := range values {
		result[key] = values.Get(key)
	}
	return result
}

// stringValuesToURLValues 执行地址，并保持调用方约定的输入、输出和错误边界。
func stringValuesToURLValues(values map[string]string) url.Values {
	result := make(url.Values, len(values))
	for key, value := range values {
		result.Set(key, value)
	}
	return result
}

// resourceFormDefaults 执行资源表单，并保持调用方约定的输入、输出和错误边界。
func resourceFormDefaults(fields []views.ResourceField) map[string]string {
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		if len(field.Options) > 0 {
			values[field.Key] = field.Options[0].Value
		}
	}
	return values
}

// resourceFormValues 执行资源表单，并保持调用方约定的输入、输出和错误边界。
func resourceFormValues(row map[string]any, fields []views.ResourceField) map[string]string {
	values := resourceFormDefaults(fields)
	for _, field := range fields {
		key := field.RowKey
		if key == "" {
			key = snakeCase(field.Key)
		}
		if value, exists := row[key]; exists {
			values[field.Key] = fmt.Sprint(value)
		}
	}
	return values
}

// filterResourceRows 构建筛选资源，并保持调用方约定的输入、输出和错误边界。
func filterResourceRows(resource string, rows []map[string]any, query string) []map[string]any {
	if strings.TrimSpace(query) == "" {
		return rows
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	if resource == "departments" {
		return filterDepartmentRows(rows, needle)
	}
	filtered := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if resourceRowMatches(row, needle) {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

// filterDepartmentRows 构建筛选部门，并保持调用方约定的输入、输出和错误边界。
func filterDepartmentRows(rows []map[string]any, needle string) []map[string]any {
	byID := make(map[int64]map[string]any, len(rows))
	selected := make(map[int64]bool, len(rows))
	for _, row := range rows {
		if id := int64Value(fmt.Sprint(row["dept_id"])); id > 0 {
			byID[id] = row
		}
	}
	for _, row := range rows {
		if !resourceRowMatches(row, needle) {
			continue
		}
		id := int64Value(fmt.Sprint(row["dept_id"]))
		for id > 0 && !selected[id] {
			selected[id] = true
			parent, exists := byID[id]
			if !exists {
				break
			}
			id = int64Value(fmt.Sprint(parent["parent_id"]))
		}
	}
	filtered := make([]map[string]any, 0, len(selected))
	for _, row := range rows {
		if selected[int64Value(fmt.Sprint(row["dept_id"]))] {
			filtered = append(filtered, row)
		}
	}
	return filtered
}

// resourceRowMatches 执行资源，并保持调用方约定的输入、输出和错误边界。
func resourceRowMatches(row map[string]any, needle string) bool {
	for key, value := range row {
		if strings.HasPrefix(key, "_") {
			continue
		}
		if strings.Contains(strings.ToLower(fmt.Sprint(value)), needle) {
			return true
		}
	}
	return false
}

// redirectWithNotice 在保留原查询参数的情况下追加 URL 编码后的页面提示信息。
func redirectWithNotice(path, notice string) string {
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + "notice=" + url.QueryEscape(notice)
}

// mutationSuccessMessage 执行变更消息，并保持调用方约定的输入、输出和错误边界。
func mutationSuccessMessage(action string) string {
	if action == "delete" {
		return "删除成功"
	}
	return "保存成功"
}

// mutationFailureMessage 执行变更消息，并保持调用方约定的输入、输出和错误边界。
func mutationFailureMessage(action string, err error) string {
	prefix := "保存失败："
	if action == "delete" {
		prefix = "删除失败："
	}
	return prefix + mutationFailureReason(err)
}

// mutationFailureReason 执行变更，并保持调用方约定的输入、输出和错误边界。
func mutationFailureReason(err error) string {
	if err == nil {
		return "未知错误"
	}
	raw := strings.TrimSpace(err.Error())
	lower := strings.ToLower(raw)
	translations := map[string]string{
		"record not found":                           "记录不存在或已被删除",
		"module code is required":                    "业务模块编码不能为空",
		"custom action is required for button menus": "按钮菜单必须填写自定义按钮编码",
		"project administrator roles can only be changed by the platform administrator": "项目管理员角色只能由平台超级管理员修改",
		"role cannot delegate to itself":                                                "上级角色不能选择当前角色",
		"role delegation cannot contain a cycle":                                        "角色委托关系不能形成循环",
		"role still has delegated child roles":                                          "当前角色仍有下级委托角色，请先调整下级角色",
		"valid until must be after valid from":                                          "失效时间必须晚于生效时间",
		"invalid data scope":                                                            "数据范围设置无效",
		"invalid time policy":                                                           "角色生效时间设置无效",
		"resource is read-only or unsupported":                                          "该资源不支持当前操作",
		"password is required":                                                          "密码不能为空",
		"project is required":                                                           "必须选择所属项目",
		"project, drug code and drug name are required":                                 "必须选择项目并填写药品编码和药品名称",
	}
	if translated, exists := translations[lower]; exists {
		return translated
	}
	if strings.Contains(lower, "duplicate entry") || strings.Contains(lower, "error 1062") {
		return "存在重复数据，请检查名称、账号、工号或唯一编码"
	}
	if strings.Contains(lower, "foreign key constraint") || strings.Contains(lower, "error 1451") || strings.Contains(lower, "error 1452") {
		return "关联数据不存在，或当前记录仍被其他数据引用"
	}
	if strings.Contains(lower, "data too long") {
		return "输入内容超过允许长度"
	}
	if strings.Contains(lower, "cannot be null") {
		return "必填内容不能为空"
	}
	if strings.Contains(lower, "sql:") || strings.Contains(lower, "driver:") || strings.Contains(lower, "connection") || strings.HasPrefix(lower, "error ") {
		return "数据不符合约束或服务暂时不可用"
	}
	return raw
}

// snakeCase 把驼峰字段名转换为小写下划线形式，供表单字段与数据库列名统一匹配。
func snakeCase(value string) string {
	var result strings.Builder
	for _, char := range value {
		if char >= 'A' && char <= 'Z' {
			result.WriteByte('_')
			result.WriteByte(byte(char + ('a' - 'A')))
		} else {
			result.WriteRune(char)
		}
	}
	return strings.TrimPrefix(result.String(), "_")
}

// apiPortalMenus 处理门户菜单接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiPortalMenus(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, http.StatusUnauthorized, "登录已失效")
		return
	}
	if r.Method != http.MethodGet {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	groups, err := s.portalMenuGroups(r.Context(), user)
	if err != nil {
		s.writeMessage(w, http.StatusInternalServerError, "查询平台菜单失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": groups})
}

// portalMenuGroups 执行门户菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Server) portalMenuGroups(ctx context.Context, user model.User) ([]views.MenuGroup, error) {
	menus, err := s.store.PlatformMenus(ctx)
	if err != nil {
		return nil, err
	}
	groups := make([]views.MenuGroup, 0)
	groupIndex := make(map[string]int)
	for _, menu := range menus {
		if !portalMenuAllowedForUser(user, menu) {
			continue
		}
		index, exists := groupIndex[menu.GroupKey]
		if !exists {
			index = len(groups)
			groupIndex[menu.GroupKey] = index
			groups = append(groups, views.MenuGroup{Key: menu.GroupKey, Name: menu.GroupName})
		}
		groups[index].Items = append(groups[index].Items, menu)
	}
	return groups, nil
}

// portalMenuAllowedForUser 执行门户菜单用户，并保持调用方约定的输入、输出和错误边界。
func portalMenuAllowedForUser(user model.User, menu model.PortalMenu) bool {
	if menu.Path == "/campuses" {
		return isSuperAdmin(user)
	}
	if menu.Permission == "" {
		return true
	}
	return portalMenuAllowed(user, menu.Permission)
}

// portalMenuAllowed 执行门户菜单，并保持调用方约定的输入、输出和错误边界。
func portalMenuAllowed(user model.User, permission string) bool {
	parts := strings.Split(permission, ":")
	if len(parts) != 3 {
		return false
	}
	allowed, err := authz.AuthorizeInAnyProject(user, parts[0]+":"+parts[1], parts[2])
	return err == nil && allowed
}

// portalProjectCards 执行门户就诊卡，并保持调用方约定的输入、输出和错误边界。
func portalProjectCards(projects []model.Project, token string) []views.ProjectCard {
	cards := make([]views.ProjectCard, 0, len(projects))
	icons := []string{"activity", "stethoscope", "shield-check", "building-2", "layout-grid", "database"}
	accents := []string{"#38d9e8", "#a78bfa", "#f1b866", "#63e6a3", "#f08baa", "#72a7ff"}
	for index, project := range projects {
		entry := "#"
		if parsed, err := url.Parse(project.BaseURL); err == nil && parsed.Scheme != "" && parsed.Host != "" {
			query := parsed.Query()
			query.Set("access_token", token)
			query.Set("project_id", strconv.FormatInt(project.ID, 10))
			query.Set("systemid", project.SystemID)
			query.Set("source", "emis-auth")
			parsed.RawQuery = query.Encode()
			entry = parsed.String()
		}
		cards = append(cards, views.ProjectCard{Name: project.Name, SystemID: project.SystemID, EntryURL: entry, Icon: icons[index%len(icons)], Accent: accents[index%len(accents)]})
	}
	return cards
}

// portalProjectPages 计算门户页面，并保持调用方约定的输入、输出和错误边界。
func portalProjectPages(projects []views.ProjectCard) []views.ProjectPage {
	accents := []string{"#38d9e8", "#a78bfa", "#f1b866", "#63e6a3", "#f08baa", "#72a7ff", "#50c7a8", "#e58a5c"}
	const pageSize = 8
	pageCount := (len(projects) + pageSize - 1) / pageSize
	if pageCount == 0 {
		pageCount = 1
	}
	pages := make([]views.ProjectPage, 0, pageCount)
	for pageIndex := 0; pageIndex < pageCount; pageIndex++ {
		slots := make([]views.ProjectCard, pageSize)
		for slotIndex := range slots {
			slots[slotIndex] = views.ProjectCard{Placeholder: true, Accent: accents[slotIndex]}
		}
		start := pageIndex * pageSize
		end := start + pageSize
		if end > len(projects) {
			end = len(projects)
		}
		pageProjects := projects[start:end]
		// 关键逻辑：严格维持项目隔离和用户数据权限。
		priority := []int{1, 6, 5, 2, 0, 7, 4, 3}
		for index, project := range pageProjects {
			slotIndex := priority[index]
			project.Accent = accents[slotIndex]
			slots[slotIndex] = project
		}
		pages = append(pages, views.ProjectPage{Rows: [][]views.ProjectCard{slots[:4], slots[4:]}})
	}
	return pages
}

// userInitial 执行用户，并保持调用方约定的输入、输出和错误边界。
func userInitial(user model.User) string {
	name := strings.TrimSpace(user.RealName)
	if name == "" {
		name = strings.TrimSpace(user.Username)
	}
	if name == "" {
		return "管"
	}
	return string([]rune(name)[0])
}

// uiResourcePath 生成资源，并保持调用方约定的输入、输出和错误边界。
func uiResourcePath(path string) string {
	return map[string]string{
		"/campuses": "campuses", "/projects": "projects", "/users": "users", "/roles": "roles", "/departments": "departments",
		"/project-applications": "project-applications",
		"/dictionaries":         "dictionaries", "/dictionary-items": "dictionary-items", "/medications": "medications", "/files": "files", "/configs": "configs", "/logs": "logs",
	}[path]
}

// registrationPageResource 执行登记页面资源，并保持调用方约定的输入、输出和错误边界。
func registrationPageResource(path string) string {
	return map[string]string{
		"/registration/dog-injection":     model.RegistrationVaccination,
		"/registration/dog-outpatient":    model.RegistrationDogInjury,
		"/registration/general-patients":  model.RegistrationGeneral,
		"/registration/triage-fever":      model.RegistrationFever,
		"/registration/triage-infectious": model.RegistrationInfectious,
	}[path]
}

// isRegistrationPagePath 判断是否为登记页面，并保持调用方约定的输入、输出和错误边界。
func isRegistrationPagePath(path string) bool {
	return registrationPageResource(path) != ""
}

// registrationResourceFromMenuPath 生成登记资源菜单，并保持调用方约定的输入、输出和错误边界。
func registrationResourceFromMenuPath(path string) (string, bool) {
	resource := map[string]string{
		"registration/dog-injection":     model.RegistrationVaccination,
		"registration/dog-outpatient":    model.RegistrationDogInjury,
		"registration/general-patients":  model.RegistrationGeneral,
		"registration/triage-fever":      model.RegistrationFever,
		"registration/triage-infectious": model.RegistrationInfectious,
	}[strings.Trim(path, "/")]
	return resource, resource != ""
}

// registrationPagePath 生成登记页面，并保持调用方约定的输入、输出和错误边界。
func registrationPagePath(resource string, projectID int64) string {
	pagePath := map[string]string{
		model.RegistrationVaccination: "/registration/dog-injection",
		model.RegistrationDogInjury:   "/registration/dog-outpatient",
		model.RegistrationGeneral:     "/registration/general-patients",
		model.RegistrationFever:       "/registration/triage-fever",
		model.RegistrationInfectious:  "/registration/triage-infectious",
	}[resource]
	if projectID > 0 {
		return pagePath + "?project_id=" + strconv.FormatInt(projectID, 10)
	}
	return pagePath
}

// uiProjectMenuActionPath 生成菜单操作，并保持调用方约定的输入、输出和错误边界。
func uiProjectMenuActionPath(path string) (int64, int64, string, bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 3 && parts[0] == "project-menus" && parts[2] == "create" {
		projectID, err := strconv.ParseInt(parts[1], 10, 64)
		return projectID, 0, "create", err == nil && projectID > 0
	}
	if len(parts) != 4 || parts[0] != "project-menus" || (parts[3] != "update" && parts[3] != "delete") {
		return 0, 0, "", false
	}
	projectID, projectErr := strconv.ParseInt(parts[1], 10, 64)
	menuID, menuErr := strconv.ParseInt(parts[2], 10, 64)
	if projectErr != nil || menuErr != nil || projectID <= 0 || menuID <= 0 {
		return 0, 0, "", false
	}
	return projectID, menuID, parts[3], true
}

// uiResourceGroupKey 生成资源，并保持调用方约定的输入、输出和错误边界。
func uiResourceGroupKey(resource string) string {
	switch resource {
	case "campuses", "projects", "project-menus", "project-applications":
		return "assets"
	case "users", "roles", "departments":
		return "governance"
	case "dictionaries", "dictionary-items", "medications", "files", "configs", "logs":
		return "settings"
	default:
		return ""
	}
}

// filterMenuGroups 执行筛选菜单，并保持调用方约定的输入、输出和错误边界。
func filterMenuGroups(groups []views.MenuGroup, groupKey string) []views.MenuGroup {
	if groupKey == "" {
		return groups
	}
	filtered := make([]views.MenuGroup, 0, 1)
	for _, group := range groups {
		if group.Key == groupKey {
			filtered = append(filtered, group)
		}
	}
	return filtered
}

// uiResourceActionPath 生成资源操作，并保持调用方约定的输入、输出和错误边界。
func uiResourceActionPath(path string) (string, string, int64, bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 2 && parts[1] == "create" {
		resource := uiResourcePath("/" + parts[0])
		return resource, "create", 0, resource != ""
	}
	if len(parts) != 3 || (parts[2] != "update" && parts[2] != "delete") {
		return "", "", 0, false
	}
	resource := uiResourcePath("/" + parts[0])
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if resource == "" || err != nil || id <= 0 {
		return "", "", 0, false
	}
	return resource, parts[2], id, true
}

type uiResourceDefinitionData struct {
	Title       string
	Description string
	Columns     []views.ResourceColumn
	Fields      []views.ResourceField
}

// uiResourceDefinition 执行资源定义，并保持调用方约定的输入、输出和错误边界。
func uiResourceDefinition(resource string) uiResourceDefinitionData {
	statusOptions := []views.ResourceOption{{Value: "0", Label: "正常"}, {Value: "1", Label: "停用"}}
	configTypeOptions := []views.ResourceOption{{Value: "Y", Label: "内置"}, {Value: "N", Label: "业务"}}
	return map[string]uiResourceDefinitionData{
		"campuses": {
			Title: "院区配置", Description: "仅超级管理员可维护院区并绑定项目；8 位纯数字院区编码由后端随机生成且不可修改。未绑定院区的项目不会显示在工作台。",
			Columns: []views.ResourceColumn{{Key: "campus_id", Label: "院区 ID"}, {Key: "code", Label: "院区编码", Type: "code"}, {Key: "name", Label: "院区名称"}, {Key: "project_count", Label: "绑定项目"}, {Key: "project_names", Label: "项目名称"}, {Key: "enabled", Label: "状态", Type: "status"}},
			Fields:  []views.ResourceField{{Key: "name", Label: "院区名称", Required: true}, {Key: "description", Label: "院区说明", Type: "textarea", Rows: 3}, {Key: "projectIds", RowKey: "project_ids", Label: "绑定项目", Type: "project-multi-select"}, {Key: "enabled", Label: "状态", Type: "select", Options: []views.ResourceOption{{Value: "true", Label: "启用"}, {Value: "false", Label: "停用"}}}},
		},
		"projects": {
			Title: "项目管理", Description: "维护可接入认证平台的业务项目；项目编码与系统标识由后端自动生成。项目需绑定院区后才会显示在工作台。",
			Columns: []views.ResourceColumn{{Key: "project_id", Label: "项目 ID"}, {Key: "code", Label: "项目编码", Type: "code"}, {Key: "name", Label: "项目名称"}, {Key: "system_id", Label: "系统标识", Type: "code"}, {Key: "base_url", Label: "访问地址"}, {Key: "enabled", Label: "状态", Type: "status"}},
			Fields:  []views.ResourceField{{Key: "name", Label: "项目名称", Required: true}, {Key: "description", Label: "项目说明", Type: "textarea", Rows: 3}, {Key: "baseUrl", RowKey: "base_url", Label: "访问地址", Type: "url", Required: true, Placeholder: "https://..."}, {Key: "enabled", Label: "状态", Type: "select", Options: []views.ResourceOption{{Value: "true", Label: "启用"}, {Value: "false", Label: "停用"}}}},
		},
		"users": {
			Title: "用户与工号", Description: "以工号作为登录标识，维护用户的组织归属和项目角色。",
			Columns: []views.ResourceColumn{{Key: "employee_no", Label: "工号", Type: "code"}, {Key: "real_name", Label: "姓名"}, {Key: "dept_name", Label: "部门"}, {Key: "status", Label: "状态", Type: "status"}},
			Fields: []views.ResourceField{
				{Key: "employeeNo", RowKey: "employee_no", Label: "工号", Required: true},
				{Key: "password", Label: "密码", Type: "password", CreateRequired: true},
				{Key: "realName", RowKey: "real_name", Label: "姓名", Required: true},
				{Key: "deptId", RowKey: "dept_id", Label: "部门", Type: "user-department-tree", Required: true},
				{Key: "roleIds", RowKey: "role_ids", Label: "角色", Type: "role-multi-select", Required: true},
				{Key: "phonenumber", Label: "手机号", Type: "tel"},
				{Key: "email", Label: "邮箱", Type: "email"},
				{Key: "status", Label: "状态", Type: "select", Options: statusOptions},
			},
		},
		"roles": {
			Title: "角色权限", Description: "按项目维护角色委托链、菜单权限、行级数据范围和生效时间。",
			Columns: []views.ResourceColumn{{Key: "role_name", Label: "角色名称"}, {Key: "role_key", Label: "角色编码", Type: "code"}, {Key: "role_level", Label: "层级"}, {Key: "data_scope", Label: "数据范围", Type: "code"}, {Key: "menu_count", Label: "菜单"}, {Key: "department_count", Label: "部门"}, {Key: "valid_until", Label: "有效期至"}, {Key: "status", Label: "状态", Type: "status"}},
			Fields:  []views.ResourceField{{Key: "roleName", RowKey: "role_name"}, {Key: "roleKey", RowKey: "role_key"}, {Key: "isAdmin", RowKey: "is_admin"}, {Key: "parentRoleId", RowKey: "parent_role_id"}, {Key: "canDelegate", RowKey: "can_delegate"}, {Key: "dataScope", RowKey: "data_scope", Options: []views.ResourceOption{{Value: "DEPARTMENT", Label: "所选部门"}}}, {Key: "validFrom", RowKey: "valid_from"}, {Key: "validUntil", RowKey: "valid_until"}, {Key: "status", Options: statusOptions}, {Key: "remark"}},
		},
		"departments": {
			Title: "部门管理", Description: "按项目维护最多三级的部门结构，上级部门通过部门树选择。",
			Columns: []views.ResourceColumn{{Key: "dept_name", Label: "部门名称"}, {Key: "parent_name", Label: "上级部门"}, {Key: "order_num", Label: "排序"}, {Key: "status", Label: "状态", Type: "status"}},
			Fields:  []views.ResourceField{{Key: "deptName", RowKey: "dept_name", Label: "部门名称", Required: true}, {Key: "parentId", RowKey: "parent_id", Label: "上级部门", Type: "department-tree-select"}, {Key: "orderNum", RowKey: "order_num", Label: "排序", Type: "number"}, {Key: "status", Label: "状态", Type: "select", Options: statusOptions}},
		},
		"dictionaries": {
			Title: "数据字典", Description: "维护跨项目复用的数据字典类型。",
			Columns: []views.ResourceColumn{{Key: "dict_name", Label: "字典名称"}, {Key: "dict_type", Label: "字典类型", Type: "code"}, {Key: "status", Label: "状态", Type: "status"}, {Key: "remark", Label: "说明"}},
			Fields:  []views.ResourceField{{Key: "dictName", RowKey: "dict_name", Label: "字典名称", Required: true}, {Key: "dictType", RowKey: "dict_type", Label: "字典类型", Required: true}, {Key: "status", Label: "状态", Type: "select", Options: statusOptions}, {Key: "remark", Label: "说明", Type: "textarea"}},
		},
		"dictionary-items": {
			Title: "字典数据", Description: "维护字典类型下的具体选项和值。",
			Columns: []views.ResourceColumn{{Key: "dict_code", Label: "编码"}, {Key: "dict_label", Label: "标签"}, {Key: "dict_value", Label: "值", Type: "code"}, {Key: "dict_type", Label: "字典类型", Type: "code"}, {Key: "status", Label: "状态", Type: "status"}},
			Fields:  []views.ResourceField{{Key: "dictSort", RowKey: "dict_sort", Label: "排序", Type: "number"}, {Key: "dictLabel", RowKey: "dict_label", Label: "标签", Required: true}, {Key: "dictValue", RowKey: "dict_value", Label: "值", Required: true}, {Key: "dictType", RowKey: "dict_type", Label: "字典类型", Required: true}, {Key: "status", Label: "状态", Type: "select", Options: statusOptions}, {Key: "remark", Label: "说明", Type: "textarea"}},
		},
		"medications": {
			Title: "药品管理", Description: "按项目维护药品编码、通用名、规格剂型和生产厂家等药品主数据。",
			Columns: []views.ResourceColumn{{Key: "drug_code", Label: "药品编码", Type: "code"}, {Key: "drug_name", Label: "药品名称"}, {Key: "generic_name", Label: "通用名"}, {Key: "specification", Label: "规格"}, {Key: "dosage_form", Label: "剂型"}, {Key: "unit", Label: "单位"}, {Key: "manufacturer", Label: "生产厂家"}, {Key: "status", Label: "状态", Type: "status"}},
			Fields: []views.ResourceField{
				{Key: "drugCode", RowKey: "drug_code", Label: "药品编码", Required: true, Placeholder: "请输入院内药品编码"},
				{Key: "drugName", RowKey: "drug_name", Label: "药品名称", Required: true},
				{Key: "genericName", RowKey: "generic_name", Label: "通用名"},
				{Key: "pinyinCode", RowKey: "pinyin_code", Label: "拼音码"},
				{Key: "specification", Label: "规格"},
				{Key: "dosageForm", RowKey: "dosage_form", Label: "剂型"},
				{Key: "unit", Label: "单位"},
				{Key: "manufacturer", Label: "生产厂家"},
				{Key: "approvalNumber", RowKey: "approval_number", Label: "批准文号"},
				{Key: "category", Label: "药品类别"},
				{Key: "status", Label: "状态", Type: "select", Options: statusOptions},
				{Key: "remark", Label: "备注", Type: "textarea", Rows: 3},
			},
		},
		"files": {
			Title: "文件管理", Description: "管理文件对象元数据和访问地址。",
			Columns: []views.ResourceColumn{{Key: "original_name", Label: "文件名称"}, {Key: "content_type", Label: "类型"}, {Key: "size_bytes", Label: "大小"}, {Key: "create_time", Label: "上传时间"}},
			Fields:  []views.ResourceField{{Key: "originalName", RowKey: "original_name", Label: "文件名称", Required: true}, {Key: "objectKey", RowKey: "object_key", Label: "对象键", Required: true}, {Key: "url", Label: "访问地址", Type: "url", Required: true}, {Key: "contentType", RowKey: "content_type", Label: "内容类型"}, {Key: "sizeBytes", RowKey: "size_bytes", Label: "文件大小", Type: "number"}},
		},
		"configs": {
			Title: "配置管理", Description: "维护平台运行参数和配置项。",
			Columns: []views.ResourceColumn{{Key: "config_name", Label: "配置名称"}, {Key: "config_key", Label: "参数键", Type: "code"}, {Key: "config_value", Label: "参数值"}, {Key: "config_type", Label: "类型"}},
			Fields:  []views.ResourceField{{Key: "configName", RowKey: "config_name", Label: "配置名称", Required: true}, {Key: "configKey", RowKey: "config_key", Label: "参数键", Required: true}, {Key: "configValue", RowKey: "config_value", Label: "参数值", Type: "textarea"}, {Key: "configType", RowKey: "config_type", Label: "类型", Type: "select", Options: configTypeOptions}, {Key: "remark", Label: "说明", Type: "textarea"}},
		},
		"logs": {
			Title: "系统日志", Description: "审查身份和系统操作留下的审计记录。",
			Columns: []views.ResourceColumn{{Key: "username", Label: "操作人"}, {Key: "module", Label: "模块"}, {Key: "action", Label: "动作"}, {Key: "path", Label: "请求路径"}, {Key: "create_time", Label: "时间"}},
		},
	}[resource]
}

// writeComponent 写入组件，并保持调用方约定的输入、输出和错误边界。
func writeComponent(w http.ResponseWriter, status int, component templ.Component, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := component.Render(r.Context(), w); err != nil {
		logging.Logger(r.Context()).Error("render page", zap.Error(err), zap.Int("status", status))
	}
}
