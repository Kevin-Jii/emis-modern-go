// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：auth_api.go
// 功能说明：装配 HTTP 服务依赖，并处理认证、兼容接口、请求解析、权限过滤和统一响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"emis-unified-go/docs"
	"emis-unified-go/internal/apihelper"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// openAPIDocument 打开文档，并保持调用方约定的输入、输出和错误边界。
func (s *Server) openAPIDocument(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
		return
	}
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method == http.MethodGet {
		_, _ = w.Write(docs.OpenAPI)
	}
}

// apiLogin 处理登录接口请求，与页面登录共用滑动验证校验，通过后才校验账号密码并签发令牌。
func (s *Server) apiLogin(w http.ResponseWriter, r *http.Request) {
	payload, err := parsePayload(r)
	if err != nil {
		s.writeMessage(w, 400, "请求参数格式错误")
		return
	}
	if !loginSliderVerified(payload.Get("sliderVerification")) {
		s.writeMessage(w, http.StatusBadRequest, "请先完成滑动验证")
		return
	}
	user, token, err := s.authenticate(r.Context(), payload)
	if err != nil {
		s.writeMessage(w, 401, "账号、工号或密码错误")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"accessToken": token.Value, "tokenType": "Bearer", "expiresIn": int(time.Until(token.ExpiresAt).Seconds()), "user": publicUser(user),
	}})
}

// apiMe 返回当前登录用户的公开资料、角色、系统权限和项目权限信息。
func (s *Server) apiMe(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录已失效")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": publicUser(user)})
}

// apiLogout 吊销当前访问令牌并返回统一退出响应。
func (s *Server) apiLogout(w http.ResponseWriter, r *http.Request) {
	if token := apihelper.BearerToken(r); token != "" {
		_ = s.revokeAccessToken(r.Context(), token)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success"})
}

// apiProjects 查询项目目录：默认返回全部项目，GET 带 bound=1 时只返回绑定到启用院区的项目；两种口径共用同一套权限过滤。
func (s *Server) apiProjects(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录已失效")
		return
	}
	if r.Method != http.MethodGet && !s.requirePermission(w, r, user, "projects", apihelper.ActionForMethod(r.Method)) {
		return
	}
	if r.Method == http.MethodPost {
		payload, err := parsePayload(r)
		if err != nil {
			s.writeMessage(w, 400, "请求参数格式错误")
			return
		}
		project, err := s.store.CreateProject(r.Context(), projectFromPayload(payload))
		if err != nil {
			s.writeMessage(w, 500, "创建项目失败")
			return
		}
		s.ensureProjectKnowledgeDictionaries(r.Context(), project.ID)
		s.audit(r, user, "projects", "create", "创建项目")
		s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "success", "data": project})
		return
	}
	if r.Method != http.MethodGet {
		s.writeMessage(w, 405, "请求方法不允许")
		return
	}
	bound := boundProjectsRequested(r)
	var allowedCampuses []int64
	currentCampusID := int64(0)
	if bound {
		var campusErr error
		allowedCampuses, currentCampusID, campusErr = boundCampusScope(user, requestedCampusID(r))
		if campusErr != nil {
			s.writeCampusError(w, campusErr)
			return
		}
	} else {
		// 非 bound 口径不收窄，但当前院区仍解析并校验归属。
		var campusErr error
		currentCampusID, campusErr = resolveCurrentCampus(user, requestedCampusID(r))
		if campusErr != nil {
			s.writeCampusError(w, campusErr)
			return
		}
	}
	listProjects := s.store.ListProjects
	if bound {
		listProjects = s.store.ListBoundProjects
	}
	projects, err := listProjects(r.Context())
	if err != nil {
		s.writeMessage(w, 500, "查询项目失败")
		return
	}
	if bound && len(allowedCampuses) > 0 {
		bindings, bindingsErr := s.store.ProjectCampusBindings(r.Context())
		if bindingsErr != nil {
			s.writeMessage(w, 500, "查询项目院区绑定失败")
			return
		}
		projects = filterProjectsByCampuses(projects, bindings, allowedCampuses)
	}
	if !apihelper.ResourcePermissionAllowedForProject(user, "projects", "read", 0) {
		projects = accessibleProjects(user, projects)
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": projects, "campusId": currentCampusID, "campuses": s.campusesForUser(r.Context(), user)})
}

// boundProjectsRequested 判断项目列表请求是否要求已绑定口径，仅 bound=1 生效，其余取值保持默认全部项目。
func boundProjectsRequested(r *http.Request) bool {
	return strings.TrimSpace(r.URL.Query().Get("bound")) == "1"
}

// apiProjectDetail 处理详情接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectDetail(w http.ResponseWriter, r *http.Request) {
	user, ok := s.currentUser(r)
	if !ok {
		s.writeMessage(w, 401, "登录已失效")
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/projects/"), "/"), "/")
	if len(parts) == 2 && parts[1] == "session" {
		if r.Method != http.MethodGet {
			s.writeMessage(w, http.StatusMethodNotAllowed, "请求方法不允许")
			return
		}
		projectID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil || projectID <= 0 {
			s.writeMessage(w, 400, "项目 ID 无效")
			return
		}
		currentCampusID, campusErr := resolveCurrentCampus(user, requestedCampusID(r))
		if campusErr != nil {
			s.writeCampusError(w, campusErr)
			return
		}
		project, err := s.store.BoundProjectByID(r.Context(), projectID)
		if err != nil {
			s.writeMessage(w, 404, "项目未绑定到启用院区")
			return
		}
		if !apihelper.UserCanAccessProject(user, projectID) {
			s.writeMessage(w, http.StatusForbidden, "没有该项目的访问权限")
			return
		}
		if scopeErr := s.checkProjectCampusScope(r.Context(), projectID, currentCampusID); scopeErr != nil {
			if errors.Is(scopeErr, errProjectNotCampus) {
				s.writeMessage(w, http.StatusForbidden, scopeErr.Error())
			} else {
				s.writeMessage(w, 500, "查询项目院区绑定失败")
			}
			return
		}
		menus, err := s.store.ProjectMenus(r.Context(), projectID)
		if err != nil {
			s.writeMessage(w, 500, "查询项目权限失败")
			return
		}
		// 二期：当前院区下只生效本院区+通用角色，菜单授权随之收窄；
		// 无当前院区/无归属且未声明不收窄（scopedUserForCampus 口径）。
		scopedUser := scopedUserForCampus(user, projectID, currentCampusID, requestedCampusID(r))
		menus = filterMenusByCampus(scopedUser, authorizedProjectMenus(scopedUser, projectID, menus), currentCampusID)
		permissions := scopedUser.ProjectPermissions[projectID]
		if campusNarrowingApplies(user, currentCampusID, requestedCampusID(r)) {
			// 收窄后业务权限码按生效角色菜单授权重算，避免其他院区角色
			// 的业务码残留在 permissions 中。
			permissions = append(append([]string(nil), permissions...), projectPermissionCodes(scopedUser, projectID, menus)...)
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
			"project": project, "user": publicUser(scopedUser), "roles": scopedUser.ProjectRoles[projectID], "menus": menus,
			"routes": buildRuoYiRoutes(menus), "buttonPermissions": projectPermissionCodes(scopedUser, projectID, menus),
			"permissions": permissions, "dataScopes": scopedUser.ProjectDataScopes[projectID],
			"campusId": currentCampusID, "campuses": s.campusesForUser(r.Context(), user),
		}})
		return
	}
	if len(parts) >= 2 && parts[1] == "menus" {
		projectID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			s.writeMessage(w, 400, "项目 ID 无效")
			return
		}
		if !s.requirePermissionForProject(w, r, user, "menus", apihelper.ActionForMethod(r.Method), projectID) {
			return
		}
		if len(parts) == 3 && parts[2] == "options" && r.Method == http.MethodGet {
			menus, err := s.store.ListProjectMenus(r.Context(), projectID)
			if err != nil {
				s.writeMessage(w, 500, "查询项目菜单管理选项失败")
				return
			}
			s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": projectMenuOptionsContract(user, projectID, menus)})
			return
		}
		if len(parts) == 2 && r.Method == http.MethodGet {
			menus, err := s.store.ProjectMenus(r.Context(), projectID)
			if err != nil {
				s.writeMessage(w, 500, "查询项目菜单失败")
				return
			}
			s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": menus})
			return
		}
		if len(parts) == 2 && r.Method == http.MethodPost {
			payload, parseErr := parsePayload(r)
			if parseErr != nil {
				s.writeMessage(w, 400, "请求参数格式错误")
				return
			}
			menu := menuFromPayload(payload)
			menu.ProjectID = projectID
			created, createErr := s.store.CreateMenu(r.Context(), menu)
			if createErr != nil {
				s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "创建菜单失败", "detail": createErr.Error()})
				return
			}
			s.audit(r, user, "menus", "create", "创建项目菜单")
			s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "创建成功", "data": created})
			return
		}
		if len(parts) == 3 {
			menuID, parseErr := strconv.ParseInt(parts[2], 10, 64)
			if parseErr != nil || menuID <= 0 {
				s.writeMessage(w, 400, "菜单 ID 无效")
				return
			}
			switch r.Method {
			case http.MethodPut:
				payload, parseErr := parsePayload(r)
				if parseErr != nil {
					s.writeMessage(w, 400, "请求参数格式错误")
					return
				}
				menu := menuFromPayload(payload)
				menu.ID, menu.ProjectID = menuID, projectID
				if err := s.store.UpdateMenu(r.Context(), menu); err != nil {
					s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "更新菜单失败", "detail": err.Error()})
					return
				}
				s.audit(r, user, "menus", "update", fmt.Sprintf("更新项目菜单 %d", menuID))
				s.writeMessage(w, 200, "更新成功")
			case http.MethodDelete:
				if err := s.store.DeleteMenu(r.Context(), projectID, menuID); err != nil {
					s.writeJSON(w, http.StatusBadRequest, map[string]any{"code": 400, "message": "删除菜单失败", "detail": err.Error()})
					return
				}
				s.audit(r, user, "menus", "delete", fmt.Sprintf("删除项目菜单 %d", menuID))
				s.writeMessage(w, 200, "删除成功")
			default:
				s.writeMessage(w, 405, "请求方法不允许")
			}
			return
		}
	}
	if len(parts) == 1 {
		if !s.requirePermission(w, r, user, "projects", apihelper.ActionForMethod(r.Method)) {
			return
		}
		projectID, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			s.writeMessage(w, 400, "项目 ID 无效")
			return
		}
		switch r.Method {
		case http.MethodPut:
			payload, parseErr := parsePayload(r)
			if parseErr != nil {
				s.writeMessage(w, 400, "请求参数格式错误")
				return
			}
			project := projectFromPayload(payload)
			project.ID = projectID
			if err := s.store.UpdateProject(r.Context(), project); err != nil {
				s.writeMessage(w, 500, "更新项目失败")
				return
			}
			s.audit(r, user, "projects", "update", fmt.Sprintf("更新项目 %d", projectID))
			s.writeMessage(w, 200, "项目更新成功")
			return
		case http.MethodDelete:
			if err := s.store.DeleteProject(r.Context(), projectID); err != nil {
				s.writeMessage(w, 500, "删除项目失败")
				return
			}
			s.audit(r, user, "projects", "delete", fmt.Sprintf("删除项目 %d", projectID))
			s.writeMessage(w, 200, "项目删除成功")
			return
		}
	}
	s.writeMessage(w, 501, "项目维护接口暂不支持该请求")
}
