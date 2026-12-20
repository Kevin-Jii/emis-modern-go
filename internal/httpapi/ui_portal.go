// Package httpapi（HTTP 接口层）提供的能力包括：HTTP 接口、路由、权限边界与统一响应处理能力。
//
// 文件名称：ui_portal.go
// 功能说明：负责管理页面的数据准备、表单处理、权限校验、状态提示和服务端组件渲染。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package httpapi

import (
	"context"
	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/model"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"go.uber.org/zap"
)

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
	currentCampusID, campusErr := resolveCurrentCampus(user, requestedCampusID(r))
	if campusErr != nil {
		s.writeCampusError(w, campusErr)
		return
	}
	groups, err := s.portalMenuGroups(r.Context(), user)
	if err != nil {
		s.writeMessage(w, http.StatusInternalServerError, "查询平台菜单失败")
		return
	}
	// 平台菜单本身不分院区，响应带当前院区上下文供客户端切换器使用。
	s.writeJSON(w, http.StatusOK, map[string]any{"code": 200, "message": "success", "data": groups, "campusId": currentCampusID, "campuses": s.campusesForUser(r.Context(), user)})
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
		return apihelper.IsSuperAdmin(user)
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
