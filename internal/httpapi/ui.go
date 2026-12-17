// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：ui.go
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
	"time"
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
	if token := apihelper.BearerToken(r); token != "" {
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
		data.Projects = portalProjectCards(accessibleProjects(user, projects), apihelper.BearerToken(r))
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
	if !apihelper.ResourcePermissionAllowedForProject(user, resource, "read", data.ProjectID) {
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
