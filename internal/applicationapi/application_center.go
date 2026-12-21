// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：application_center.go
// 功能说明：负责应用中心相关的路由注册、请求校验、权限检查和响应输出。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package applicationapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/applicationstore"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
)

var applicationCenterKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,63}$`)
var applicationCenterCodePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)
var applicationCenterColorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// registerApplicationCenterRoutes 注册应用中心相关路由，并把 HTTP 方法与路径绑定到对应处理函数。
func (s *Server) registerApplicationCenterRoutes(project chi.Router) {
	s.registerEmergencyApplicationCenterRoutes(project)
	s.registerPlatformApplicationCenterRoutes(project)
}

// registerEmergencyApplicationCenterRoutes 急诊侧暂无应用中心路由。
// 根入口读平台库 project_business_applications，归平台注册。
func (s *Server) registerEmergencyApplicationCenterRoutes(project chi.Router) {}

// registerPlatformApplicationCenterRoutes 只注册平台侧应用配置路由。
func (s *Server) registerPlatformApplicationCenterRoutes(project chi.Router) {
	// GET /application-center：查询应用中心（读平台库业务应用表）。
	project.Get("/application-center", s.apiProjectApplicationCenter)
	// GET /application-center/applications：查询业务应用。
	project.Get("/application-center/applications", s.apiProjectBusinessApplications)
	// GET /application-center/applications/options：查询原生管理页完整应用与 CRUD 能力。
	project.Get("/application-center/applications/options", s.apiProjectBusinessApplicationOptions)
	// POST /application-center/applications：创建或提交业务应用。
	project.Post("/application-center/applications", s.apiProjectBusinessApplications)
	// GET /application-center/application-catalog：跨院区查询可复用的业务应用配置。
	project.Get("/application-center/application-catalog", s.apiProjectBusinessApplicationCatalog)
	// POST /application-center/application-copies：复制其他院区的应用、菜单树和按钮权限。
	project.Post("/application-center/application-copies", s.apiProjectBusinessApplicationCopies)
	// PUT /application-center/applications/{applicationId}：完整更新业务应用。
	project.Put("/application-center/applications/{applicationId}", s.apiProjectBusinessApplication)
	// DELETE /application-center/applications/{applicationId}：删除业务应用。
	project.Delete("/application-center/applications/{applicationId}", s.apiProjectBusinessApplication)
	// GET /application-center/applications/{applicationId}/menus：查询业务应用菜单。
	project.Get("/application-center/applications/{applicationId}/menus", s.apiProjectBusinessApplicationMenus)
	// POST /application-center/applications/{applicationId}/menus：创建或提交业务应用菜单。
	project.Post("/application-center/applications/{applicationId}/menus", s.apiProjectBusinessApplicationMenus)
	// PUT /application-center/applications/{applicationId}/menus/reorder：调整顺序业务应用菜单。
	project.Put("/application-center/applications/{applicationId}/menus/reorder", s.apiProjectBusinessApplicationMenuReorder)
	// PUT /application-center/applications/{applicationId}/menus/{menuId}：完整更新业务应用菜单。
	project.Put("/application-center/applications/{applicationId}/menus/{menuId}", s.apiProjectBusinessApplicationMenu)
	// DELETE /application-center/applications/{applicationId}/menus/{menuId}：删除业务应用菜单。
	project.Delete("/application-center/applications/{applicationId}/menus/{menuId}", s.apiProjectBusinessApplicationMenu)
}

// apiProjectBusinessApplicationCatalog returns reusable application configuration from other projects/campuses.
// Input is the target project path and an optional query string; output contains configuration metadata only.
// The target-project Create permission is required because this read is available solely to the copy workflow.
func (s *Server) apiProjectBusinessApplicationCatalog(w http.ResponseWriter, r *http.Request) {
	projectID, _, ok := s.applicationCenterManager(w, r, authz.PermCreate)
	if !ok {
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if len([]rune(query)) > 100 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", "query 不能超过 100 个字符")
		return
	}
	items, err := s.store.ListBusinessApplicationCatalog(r.Context(), projectID, query, 50)
	if err != nil {
		s.writeApplicationCenterError(w, err, "查询跨院区应用失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": items})
}

// apiProjectBusinessApplicationCopies copies one cross-campus application template into the target project.
// The handler validates editable target metadata and target-project Create permission; the store performs the
// application, menu-tree, and button-permission writes atomically with newly generated target IDs.
func (s *Server) apiProjectBusinessApplicationCopies(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.applicationCenterManager(w, r, authz.PermCreate)
	if !ok {
		return
	}
	var input model.BusinessApplicationCopyInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	input.Application.ID = 0
	input.Application.ProjectID = projectID
	input.Application.Version = 0
	input.Application.Menus = nil
	normalizeBusinessApplication(&input.Application)
	if err := validateBusinessApplicationCopyInput(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.store.CopyBusinessApplication(r.Context(), projectID, input)
	if err != nil {
		s.writeApplicationCenterError(w, err, "复制跨院区应用失败")
		return
	}
	s.audit(r, user, "application-center", "copy", "从其他院区复制业务应用 "+created.Name)
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "复制成功", "data": created})
}

// apiProjectApplicationCenter 处理应用中心接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectApplicationCenter(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.applicationCenterProjectMember(w, r)
	if !ok {
		return
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "应用中心数据存储不可用")
		return
	}
	applications, err := s.store.ListBusinessApplications(r.Context(), projectID, false)
	if err != nil {
		s.writeApplicationCenterError(w, err, "查询应用中心失败")
		return
	}
	applications = authorizedBusinessApplications(user, projectID, applications)
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": 200, "message": "success",
		"data": map[string]any{
			"applications": applications,
			"canManage":    authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, authz.PermQuery),
		},
	})
}

// apiProjectBusinessApplicationOptions 返回原生管理页所需完整应用事实与服务端能力。
func (s *Server) apiProjectBusinessApplicationOptions(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.applicationCenterManager(w, r, authz.PermQuery)
	if !ok {
		return
	}
	applications, err := s.store.ListBusinessApplications(r.Context(), projectID, true)
	if err != nil {
		s.writeApplicationCenterError(w, err, "查询应用配置失败")
		return
	}
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": map[string]any{
		"applications": applications,
		"permissions":  applicationCenterAdminPermissions(user, projectID),
	}})
}

// apiProjectBusinessApplications 处理业务应用接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectBusinessApplications(w http.ResponseWriter, r *http.Request) {
	required := authz.PermQuery
	if r.Method == http.MethodPost {
		required = authz.PermCreate
	}
	projectID, user, ok := s.applicationCenterManager(w, r, required)
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		applications, err := s.store.ListBusinessApplications(r.Context(), projectID, true)
		if err != nil {
			s.writeApplicationCenterError(w, err, "查询应用配置失败")
			return
		}
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": applications})
		return
	}
	var application model.BusinessApplication
	if err := decodeStrictJSON(r, &application); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	application.ID = 0
	application.ProjectID = projectID
	application.Version = 0
	if err := validateBusinessApplication(application, true); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.store.CreateBusinessApplication(r.Context(), application)
	if err != nil {
		s.writeApplicationCenterError(w, err, "创建应用失败")
		return
	}
	s.audit(r, user, "application-center", "create", "创建业务应用 "+created.Name)
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "创建成功", "data": created})
}

// apiProjectBusinessApplication 处理业务应用接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectBusinessApplication(w http.ResponseWriter, r *http.Request) {
	required := authz.PermUpdate
	if r.Method == http.MethodDelete {
		required = authz.PermDelete
	}
	projectID, user, ok := s.applicationCenterManager(w, r, required)
	if !ok {
		return
	}
	applicationID, ok := positiveApplicationCenterID(w, r, s, "applicationId", "应用 ID 无效")
	if !ok {
		return
	}
	if r.Method == http.MethodDelete {
		if err := s.store.DeleteBusinessApplication(r.Context(), projectID, applicationID); err != nil {
			s.writeApplicationCenterError(w, err, "删除应用失败")
			return
		}
		s.audit(r, user, "application-center", "delete", "删除业务应用")
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "删除成功"})
		return
	}
	var application model.BusinessApplication
	if err := decodeStrictJSON(r, &application); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	application.ID = applicationID
	application.ProjectID = projectID
	if err := validateBusinessApplication(application, false); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	updated, err := s.store.UpdateBusinessApplication(r.Context(), application)
	if err != nil {
		s.writeApplicationCenterError(w, err, "修改应用失败")
		return
	}
	s.audit(r, user, "application-center", "update", "修改业务应用 "+updated.Name)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "保存成功", "data": updated})
}

// apiProjectBusinessApplicationMenus 处理业务应用菜单接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectBusinessApplicationMenus(w http.ResponseWriter, r *http.Request) {
	required := authz.PermQuery
	if r.Method == http.MethodPost {
		required = authz.PermCreate
	}
	projectID, user, ok := s.applicationCenterManager(w, r, required)
	if !ok {
		return
	}
	applicationID, ok := positiveApplicationCenterID(w, r, s, "applicationId", "应用 ID 无效")
	if !ok {
		return
	}
	if r.Method == http.MethodGet {
		applications, err := s.store.ListBusinessApplications(r.Context(), projectID, true)
		if err != nil {
			s.writeApplicationCenterError(w, err, "查询应用菜单失败")
			return
		}
		for _, application := range applications {
			if application.ID == applicationID {
				s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": application.Menus})
				return
			}
		}
		s.writeApplicationCenterError(w, domainerr.ErrNotFound, "应用不存在")
		return
	}
	var menu model.BusinessApplicationMenu
	if err := decodeStrictJSON(r, &menu); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	menu.ID = 0
	menu.ProjectID = projectID
	menu.ApplicationID = applicationID
	menu.Version = 0
	normalizeBusinessApplicationMenu(&menu)
	if err := validateBusinessApplicationMenu(menu, true); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	created, err := s.store.CreateBusinessApplicationMenu(r.Context(), menu)
	if err != nil {
		s.writeApplicationCenterError(w, err, "创建应用菜单失败")
		return
	}
	s.audit(r, user, "application-center", "create-menu", "创建应用菜单 "+created.Title)
	s.writeJSON(w, http.StatusCreated, map[string]any{"code": 200, "message": "创建成功", "data": created})
}

// apiProjectBusinessApplicationMenu 处理业务应用菜单接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectBusinessApplicationMenu(w http.ResponseWriter, r *http.Request) {
	required := authz.PermUpdate
	if r.Method == http.MethodDelete {
		required = authz.PermDelete
	}
	projectID, user, ok := s.applicationCenterManager(w, r, required)
	if !ok {
		return
	}
	applicationID, ok := positiveApplicationCenterID(w, r, s, "applicationId", "应用 ID 无效")
	if !ok {
		return
	}
	menuID, ok := positiveApplicationCenterID(w, r, s, "menuId", "菜单 ID 无效")
	if !ok {
		return
	}
	if r.Method == http.MethodDelete {
		if err := s.store.DeleteBusinessApplicationMenu(r.Context(), projectID, applicationID, menuID); err != nil {
			s.writeApplicationCenterError(w, err, "删除应用菜单失败")
			return
		}
		s.audit(r, user, "application-center", "delete-menu", "删除应用菜单")
		s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "删除成功"})
		return
	}
	var menu model.BusinessApplicationMenu
	if err := decodeStrictJSON(r, &menu); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	menu.ID = menuID
	menu.ProjectID = projectID
	menu.ApplicationID = applicationID
	normalizeBusinessApplicationMenu(&menu)
	if err := validateBusinessApplicationMenu(menu, false); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	updated, err := s.store.UpdateBusinessApplicationMenu(r.Context(), menu)
	if err != nil {
		s.writeApplicationCenterError(w, err, "修改应用菜单失败")
		return
	}
	s.audit(r, user, "application-center", "update-menu", "修改应用菜单 "+updated.Title)
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "保存成功", "data": updated})
}

// apiProjectBusinessApplicationMenuReorder 处理业务应用菜单接口请求，完成参数解析、项目权限校验、业务调用和统一响应输出。
func (s *Server) apiProjectBusinessApplicationMenuReorder(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.applicationCenterManager(w, r, authz.PermUpdate)
	if !ok {
		return
	}
	applicationID, ok := positiveApplicationCenterID(w, r, s, "applicationId", "应用 ID 无效")
	if !ok {
		return
	}
	var input model.BusinessApplicationMenuReorderInput
	if err := decodeStrictJSON(r, &input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := validateBusinessApplicationMenuReorder(input); err != nil {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
		return
	}
	if err := s.store.ReorderBusinessApplicationMenus(r.Context(), projectID, applicationID, input.Menus); err != nil {
		s.writeApplicationCenterError(w, err, "移动应用菜单失败")
		return
	}
	s.audit(r, user, "application-center", "reorder-menu", "移动应用菜单")
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "移动成功"})
}

// applicationCenterProjectMember 执行应用中心成员，并保持调用方约定的输入、输出和错误边界。
func (s *Server) applicationCenterProjectMember(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
	projectID, ok := apihelper.ProjectIDFromChi(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if !apihelper.UserCanAccessProject(user, projectID) && !platformCanConfigureProjectApplications(user) {
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该项目的访问权限")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

func applicationCenterAdminPermissions(user model.User, projectID int64) map[string]bool {
	can := func(permission uint64) bool {
		return platformCanConfigureProjectApplications(user) || authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, permission)
	}
	return map[string]bool{"read": can(authz.PermQuery), "create": can(authz.PermCreate), "update": can(authz.PermUpdate), "delete": can(authz.PermDelete)}
}

// applicationCenterManager 执行应用中心，并保持调用方约定的输入、输出和错误边界。
func (s *Server) applicationCenterManager(w http.ResponseWriter, r *http.Request, required uint64) (int64, model.User, bool) {
	projectID, user, ok := s.applicationCenterProjectMember(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	if !s.requireApplicationCenterPermission(w, user, projectID, required) {
		return 0, model.User{}, false
	}
	if s.store == nil {
		s.writeAPIError(w, http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "应用中心数据存储不可用")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

// requireApplicationCenterPermission 校验并取得应用中心权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Server) requireApplicationCenterPermission(w http.ResponseWriter, user model.User, projectID int64, required uint64) bool {
	if platformCanConfigureProjectApplications(user) || authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, required) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有应用中心配置权限", "errorCode": "PERMISSION_DENIED",
		"projectId":  projectID,
		"permission": authz.BusinessCode(projectID, model.ApplicationCenterConfigModule, authz.PermissionMaskCode(required)),
	})
	return false
}

// platformCanConfigureProjectApplications 允许拥有平台项目维护权限的管理员完成新项目的应用中心初始化。
func platformCanConfigureProjectApplications(user model.User) bool {
	return strings.TrimSpace(user.Username) != "" && apihelper.ResourcePermissionAllowedForProject(user, "projects", "update", 0)
}

// userCanReadApplicationCenterConfiguration 判断用户是否能进入项目级应用设置。
func userCanReadApplicationCenterConfiguration(user model.User, projectID int64) bool {
	if platformCanConfigureProjectApplications(user) {
		return true
	}
	return apihelper.UserCanAccessProject(user, projectID) && authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, authz.PermQuery)
}

// authorizedBusinessApplications 执行业务应用，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func authorizedBusinessApplications(user model.User, projectID int64, applications []model.BusinessApplication) []model.BusinessApplication {
	result := make([]model.BusinessApplication, 0, len(applications))
	for _, application := range applications {
		pageMenus := make([]model.BusinessApplicationMenu, 0, len(application.Menus))
		visibleDirectoryIDs := make(map[int64]bool)
		for _, menu := range application.Menus {
			if menu.NodeType == model.BusinessApplicationMenuNodeDirectory {
				continue
			}
			module := authz.NormalizeBusinessCode(menu.PermissionModule)
			if module == "" || authz.HasBusinessPermission(user, projectID, module, authz.PermQuery) {
				pageMenus = append(pageMenus, menu)
				if menu.ParentMenuID != nil {
					visibleDirectoryIDs[*menu.ParentMenuID] = true
				}
			}
		}
		if len(pageMenus) == 0 {
			continue
		}
		menus := make([]model.BusinessApplicationMenu, 0, len(pageMenus)+len(visibleDirectoryIDs))
		for _, menu := range application.Menus {
			if menu.NodeType == model.BusinessApplicationMenuNodeDirectory {
				if visibleDirectoryIDs[menu.ID] {
					menus = append(menus, menu)
				}
				continue
			}
			module := authz.NormalizeBusinessCode(menu.PermissionModule)
			if module == "" || authz.HasBusinessPermission(user, projectID, module, authz.PermQuery) {
				menus = append(menus, menu)
			}
		}
		application.Menus = menus
		defaultAvailable := false
		for _, menu := range pageMenus {
			if menu.Path == application.DefaultPath {
				defaultAvailable = true
				break
			}
		}
		if !defaultAvailable {
			application.DefaultPath = pageMenus[0].Path
		}
		result = append(result, application)
	}
	return result
}

// validateBusinessApplication 校验业务应用，并保持调用方约定的输入、输出和错误边界。
func validateBusinessApplication(application model.BusinessApplication, creating bool) error {
	application.Key = strings.TrimSpace(application.Key)
	if creating && !applicationCenterKeyPattern.MatchString(application.Key) {
		return errors.New("applicationKey 必须由小写字母、数字和连字符组成")
	}
	if !creating && application.Version <= 0 {
		return errors.New("version 必须大于 0")
	}
	if strings.TrimSpace(application.Name) == "" || len([]rune(application.Name)) > 80 {
		return errors.New("name 为必填项且不能超过 80 个字符")
	}
	if len([]rune(application.ShortName)) > 30 || len([]rune(application.Description)) > 300 {
		return errors.New("应用简称或描述超过长度限制")
	}
	if !applicationCenterKeyPattern.MatchString(strings.TrimSpace(application.IconKey)) {
		return errors.New("iconKey 无效")
	}
	if !applicationCenterColorPattern.MatchString(application.Color) || !applicationCenterColorPattern.MatchString(application.SoftColor) {
		return errors.New("color 和 softColor 必须是六位十六进制颜色")
	}
	if application.OrderNum < 0 || application.OrderNum > 9999 {
		return errors.New("orderNum 必须在 0 至 9999 之间")
	}
	if application.DefaultPath != "" {
		if err := validateApplicationCenterPath(application.DefaultPath); err != nil {
			return errors.New("defaultPath 无效")
		}
	}
	return nil
}

// validateBusinessApplicationCopyInput validates source references and editable target metadata before a copy starts.
func validateBusinessApplicationCopyInput(input model.BusinessApplicationCopyInput) error {
	if input.SourceProjectID <= 0 || input.SourceApplicationID <= 0 || input.SourceVersion <= 0 {
		return errors.New("sourceProjectId、sourceApplicationId 和 sourceVersion 必须大于 0")
	}
	return validateBusinessApplication(input.Application, true)
}

// normalizeBusinessApplication removes incidental whitespace from editable application text fields.
func normalizeBusinessApplication(application *model.BusinessApplication) {
	application.Key = strings.TrimSpace(application.Key)
	application.Name = strings.TrimSpace(application.Name)
	application.ShortName = strings.TrimSpace(application.ShortName)
	application.Description = strings.TrimSpace(application.Description)
	application.IconKey = strings.TrimSpace(application.IconKey)
	application.Color = strings.ToUpper(strings.TrimSpace(application.Color))
	application.SoftColor = strings.ToUpper(strings.TrimSpace(application.SoftColor))
	application.DefaultPath = strings.TrimSpace(application.DefaultPath)
}

// validateBusinessApplicationMenu 校验业务应用菜单，并保持调用方约定的输入、输出和错误边界。
func validateBusinessApplicationMenu(menu model.BusinessApplicationMenu, creating bool) error {
	if strings.TrimSpace(menu.NodeType) == "" {
		menu.NodeType = model.BusinessApplicationMenuNodePage
	}
	if creating && !applicationCenterKeyPattern.MatchString(strings.TrimSpace(menu.Key)) {
		return errors.New("menuKey 必须由小写字母、数字和连字符组成")
	}
	if !creating && menu.Version <= 0 {
		return errors.New("version 必须大于 0")
	}
	if strings.TrimSpace(menu.Title) == "" || len([]rune(menu.Title)) > 80 {
		return errors.New("title 为必填项且不能超过 80 个字符")
	}
	if menu.NodeType != model.BusinessApplicationMenuNodeDirectory && menu.NodeType != model.BusinessApplicationMenuNodePage {
		return errors.New("nodeType 仅支持 DIRECTORY 或 PAGE")
	}
	if _, ok := model.NormalizeMenuLayout(menu.Layout); !ok {
		return errors.New("layout 仅支持 standard、fullscreen 或 bigscreen")
	}
	if menu.NodeType == model.BusinessApplicationMenuNodeDirectory {
		if layout, _ := model.NormalizeMenuLayout(menu.Layout); layout != model.MenuLayoutStandard {
			return errors.New("目录布局只能是 standard")
		}
	}
	if !applicationCenterKeyPattern.MatchString(strings.TrimSpace(menu.IconKey)) {
		return errors.New("iconKey 无效")
	}
	if menu.OrderNum < 0 || menu.OrderNum > 9999 {
		return errors.New("orderNum 必须在 0 至 9999 之间")
	}
	if menu.NodeType == model.BusinessApplicationMenuNodeDirectory {
		if menu.ParentMenuID != nil || strings.TrimSpace(menu.Path) != "" || strings.TrimSpace(menu.ComponentKey) != "" {
			return errors.New("目录不能配置父目录、菜单路径或页面组件")
		}
		if strings.TrimSpace(menu.PermissionModule) != "" || menu.PermissionMask != 0 || len(menu.ButtonPermissions) != 0 || menu.PatientContextRequired {
			return errors.New("目录不能配置页面权限或患者上下文")
		}
		return nil
	}
	if err := validateApplicationCenterPath(menu.Path); err != nil {
		return err
	}
	if !applicationCenterKeyPattern.MatchString(strings.TrimSpace(menu.ComponentKey)) {
		return errors.New("componentKey 无效")
	}
	if len([]rune(menu.GroupName)) > 60 {
		return errors.New("groupName 不能超过 60 个字符")
	}
	if module := strings.TrimSpace(menu.PermissionModule); module != "" && !applicationCenterCodePattern.MatchString(authz.NormalizeBusinessCode(module)) {
		return errors.New("permissionModule 无效")
	}
	if menu.PermissionMask > 63 {
		return errors.New("permissionMask 仅支持查询、新增、修改、删除、导出和导入权限位")
	}
	if len(menu.ButtonPermissions) > 50 {
		return errors.New("buttonPermissions 不能超过 50 项")
	}
	buttonCodes := make(map[string]bool, len(menu.ButtonPermissions))
	for _, button := range menu.ButtonPermissions {
		code := strings.TrimSpace(button.Code)
		name := strings.TrimSpace(button.Name)
		if !applicationCenterCodePattern.MatchString(code) {
			return errors.New("按钮权限编码必须由大写字母、数字和下划线组成")
		}
		if name == "" || len([]rune(name)) > 80 {
			return errors.New("按钮权限名称为必填项且不能超过 80 个字符")
		}
		if buttonCodes[code] {
			return errors.New("按钮权限编码不能重复")
		}
		buttonCodes[code] = true
	}
	return nil
}

// validateBusinessApplicationMenuReorder 校验业务应用菜单，并保持调用方约定的输入、输出和错误边界。
func validateBusinessApplicationMenuReorder(input model.BusinessApplicationMenuReorderInput) error {
	if len(input.Menus) == 0 || len(input.Menus) > 500 {
		return errors.New("menus 必须包含 1 至 500 个菜单")
	}
	seen := make(map[int64]bool, len(input.Menus))
	for _, item := range input.Menus {
		if item.MenuID <= 0 {
			return errors.New("menuId 必须大于 0")
		}
		if seen[item.MenuID] {
			return errors.New("menuId 不能重复")
		}
		seen[item.MenuID] = true
		if item.ParentMenuID != nil && *item.ParentMenuID <= 0 {
			return errors.New("parentMenuId 必须大于 0")
		}
		if item.OrderNum < 0 || item.OrderNum > 9999 {
			return errors.New("orderNum 必须在 0 至 9999 之间")
		}
		if item.Version <= 0 {
			return errors.New("version 必须大于 0")
		}
	}
	return nil
}

// normalizeBusinessApplicationMenu 归一化业务应用菜单，并保持调用方约定的输入、输出和错误边界。
func normalizeBusinessApplicationMenu(menu *model.BusinessApplicationMenu) {
	menu.NodeType = strings.ToUpper(strings.TrimSpace(menu.NodeType))
	if menu.NodeType == "" {
		menu.NodeType = model.BusinessApplicationMenuNodePage
	}
	menu.Key = strings.TrimSpace(menu.Key)
	menu.Title = strings.TrimSpace(menu.Title)
	menu.Path = strings.TrimSpace(menu.Path)
	menu.ComponentKey = strings.TrimSpace(menu.ComponentKey)
	menu.IconKey = strings.TrimSpace(menu.IconKey)
	menu.GroupName = strings.TrimSpace(menu.GroupName)
	menu.PermissionModule = strings.TrimSpace(menu.PermissionModule)
	if layout, ok := model.NormalizeMenuLayout(menu.Layout); ok {
		menu.Layout = layout
	} else {
		menu.Layout = strings.ToLower(strings.TrimSpace(menu.Layout))
	}
	for index := range menu.ButtonPermissions {
		menu.ButtonPermissions[index].Code = strings.ToUpper(strings.TrimSpace(menu.ButtonPermissions[index].Code))
		menu.ButtonPermissions[index].Name = strings.TrimSpace(menu.ButtonPermissions[index].Name)
	}
}

// validateApplicationCenterPath 校验应用中心，并保持调用方约定的输入、输出和错误边界。
func validateApplicationCenterPath(path string) error {
	path = strings.TrimSpace(path)
	if len(path) < 2 || len(path) > 180 || !strings.HasPrefix(path, "/") || strings.Contains(path, "..") || strings.ContainsAny(path, "?#") || strings.Contains(path, "://") {
		return errors.New("path 必须是站内绝对路径")
	}
	return nil
}

// positiveApplicationCenterID 执行应用中心标识，并保持调用方约定的输入、输出和错误边界。
func positiveApplicationCenterID(w http.ResponseWriter, r *http.Request, s *Server, name, message string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", message)
		return 0, false
	}
	return id, true
}

// writeApplicationCenterError 写入应用中心错误，并保持调用方约定的输入、输出和错误边界。
func (s *Server) writeApplicationCenterError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, applicationstore.ErrBusinessApplicationAlreadyAdded):
		s.writeAPIError(w, http.StatusConflict, "APPLICATION_ALREADY_ADDED", "当前院区已添加该应用")
	case errors.Is(err, applicationstore.ErrBusinessApplicationSourceChanged):
		s.writeAPIError(w, http.StatusConflict, "SOURCE_APPLICATION_CHANGED", "源应用已发生变化，请重新选择")
	case errors.Is(err, domainerr.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "应用或菜单不存在")
	case errors.Is(err, domainerr.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "配置已被其他用户修改，请刷新后重试")
	case errors.Is(err, applicationstore.ErrApplicationMenuButtonImmutable):
		s.writeAPIError(w, http.StatusConflict, "BUTTON_PERMISSION_IMMUTABLE", "已保存的按钮权限编码和名称不允许修改")
	case errors.Is(err, applicationstore.ErrApplicationMenuDirectoryNotEmpty):
		s.writeAPIError(w, http.StatusConflict, "DIRECTORY_NOT_EMPTY", "目录下仍有菜单页面，不能删除")
	case errors.Is(err, applicationstore.ErrApplicationMenuNodeTypeImmutable):
		s.writeAPIError(w, http.StatusConflict, "NODE_TYPE_IMMUTABLE", "已保存的目录或菜单页面类型不允许修改")
	case strings.Contains(strings.ToLower(err.Error()), "menu_button"):
		s.writeAPIError(w, http.StatusConflict, "DUPLICATE_BUTTON_PERMISSION", "按钮权限编码已存在")
	case strings.Contains(strings.ToLower(err.Error()), "duplicate"):
		s.writeAPIError(w, http.StatusConflict, "DUPLICATE_CONFIGURATION", "应用标识或菜单路径已存在")
	default:
		s.zapLogger().Error("application center store operation", zap.Error(err))
		s.writeAPIError(w, http.StatusInternalServerError, "APPLICATION_CENTER_ERROR", fallback)
	}
}
