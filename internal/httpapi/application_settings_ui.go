// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、权限边界与管理页面数据装配。
//
// 文件名称：application_settings_ui.go
// 功能说明：为身份平台提供项目级应用中心配置入口。
package httpapi

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

// pageProjectApplications 渲染指定项目的工作台应用与菜单配置页面。
func (s *Server) pageProjectApplications(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		http.Redirect(w, r, "/login?redirect="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return
	}
	projectID, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("project_id")), 10, 64)
	if err != nil || projectID <= 0 {
		http.Redirect(w, r, "/projects?error="+url.QueryEscape("请选择要配置的项目"), http.StatusSeeOther)
		return
	}

	projects, err := s.store.ListProjects(r.Context())
	if err != nil {
		http.Error(w, "项目列表加载失败，请检查数据库连接", http.StatusInternalServerError)
		return
	}
	var selected model.Project
	for _, project := range projects {
		if project.ID == projectID {
			selected = project
			break
		}
	}
	if selected.ID == 0 {
		http.Error(w, "项目不存在", http.StatusNotFound)
		return
	}
	if !userCanReadApplicationCenterConfiguration(user, projectID) {
		http.Error(w, "没有访问该项目应用设置的权限", http.StatusForbidden)
		return
	}
	platformManager := platformCanConfigureProjectApplications(user)

	data := views.ApplicationSettingsPageData{
		User:        user,
		UserInitial: userInitial(user),
		Project:     selected,
		Permissions: views.ResourcePermissions{
			Read:   true,
			Create: platformManager || authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, authz.PermCreate),
			Update: platformManager || authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, authz.PermUpdate),
			Delete: platformManager || authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, authz.PermDelete),
		},
	}
	groups, menuErr := s.portalMenuGroups(r.Context(), user)
	if menuErr != nil {
		data.Error = "平台菜单加载失败，请稍后重试"
	} else {
		data.MenuGroups = filterMenuGroups(groups, "assets")
	}
	writeComponent(w, http.StatusOK, views.ApplicationSettingsPage(data), r)
}
