// Package views（业务模块）提供的能力包括：服务端页面数据准备与视图辅助能力。
//
// 文件名称：data.go
// 功能说明：实现数据相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package views

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"emis-unified-go/internal/model"
)

type MenuGroup struct {
	Key   string             `json:"groupKey"`
	Name  string             `json:"groupName"`
	Items []model.PortalMenu `json:"items"`
}

type ProjectCard struct {
	Name        string
	SystemID    string
	EntryURL    string
	Icon        string
	Accent      string
	Placeholder bool
}

type ProjectPage struct {
	Rows [][]ProjectCard
}

type PortalPageData struct {
	User         model.User
	UserInitial  string
	ProjectPages []ProjectPage
	Projects     []ProjectCard
	MenuGroups   []MenuGroup
	CurrentTime  string
	Error        string
}

type ResourceColumn struct {
	Key   string
	Label string
	Type  string
}

type ResourceOption struct {
	Value string
	Label string
}

// projectMenuIconOptions 构建菜单选项，并保持调用方约定的输入、输出和错误边界。
func projectMenuIconOptions(current string) []ResourceOption {
	options := []ResourceOption{
		{Value: "layout-grid", Label: "网格"},
		{Value: "list-tree", Label: "菜单树"},
		{Value: "activity", Label: "活动"},
		{Value: "stethoscope", Label: "医疗"},
		{Value: "users", Label: "用户"},
		{Value: "user-round", Label: "人员"},
		{Value: "shield-check", Label: "安全"},
		{Value: "building-2", Label: "机构"},
		{Value: "network", Label: "网络"},
		{Value: "book-open", Label: "文档"},
		{Value: "folder-open", Label: "文件"},
		{Value: "sliders-horizontal", Label: "配置"},
		{Value: "scroll-text", Label: "日志"},
		{Value: "database", Label: "数据"},
		{Value: "calendar-days", Label: "日历"},
		{Value: "clipboard-list", Label: "清单"},
		{Value: "file-chart-column", Label: "报表"},
		{Value: "settings-2", Label: "设置"},
	}
	for _, option := range options {
		if option.Value == strings.TrimSpace(current) {
			return options
		}
	}
	if strings.TrimSpace(current) != "" {
		options = append([]ResourceOption{{Value: current, Label: current + "（当前）"}}, options...)
	}
	return options
}

type ResourceField struct {
	Key            string
	RowKey         string
	Label          string
	Type           string
	Placeholder    string
	Required       bool
	CreateRequired bool
	Rows           int
	Options        []ResourceOption
}

type ResourcePermissions struct {
	Read   bool
	Create bool
	Update bool
	Delete bool
}

type PermissionAction struct {
	Label string
	Bit   uint
	Value uint64
}

type MenuPermissionNode struct {
	Menu     model.Menu
	Children []MenuPermissionNode
}

type MenuPermissionTreeData struct {
	Nodes     []MenuPermissionNode
	Selected  map[int64]uint64
	Available map[int64]uint64
}

type DepartmentPermissionNode struct {
	Department model.Department
	Children   []DepartmentPermissionNode
}

type DepartmentPermissionTreeData struct {
	Nodes     []DepartmentPermissionNode
	Selected  map[int64]bool
	Available map[int64]bool
}

type DepartmentSelectNode struct {
	Department model.Department
	Depth      int
	Children   []DepartmentSelectNode
}

type MenuSelectNode struct {
	Menu     model.Menu
	Children []MenuSelectNode
}

type DepartmentTableNode struct {
	Row         map[string]any
	ID          int64
	Depth       int
	AncestorIDs []int64
	Children    []DepartmentTableNode
}

type ResourcePageData struct {
	User               model.User
	UserInitial        string
	Title              string
	Description        string
	Resource           string
	MenuGroups         []MenuGroup
	Projects           []model.Project
	ProjectID          int64
	IsSuperAdmin       bool
	Permissions        ResourcePermissions
	RelatedPermissions ResourcePermissions
	Columns            []ResourceColumn
	Fields             []ResourceField
	Rows               []map[string]any
	Query              string
	FormMode           string
	FormID             int64
	FormValues         map[string]string
	DictionaryType     string
	FormError          string
	Error              string
	RoleMenuTree       MenuPermissionTreeData
	RoleDepartmentTree DepartmentPermissionTreeData
	RoleParents        []model.Role
	RoleOptions        []model.Role
	DepartmentOptions  []model.Department
	ApplicationSettingsProjects map[int64]bool
}

type ApplicationSettingsPageData struct {
	User        model.User
	UserInitial string
	MenuGroups  []MenuGroup
	Project     model.Project
	Permissions ResourcePermissions
	Error       string
}

type RegistrationProjectOption struct {
	Project     model.Project
	Permissions ResourcePermissions
}

type RegistrationPageData struct {
	User        model.User
	UserInitial string
	Title       string
	Description string
	Resource    string
	ProjectID   int64
	Projects    []RegistrationProjectOption
	Permissions ResourcePermissions
	MenuGroups  []MenuGroup
	Error       string
}

type ProjectMenusPageData struct {
	User                model.User
	UserInitial         string
	MenuGroups          []MenuGroup
	Projects            []model.Project
	ProjectID           int64
	SelectedProjectName string
	Permissions         ResourcePermissions
	Menus               []model.Menu
	ParentOptions       []model.Menu
	Query               string
	FormMode            string
	FormID              int64
	FormValues          map[string]string
	FormError           string
	Error               string
}

// resourceDisplay 执行资源，并保持调用方约定的输入、输出和错误边界。
func resourceDisplay(value any) string {
	if value == nil {
		return "—"
	}
	text := strings.TrimSpace(fmt.Sprint(value))
	if text == "" || text == "<nil>" {
		return "—"
	}
	return text
}

// resourceStatus 执行资源状态，并保持调用方约定的输入、输出和错误边界。
func resourceStatus(value any) (string, string) {
	text := strings.TrimSpace(strings.ToLower(fmt.Sprint(value)))
	if text == "0" || text == "true" {
		return "正常", "success"
	}
	return "停用", "neutral"
}

// resourceOptionSelected 判断资源选项，并保持调用方约定的输入、输出和错误边界。
func resourceOptionSelected(current, option string) bool {
	return strings.TrimSpace(current) == strings.TrimSpace(option)
}

// resourceMultiValueSelected 判断资源，并保持调用方约定的输入、输出和错误边界。
func resourceMultiValueSelected(current, option string) bool {
	for value := range strings.SplitSeq(current, ",") {
		if strings.TrimSpace(value) == strings.TrimSpace(option) {
			return true
		}
	}
	return false
}

// resourceNavClass 生成资源，并保持调用方约定的输入、输出和错误边界。
func resourceNavClass(path, resource string) string {
	if path == "/"+resource {
		return "resource-nav-link active"
	}
	return "resource-nav-link"
}

// registrationNavClass 生成登记，并保持调用方约定的输入、输出和错误边界。
func registrationNavClass(path, resource string) string {
	if path == "/registration/"+resource || strings.HasPrefix(path, "/registration/"+resource+"?") {
		return "resource-nav-link active"
	}
	return "resource-nav-link"
}

// resourcePath 生成资源，并保持调用方约定的输入、输出和错误边界。
func resourcePath(resource string) string {
	return "/" + resource
}

// resourcePagePath 生成资源页面，并保持调用方约定的输入、输出和错误边界。
func resourcePagePath(data ResourcePageData) string {
	path := resourcePath(data.Resource)
	if resourceUsesProjectScope(data.Resource) && data.ProjectID > 0 {
		path += "?project_id=" + strconv.FormatInt(data.ProjectID, 10)
	}
	if data.Resource == "dictionary-items" && data.DictionaryType != "" {
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		path += separator + "dict_type=" + url.QueryEscape(data.DictionaryType)
	}
	return path
}

// resourceFormPagePath 生成资源表单页面，并保持调用方约定的输入、输出和错误边界。
func resourceFormPagePath(data ResourcePageData, mode string) string {
	path := resourcePagePath(data)
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return path + separator + "form=" + mode
}

// resourceEditPathForData 构建资源数据，并保持调用方约定的输入、输出和错误边界。
func resourceEditPathForData(data ResourcePageData, id any) string {
	path := resourcePath(data.Resource) + "?form=edit&id=" + strconv.FormatInt(resourceID(id), 10)
	if resourceUsesProjectScope(data.Resource) && data.ProjectID > 0 {
		path += "&project_id=" + strconv.FormatInt(data.ProjectID, 10)
	}
	if data.Resource == "dictionary-items" && data.DictionaryType != "" {
		path += "&dict_type=" + url.QueryEscape(data.DictionaryType)
	}
	return path
}

// resourceDeletePathForData 构建资源数据，并保持调用方约定的输入、输出和错误边界。
func resourceDeletePathForData(data ResourcePageData, id any) string {
	path := resourceDeletePath(data.Resource, id)
	if resourceUsesProjectScope(data.Resource) && data.ProjectID > 0 {
		path += "?project_id=" + strconv.FormatInt(data.ProjectID, 10)
	}
	if data.Resource == "dictionary-items" && data.DictionaryType != "" {
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		path += separator + "dict_type=" + url.QueryEscape(data.DictionaryType)
	}
	return path
}

// resourceDictionaryItemsPath 生成资源字典，并保持调用方约定的输入、输出和错误边界。
func resourceDictionaryItemsPath(dictType any) string {
	value := strings.TrimSpace(fmt.Sprint(dictType))
	if value == "" || value == "<nil>" {
		return "/dictionary-items"
	}
	return "/dictionary-items?dict_type=" + url.QueryEscape(value)
}

// projectApplicationSettingsPath 生成项目应用设置页面地址。
func projectApplicationSettingsPath(projectID any) string {
	return "/project-applications?project_id=" + strconv.FormatInt(resourceID(projectID), 10)
}

// resourceProjectApplicationSettingsAllowed 判断当前项目是否可维护应用中心配置。
func resourceProjectApplicationSettingsAllowed(data ResourcePageData, row map[string]any) bool {
	if data.Resource != "projects" || data.ApplicationSettingsProjects == nil {
		return false
	}
	return data.ApplicationSettingsProjects[resourceID(row[resourceIDKey(data.Resource)])]
}

// resourceHasRowActions 执行资源操作，并保持调用方约定的输入、输出和错误边界。
func resourceHasRowActions(data ResourcePageData) bool {
	return data.Permissions.Update || data.Permissions.Delete || len(data.ApplicationSettingsProjects) > 0 || (data.Resource == "dictionaries" && data.RelatedPermissions.Read)
}

// resourceUsesProjectScope 执行资源数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func resourceUsesProjectScope(resource string) bool {
	return resource == "users" || resource == "roles" || resource == "departments" || resource == "medications"
}

// resourceRowManageable 判断资源，并保持调用方约定的输入、输出和错误边界。
func resourceRowManageable(resource string, row map[string]any) bool {
	if resource != "roles" {
		return true
	}
	value := strings.ToLower(strings.TrimSpace(fmt.Sprint(row["_manageable"])))
	return value == "1" || value == "true"
}

// resourceDrawerClass 生成资源，并保持调用方约定的输入、输出和错误边界。
func resourceDrawerClass(data ResourcePageData) string {
	if data.Resource == "roles" {
		return "resource-drawer role-permission-drawer"
	}
	return "resource-drawer"
}

// businessPermissionActions 执行业务权限操作，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func businessPermissionActions() []PermissionAction {
	return []PermissionAction{
		{Label: "查询", Bit: 0, Value: 1 << 0},
		{Label: "新增", Bit: 1, Value: 1 << 1},
		{Label: "修改", Bit: 2, Value: 1 << 2},
		{Label: "删除", Bit: 3, Value: 1 << 3},
		{Label: "导出", Bit: 4, Value: 1 << 4},
		{Label: "导入", Bit: 5, Value: 1 << 5},
		{Label: "审核", Bit: 6, Value: 1 << 6},
	}
}

// permissionActionSelected 判断权限操作，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func permissionActionSelected(mask uint64, action PermissionAction) bool {
	return mask&action.Value != 0
}

// permissionActionAvailable 判断权限操作可用，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func permissionActionAvailable(data MenuPermissionTreeData, menuID int64, action PermissionAction) bool {
	if data.Available == nil {
		return true
	}
	return data.Available[menuID]&action.Value != 0
}

// menuPermissionSelected 判断菜单权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func menuPermissionSelected(data MenuPermissionTreeData, menuID int64) bool {
	_, selected := data.Selected[menuID]
	return selected
}

// menuPermissionMask 执行菜单权限位掩码，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func menuPermissionMask(data MenuPermissionTreeData, menuID int64) uint64 {
	return data.Selected[menuID]
}

// departmentPermissionSelected 判断部门权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func departmentPermissionSelected(data DepartmentPermissionTreeData, departmentID int64) bool {
	return data.Selected[departmentID]
}

// departmentPermissionAvailable 判断部门权限可用，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func departmentPermissionAvailable(data DepartmentPermissionTreeData, departmentID int64) bool {
	return data.Available == nil || data.Available[departmentID]
}

// BuildMenuPermissionTree 构建菜单权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func BuildMenuPermissionTree(menus []model.Menu, selected map[int64]uint64) MenuPermissionTreeData {
	if selected == nil {
		selected = make(map[int64]uint64)
	}
	byParent := make(map[int64][]model.Menu)
	known := make(map[int64]bool, len(menus))
	for _, menu := range menus {
		known[menu.ID] = true
	}
	for _, menu := range menus {
		parentID := menu.ParentID
		if parentID != 0 && !known[parentID] {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], menu)
	}
	visited := make(map[int64]bool, len(menus))
	var build func(int64) []MenuPermissionNode
	build = func(parentID int64) []MenuPermissionNode {
		nodes := make([]MenuPermissionNode, 0, len(byParent[parentID]))
		for _, menu := range byParent[parentID] {
			if visited[menu.ID] {
				continue
			}
			visited[menu.ID] = true
			nodes = append(nodes, MenuPermissionNode{Menu: menu, Children: build(menu.ID)})
		}
		return nodes
	}
	nodes := build(0)
	for _, menu := range menus {
		if !visited[menu.ID] {
			visited[menu.ID] = true
			nodes = append(nodes, MenuPermissionNode{Menu: menu, Children: build(menu.ID)})
		}
	}
	return MenuPermissionTreeData{Nodes: nodes, Selected: selected}
}

// BuildDepartmentPermissionTree 构建部门权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func BuildDepartmentPermissionTree(departments []model.Department, selected map[int64]bool) DepartmentPermissionTreeData {
	if selected == nil {
		selected = make(map[int64]bool)
	}
	byParent := make(map[int64][]model.Department)
	known := make(map[int64]bool, len(departments))
	for _, department := range departments {
		known[department.ID] = true
	}
	for _, department := range departments {
		parentID := department.ParentID
		if parentID != 0 && !known[parentID] {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], department)
	}
	visited := make(map[int64]bool, len(departments))
	var build func(int64) []DepartmentPermissionNode
	build = func(parentID int64) []DepartmentPermissionNode {
		nodes := make([]DepartmentPermissionNode, 0, len(byParent[parentID]))
		for _, department := range byParent[parentID] {
			if visited[department.ID] {
				continue
			}
			visited[department.ID] = true
			nodes = append(nodes, DepartmentPermissionNode{Department: department, Children: build(department.ID)})
		}
		return nodes
	}
	return DepartmentPermissionTreeData{Nodes: build(0), Selected: selected}
}

// BuildDepartmentSelectTree 构建部门，并保持调用方约定的输入、输出和错误边界。
func BuildDepartmentSelectTree(departments []model.Department, excludedID int64) []DepartmentSelectNode {
	byParent := make(map[int64][]model.Department)
	known := make(map[int64]bool, len(departments))
	for _, department := range departments {
		known[department.ID] = true
	}
	for _, department := range departments {
		parentID := department.ParentID
		if parentID != 0 && !known[parentID] {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], department)
	}
	blocked := make(map[int64]bool)
	var blockSubtree func(int64)
	blockSubtree = func(parentID int64) {
		for _, department := range byParent[parentID] {
			if blocked[department.ID] {
				continue
			}
			blocked[department.ID] = true
			blockSubtree(department.ID)
		}
	}
	if excludedID > 0 {
		blocked[excludedID] = true
		blockSubtree(excludedID)
	}
	visited := make(map[int64]bool, len(departments))
	var build func(int64, int) []DepartmentSelectNode
	build = func(parentID int64, depth int) []DepartmentSelectNode {
		nodes := make([]DepartmentSelectNode, 0, len(byParent[parentID]))
		for _, department := range byParent[parentID] {
			if blocked[department.ID] || visited[department.ID] {
				continue
			}
			visited[department.ID] = true
			node := DepartmentSelectNode{Department: department, Depth: depth}
			if depth < 3 {
				node.Children = build(department.ID, depth+1)
			} else {
				blockSubtree(department.ID)
			}
			nodes = append(nodes, node)
		}
		return nodes
	}
	nodes := build(0, 1)
	for _, department := range departments {
		if blocked[department.ID] || visited[department.ID] {
			continue
		}
		visited[department.ID] = true
		nodes = append(nodes, DepartmentSelectNode{Department: department, Depth: 1, Children: build(department.ID, 2)})
	}
	return nodes
}

// BuildMenuSelectTree 构建菜单，并保持调用方约定的输入、输出和错误边界。
func BuildMenuSelectTree(menus []model.Menu, excludedID int64) []MenuSelectNode {
	byParent := make(map[int64][]model.Menu)
	known := make(map[int64]bool, len(menus))
	for _, menu := range menus {
		known[menu.ID] = true
	}
	for _, menu := range menus {
		parentID := menu.ParentID
		if parentID != 0 && !known[parentID] {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], menu)
	}

	blocked := make(map[int64]bool)
	var blockSubtree func(int64)
	blockSubtree = func(parentID int64) {
		for _, menu := range byParent[parentID] {
			if blocked[menu.ID] {
				continue
			}
			blocked[menu.ID] = true
			blockSubtree(menu.ID)
		}
	}
	if excludedID > 0 {
		blocked[excludedID] = true
		blockSubtree(excludedID)
	}

	visited := make(map[int64]bool, len(menus))
	var build func(int64) []MenuSelectNode
	build = func(parentID int64) []MenuSelectNode {
		nodes := make([]MenuSelectNode, 0, len(byParent[parentID]))
		for _, menu := range byParent[parentID] {
			if blocked[menu.ID] || visited[menu.ID] {
				continue
			}
			visited[menu.ID] = true
			nodes = append(nodes, MenuSelectNode{Menu: menu, Children: build(menu.ID)})
		}
		return nodes
	}

	nodes := build(0)
	for _, menu := range menus {
		if blocked[menu.ID] || visited[menu.ID] {
			continue
		}
		visited[menu.ID] = true
		nodes = append(nodes, MenuSelectNode{Menu: menu, Children: build(menu.ID)})
	}
	return nodes
}

// BuildDepartmentTableTree 构建部门表格，并保持调用方约定的输入、输出和错误边界。
func BuildDepartmentTableTree(rows []map[string]any) []DepartmentTableNode {
	known := make(map[int64]bool, len(rows))
	for _, row := range rows {
		if id := resourceID(row["dept_id"]); id > 0 {
			known[id] = true
		}
	}
	byParent := make(map[int64][]map[string]any)
	for _, row := range rows {
		id := resourceID(row["dept_id"])
		if id <= 0 {
			continue
		}
		parentID := resourceID(row["parent_id"])
		if parentID == id || !known[parentID] {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], row)
	}

	visited := make(map[int64]bool, len(rows))
	var build func(int64, int, []int64) []DepartmentTableNode
	build = func(parentID int64, depth int, ancestors []int64) []DepartmentTableNode {
		nodes := make([]DepartmentTableNode, 0, len(byParent[parentID]))
		for _, row := range byParent[parentID] {
			id := resourceID(row["dept_id"])
			if visited[id] {
				continue
			}
			visited[id] = true
			nodeAncestors := append([]int64(nil), ancestors...)
			childAncestors := append(append([]int64(nil), ancestors...), id)
			nodes = append(nodes, DepartmentTableNode{
				Row:         row,
				ID:          id,
				Depth:       depth,
				AncestorIDs: nodeAncestors,
				Children:    build(id, depth+1, childAncestors),
			})
		}
		return nodes
	}

	nodes := build(0, 1, nil)
	for _, row := range rows {
		id := resourceID(row["dept_id"])
		if id <= 0 || visited[id] {
			continue
		}
		visited[id] = true
		nodes = append(nodes, DepartmentTableNode{
			Row:      row,
			ID:       id,
			Depth:    1,
			Children: build(id, 2, []int64{id}),
		})
	}
	return nodes
}

// departmentTableAlpineData 构建部门表格数据，并保持调用方约定的输入、输出和错误边界。
func departmentTableAlpineData(rows []map[string]any) string {
	open := make(map[string]bool)
	var visit func([]DepartmentTableNode)
	visit = func(nodes []DepartmentTableNode) {
		for _, node := range nodes {
			if len(node.Children) > 0 {
				open[strconv.FormatInt(node.ID, 10)] = true
			}
			visit(node.Children)
		}
	}
	visit(BuildDepartmentTableTree(rows))
	encoded, _ := json.Marshal(map[string]any{"open": open})
	return string(encoded)
}

// departmentTableVisibility 执行部门表格，并保持调用方约定的输入、输出和错误边界。
func departmentTableVisibility(node DepartmentTableNode) string {
	if len(node.AncestorIDs) == 0 {
		return "true"
	}
	expressions := make([]string, 0, len(node.AncestorIDs))
	for _, id := range node.AncestorIDs {
		expressions = append(expressions, fmt.Sprintf("open[%d]", id))
	}
	return strings.Join(expressions, " && ")
}

// departmentTreeSelectData 构建部门数据，并保持调用方约定的输入、输出和错误边界。
func departmentTreeSelectData(data ResourcePageData) string {
	selected := strings.TrimSpace(data.FormValues["parentId"])
	if selected == "" {
		selected = "0"
	}
	label := "无上级部门（一级部门）"
	for _, department := range data.DepartmentOptions {
		if strconv.FormatInt(department.ID, 10) == selected {
			label = department.Name
			break
		}
	}
	encoded, _ := json.Marshal(map[string]any{"open": false, "selected": selected, "label": label})
	return string(encoded)
}

// departmentSelectAction 执行部门操作，并保持调用方约定的输入、输出和错误边界。
func departmentSelectAction(department model.Department) string {
	return fmt.Sprintf("selected = '%d'; label = %s; open = false", department.ID, strconv.Quote(department.Name))
}

// resourceCreatePath 生成资源新增，并保持调用方约定的输入、输出和错误边界。
func resourceCreatePath(resource string) string {
	return resourcePath(resource) + "/create"
}

// resourceUpdatePath 生成资源更新，并保持调用方约定的输入、输出和错误边界。
func resourceUpdatePath(resource string, id any) string {
	return resourcePath(resource) + "/" + strconv.FormatInt(resourceID(id), 10) + "/update"
}

// resourceDeletePath 生成资源，并保持调用方约定的输入、输出和错误边界。
func resourceDeletePath(resource string, id any) string {
	return resourcePath(resource) + "/" + strconv.FormatInt(resourceID(id), 10) + "/delete"
}

// resourceFormAction 执行资源表单操作，并保持调用方约定的输入、输出和错误边界。
func resourceFormAction(data ResourcePageData) string {
	path := ""
	if data.FormMode == "create" {
		path = resourceCreatePath(data.Resource)
	} else {
		path = resourceUpdatePath(data.Resource, data.FormID)
	}
	if data.Resource == "dictionary-items" && data.DictionaryType != "" {
		path += "?dict_type=" + url.QueryEscape(data.DictionaryType)
	}
	return path
}

// projectMenuProjectID 执行菜单标识，并保持调用方约定的输入、输出和错误边界。
func projectMenuProjectID(id int64) string {
	return strconv.FormatInt(id, 10)
}

// projectMenuPath 生成菜单，并保持调用方约定的输入、输出和错误边界。
func projectMenuPath(projectID int64) string {
	return "/project-menus?project_id=" + projectMenuProjectID(projectID)
}

// projectMenuCreatePath 生成菜单新增，并保持调用方约定的输入、输出和错误边界。
func projectMenuCreatePath(projectID int64) string {
	return "/project-menus/" + projectMenuProjectID(projectID) + "/create"
}

// projectMenuEditPath 生成菜单，并保持调用方约定的输入、输出和错误边界。
func projectMenuEditPath(projectID, menuID int64) string {
	return projectMenuPath(projectID) + "&form=edit&id=" + strconv.FormatInt(menuID, 10)
}

// projectMenuUpdatePath 生成菜单更新，并保持调用方约定的输入、输出和错误边界。
func projectMenuUpdatePath(projectID, menuID int64) string {
	return "/project-menus/" + projectMenuProjectID(projectID) + "/" + strconv.FormatInt(menuID, 10) + "/update"
}

// projectMenuDeletePath 生成菜单，并保持调用方约定的输入、输出和错误边界。
func projectMenuDeletePath(projectID, menuID int64) string {
	return "/project-menus/" + projectMenuProjectID(projectID) + "/" + strconv.FormatInt(menuID, 10) + "/delete"
}

// projectMenuFormAction 执行菜单表单操作，并保持调用方约定的输入、输出和错误边界。
func projectMenuFormAction(data ProjectMenusPageData) string {
	if data.FormMode == "create" {
		return projectMenuCreatePath(data.ProjectID)
	}
	return projectMenuUpdatePath(data.ProjectID, data.FormID)
}

// projectMenuTypeLabel 生成菜单标签，并保持调用方约定的输入、输出和错误边界。
func projectMenuTypeLabel(menuType string) string {
	switch strings.ToUpper(strings.TrimSpace(menuType)) {
	case "M":
		return "目录"
	case "F":
		return "按钮"
	default:
		return "菜单"
	}
}

// projectMenuStatusLabel 生成菜单状态标签，并保持调用方约定的输入、输出和错误边界。
func projectMenuStatusLabel(status string) string {
	if strings.TrimSpace(status) == "1" {
		return "停用"
	}
	return "启用"
}

// projectMenuStatusTone 执行菜单状态，并保持调用方约定的输入、输出和错误边界。
func projectMenuStatusTone(status string) string {
	if strings.TrimSpace(status) == "1" {
		return "neutral"
	}
	return "success"
}

// projectMenuVisibleLabel 生成菜单可见标签，并保持调用方约定的输入、输出和错误边界。
func projectMenuVisibleLabel(visible string) string {
	if strings.TrimSpace(visible) == "1" {
		return "隐藏"
	}
	return "显示"
}

// projectMenuNameClass 生成菜单，并保持调用方约定的输入、输出和错误边界。
func projectMenuNameClass(menu model.Menu) string {
	if menu.ParentID > 0 {
		return "project-menu-name is-child"
	}
	return "project-menu-name"
}

// projectMenuParentLabel 生成菜单标签，并保持调用方约定的输入、输出和错误边界。
func projectMenuParentLabel(menu model.Menu) string {
	if menu.ParentID == 0 {
		return "根菜单"
	}
	return "父级 #" + strconv.FormatInt(menu.ParentID, 10)
}

// resourceID 执行资源标识，并保持调用方约定的输入、输出和错误边界。
func resourceID(value any) int64 {
	parsed, _ := strconv.ParseInt(fmt.Sprint(value), 10, 64)
	return parsed
}

// resourceStatusText 执行资源状态，并保持调用方约定的输入、输出和错误边界。
func resourceStatusText(key string, value any) string {
	if key == "enabled" {
		text := strings.ToLower(strings.TrimSpace(fmt.Sprint(value)))
		if text == "1" || text == "true" {
			return "启用"
		}
		return "停用"
	}
	text, _ := resourceStatus(value)
	return text
}

// resourceStatusTone 执行资源状态，并保持调用方约定的输入、输出和错误边界。
func resourceStatusTone(key string, value any) string {
	if key == "enabled" {
		text := strings.ToLower(strings.TrimSpace(fmt.Sprint(value)))
		if text == "1" || text == "true" {
			return "success"
		}
		return "neutral"
	}
	_, tone := resourceStatus(value)
	return tone
}

// resourceEmptyTitle 生成资源，并保持调用方约定的输入、输出和错误边界。
func resourceEmptyTitle(data ResourcePageData) string {
	if data.Query != "" {
		return "没有匹配记录"
	}
	if data.Resource == "dictionary-items" {
		return "暂无字典数据"
	}
	return "暂无" + resourceEntityLabel(data) + "数据"
}

// resourceEmptyDescription 生成资源，并保持调用方约定的输入、输出和错误边界。
func resourceEmptyDescription(data ResourcePageData) string {
	if data.Query != "" {
		return "换一个关键词试试。"
	}
	return "创建第一条" + resourceEntityLabel(data) + "记录，数据会出现在这里。"
}

// resourceEntityLabel 生成资源标签，并保持调用方约定的输入、输出和错误边界。
func resourceEntityLabel(data ResourcePageData) string {
	if data.Resource == "campuses" {
		return "院区"
	}
	if data.Resource == "projects" {
		return "项目"
	}
	if data.Resource == "users" {
		return "用户"
	}
	if data.Resource == "medications" {
		return "药品"
	}
	return data.Title
}

// resourceFormEyebrow 执行资源表单，并保持调用方约定的输入、输出和错误边界。
func resourceFormEyebrow(data ResourcePageData) string {
	if data.FormMode == "create" {
		return "NEW RESOURCE"
	}
	return "EDIT RESOURCE"
}

// resourceFormHeading 生成资源表单，并保持调用方约定的输入、输出和错误边界。
func resourceFormHeading(data ResourcePageData) string {
	if data.FormMode == "create" {
		return "新增" + resourceEntityLabel(data)
	}
	return "编辑" + resourceEntityLabel(data)
}
