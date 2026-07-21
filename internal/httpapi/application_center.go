package httpapi

import (
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/store"
)

var applicationCenterKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,63}$`)
var applicationCenterCodePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)
var applicationCenterColorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func (s *Server) registerApplicationCenterRoutes(project chi.Router) {
	project.Get("/application-center", s.apiProjectApplicationCenter)
	project.Get("/application-center/applications", s.apiProjectBusinessApplications)
	project.Post("/application-center/applications", s.apiProjectBusinessApplications)
	project.Put("/application-center/applications/{applicationId}", s.apiProjectBusinessApplication)
	project.Delete("/application-center/applications/{applicationId}", s.apiProjectBusinessApplication)
	project.Get("/application-center/applications/{applicationId}/menus", s.apiProjectBusinessApplicationMenus)
	project.Post("/application-center/applications/{applicationId}/menus", s.apiProjectBusinessApplicationMenus)
	project.Put("/application-center/applications/{applicationId}/menus/{menuId}", s.apiProjectBusinessApplicationMenu)
	project.Delete("/application-center/applications/{applicationId}/menus/{menuId}", s.apiProjectBusinessApplicationMenu)
}

func (s *Server) apiProjectApplicationCenter(w http.ResponseWriter, r *http.Request) {
	projectID, user, ok := s.applicationCenterProjectMember(w, r)
	if !ok {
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
		s.writeApplicationCenterError(w, store.ErrNotFound, "应用不存在")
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

func (s *Server) applicationCenterProjectMember(w http.ResponseWriter, r *http.Request) (int64, model.User, bool) {
	projectID, ok := projectIDFromChi(w, r, s)
	if !ok {
		return 0, model.User{}, false
	}
	user, ok := s.currentUser(r)
	if !ok {
		s.writeAPIError(w, http.StatusUnauthorized, "AUTHENTICATION_REQUIRED", "登录已失效")
		return 0, model.User{}, false
	}
	if !userCanAccessProject(user, projectID) {
		s.writeAPIError(w, http.StatusForbidden, "PERMISSION_DENIED", "没有该项目的访问权限")
		return 0, model.User{}, false
	}
	return projectID, user, true
}

func (s *Server) applicationCenterManager(w http.ResponseWriter, r *http.Request, required uint64) (int64, model.User, bool) {
	projectID, user, ok := s.applicationCenterProjectMember(w, r)
	if !ok {
		return 0, model.User{}, false
	}
	if !s.requireApplicationCenterPermission(w, user, projectID, required) {
		return 0, model.User{}, false
	}
	return projectID, user, true
}

func (s *Server) requireApplicationCenterPermission(w http.ResponseWriter, user model.User, projectID int64, required uint64) bool {
	if authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, required) {
		return true
	}
	s.writeJSON(w, http.StatusForbidden, map[string]any{
		"code": http.StatusForbidden, "message": "没有应用中心配置权限", "errorCode": "PERMISSION_DENIED",
		"projectId":  projectID,
		"permission": authz.BusinessCode(projectID, model.ApplicationCenterConfigModule, authz.PermissionMaskCode(required)),
	})
	return false
}

func authorizedBusinessApplications(user model.User, projectID int64, applications []model.BusinessApplication) []model.BusinessApplication {
	result := make([]model.BusinessApplication, 0, len(applications))
	for _, application := range applications {
		menus := make([]model.BusinessApplicationMenu, 0, len(application.Menus))
		for _, menu := range application.Menus {
			module := authz.NormalizeBusinessCode(menu.PermissionModule)
			if module == "" || authz.HasBusinessPermission(user, projectID, module, authz.PermQuery) {
				menus = append(menus, menu)
			}
		}
		if len(menus) == 0 {
			continue
		}
		application.Menus = menus
		defaultAvailable := false
		for _, menu := range menus {
			if menu.Path == application.DefaultPath {
				defaultAvailable = true
				break
			}
		}
		if !defaultAvailable {
			application.DefaultPath = menus[0].Path
		}
		result = append(result, application)
	}
	return result
}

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

func validateBusinessApplicationMenu(menu model.BusinessApplicationMenu, creating bool) error {
	if creating && !applicationCenterKeyPattern.MatchString(strings.TrimSpace(menu.Key)) {
		return errors.New("menuKey 必须由小写字母、数字和连字符组成")
	}
	if !creating && menu.Version <= 0 {
		return errors.New("version 必须大于 0")
	}
	if strings.TrimSpace(menu.Title) == "" || len([]rune(menu.Title)) > 80 {
		return errors.New("title 为必填项且不能超过 80 个字符")
	}
	if err := validateApplicationCenterPath(menu.Path); err != nil {
		return err
	}
	if !applicationCenterKeyPattern.MatchString(strings.TrimSpace(menu.ComponentKey)) {
		return errors.New("componentKey 无效")
	}
	if !applicationCenterKeyPattern.MatchString(strings.TrimSpace(menu.IconKey)) {
		return errors.New("iconKey 无效")
	}
	if len([]rune(menu.GroupName)) > 60 {
		return errors.New("groupName 不能超过 60 个字符")
	}
	if module := strings.TrimSpace(menu.PermissionModule); module != "" && !applicationCenterCodePattern.MatchString(authz.NormalizeBusinessCode(module)) {
		return errors.New("permissionModule 无效")
	}
	if menu.OrderNum < 0 || menu.OrderNum > 9999 {
		return errors.New("orderNum 必须在 0 至 9999 之间")
	}
	return nil
}

func validateApplicationCenterPath(path string) error {
	path = strings.TrimSpace(path)
	if len(path) < 2 || len(path) > 180 || !strings.HasPrefix(path, "/") || strings.Contains(path, "..") || strings.ContainsAny(path, "?#") || strings.Contains(path, "://") {
		return errors.New("path 必须是站内绝对路径")
	}
	return nil
}

func positiveApplicationCenterID(w http.ResponseWriter, r *http.Request, s *Server, name, message string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		s.writeAPIError(w, http.StatusBadRequest, "VALIDATION_ERROR", message)
		return 0, false
	}
	return id, true
}

func (s *Server) writeApplicationCenterError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "应用或菜单不存在")
	case errors.Is(err, store.ErrConflict):
		s.writeAPIError(w, http.StatusConflict, "CONCURRENT_MODIFICATION", "配置已被其他用户修改，请刷新后重试")
	case strings.Contains(strings.ToLower(err.Error()), "duplicate"):
		s.writeAPIError(w, http.StatusConflict, "DUPLICATE_CONFIGURATION", "应用标识或菜单路径已存在")
	default:
		log.Printf("application center store: %v", err)
		s.writeAPIError(w, http.StatusInternalServerError, "APPLICATION_CENTER_ERROR", fallback)
	}
}
