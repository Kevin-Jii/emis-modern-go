package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"emis-desktop/internal/api"
	"emis-desktop/internal/loading"
	"github.com/egoist/mygo/ui"
)

func (a *app) platformAdminView(c *ui.Context) {
	ui.Row(c).Fill().Background(portalBG).TextColor(portalInk).Children(func() {
		a.platformSidebar(c)
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			ui.Row(c).FillWidth().Height(76).Padding(0, 32).AlignItems(ui.Center).Justify(ui.SpaceBetween).BorderWidth(0, 0, 1, 0).BorderColor(portalLine).Background(portalHeader).Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, "身份平台  /  "+a.activeMenu.GroupName).FontSize(10).TextColor(portalMuted)
					ui.Text(c, a.activeMenu.Name).FontSize(20).Bold()
				})
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "● 认证服务在线").FontSize(11).TextColor(portalCyan)
					a.themeToggle(c)
					if ui.Button(c, "返回工作台").Clicked() {
						a.closePlatformMenu()
					}
				})
			})
			ui.Column(c).Grow(1).FillWidth().Padding(28, 32).Gap(18).Children(func() {
				ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Gap(5).Children(func() {
						ui.Text(c, a.activeMenu.Name).FontSize(26).Bold()
						ui.Text(c, nativePageDescription(a.activeMenu.Path)).FontSize(12).TextColor(portalMuted)
					})
					ui.Text(c, "原生平台管理").FontSize(11).TextColor(portalCyan).Padding(7, 10).Border(1, portalLine).Radius(5)
				})
				if a.activeMenu.Path == "/projects" {
					a.projectsAdminView(c)
				} else if a.activeMenu.Path == "/project-menus" {
					a.projectMenusAdminView(c)
				} else if a.activeMenu.Path == "/users" {
					a.usersAdminView(c)
				} else if a.activeMenu.Path == "/departments" {
					a.departmentsAdminView(c)
				} else if a.activeMenu.Path == "/roles" {
					a.rolesAdminView(c)
				} else if a.activeMenu.Path == "/medications" {
					a.medicationsAdminView(c)
				} else if knowledgeDictionaryResource(a.activeMenu.Path) != "" {
					a.knowledgeDictionaryAdminView(c)
				} else if a.activeMenu.Path == "/knowledge-base" {
					a.knowledgeBaseAdminView(c)
				} else if a.activeMenu.Path == "/files" {
					a.platformFilesAdminView(c)
				} else if resource := adminResourceForPath(a.activeMenu.Path); resource != "" {
					a.adminResourceView(c, resource)
				} else {
					a.adminMigrationPlaceholder(c)
				}
			})
		})
	})
}

type projectMenuTreeNode struct {
	Menu  api.ProjectMenu
	Depth int
}

func projectMenuTree(menus []api.ProjectMenu) []projectMenuTreeNode {
	byParent := make(map[int64][]api.ProjectMenu)
	known := make(map[int64]bool, len(menus))
	for _, menu := range menus {
		known[menu.ID] = true
	}
	for _, menu := range menus {
		parentID := menu.ParentID
		if parentID == menu.ID || (parentID > 0 && !known[parentID]) {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], menu)
	}
	for parentID := range byParent {
		sort.SliceStable(byParent[parentID], func(i, j int) bool {
			if byParent[parentID][i].Order != byParent[parentID][j].Order {
				return byParent[parentID][i].Order < byParent[parentID][j].Order
			}
			return byParent[parentID][i].ID < byParent[parentID][j].ID
		})
	}
	result := make([]projectMenuTreeNode, 0, len(menus))
	visited := make(map[int64]bool, len(menus))
	var walk func(int64, int)
	walk = func(parentID int64, depth int) {
		for _, menu := range byParent[parentID] {
			if visited[menu.ID] {
				continue
			}
			visited[menu.ID] = true
			result = append(result, projectMenuTreeNode{Menu: menu, Depth: depth})
			walk(menu.ID, depth+1)
		}
	}
	walk(0, 0)
	// 防御历史循环数据：仍展示未遍历节点，但绝不递归死循环。
	remaining := append([]api.ProjectMenu(nil), menus...)
	sort.SliceStable(remaining, func(i, j int) bool { return remaining[i].ID < remaining[j].ID })
	for _, menu := range remaining {
		if !visited[menu.ID] {
			walk(menu.ParentID, 0)
			if !visited[menu.ID] {
				result = append(result, projectMenuTreeNode{Menu: menu})
				visited[menu.ID] = true
				walk(menu.ID, 1)
			}
		}
	}
	return result
}

func projectMenuHasChildren(menus []api.ProjectMenu) map[int64]bool {
	has := map[int64]bool{}
	tree := projectMenuTree(menus)
	for i, node := range tree {
		if i+1 < len(tree) && tree[i+1].Depth == node.Depth+1 {
			has[node.Menu.ID] = true
		}
	}
	return has
}

func projectMenuVisibleTree(menus []api.ProjectMenu, collapsed map[int64]bool) []projectMenuTreeNode {
	tree := projectMenuTree(menus)
	visible := make([]projectMenuTreeNode, 0, len(tree))
	skipDepth := -1
	for _, node := range tree {
		if skipDepth >= 0 {
			if node.Depth > skipDepth {
				continue
			}
			skipDepth = -1
		}
		visible = append(visible, node)
		if collapsed[node.Menu.ID] {
			skipDepth = node.Depth
		}
	}
	return visible
}

func projectMenuTypeLabel(code string) string {
	switch code {
	case "M":
		return "目录（M）"
	case "F":
		return "按钮（F）"
	default:
		return "菜单（C）"
	}
}

func projectMenuTypeCode(label string) string {
	switch label {
	case "目录（M）", "M":
		return "M"
	case "按钮（F）", "F":
		return "F"
	case "菜单（C）", "C":
		return "C"
	default:
		return ""
	}
}

func projectMenuTypeName(code string) string {
	switch code {
	case "M":
		return "目录"
	case "F":
		return "按钮"
	default:
		return "菜单"
	}
}

func projectMenuParentCandidates(menus []api.ProjectMenu, editingID int64) []projectMenuTreeNode {
	excluded := map[int64]bool{}
	if editingID > 0 {
		excluded = projectMenuDescendants(menus, editingID)
	}
	result := make([]projectMenuTreeNode, 0, len(menus))
	for _, node := range projectMenuTree(menus) {
		if !excluded[node.Menu.ID] && node.Menu.MenuType != "F" {
			result = append(result, node)
		}
	}
	return result
}

func projectMenuDescendants(menus []api.ProjectMenu, menuID int64) map[int64]bool {
	children := make(map[int64][]int64)
	for _, menu := range menus {
		children[menu.ParentID] = append(children[menu.ParentID], menu.ID)
	}
	result := map[int64]bool{menuID: true}
	queue := append([]int64(nil), children[menuID]...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if result[id] {
			continue
		}
		result[id] = true
		queue = append(queue, children[id]...)
	}
	return result
}

func (a *app) projectMenusAdminView(c *ui.Context) {
	labels := make([]string, 0, len(a.projects))
	for _, project := range a.projects {
		labels = append(labels, strconv.FormatInt(project.ID, 10)+"  "+project.Name)
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		if len(labels) > 0 {
			ui.Select(c.Key("menu-project"), &a.menuProjectSelection, labels).Label("所属项目").Width(280)
		}
		if ui.Button(c, "刷新").Disabled(a.menuLoading).Clicked() {
			a.loadProjectMenusAdmin()
		}
		ui.Text(c, fmt.Sprintf("共 %d 个节点", len(a.menuOptions.Menus))).FontSize(11).TextColor(portalMuted)
		ui.Spacer(c)
		if a.menuOptions.Permissions.Create && a.menuProjectID > 0 && ui.PrimaryButton(c, "新增菜单").Clicked() {
			a.openProjectMenuForm(nil)
		}
	})
	a.projectMenuDialog(c)
	a.projectMenuDeleteDialog(c)
	if a.menuProjectSelection != "" && a.menuProjectID > 0 {
		a.selectMenuProject(a.menuProjectSelection)
	}
	if a.menuLoading {
		loading.Inline(c, "正在加载项目菜单…")
		return
	}
	if a.menuError != "" {
		ui.Text(c, a.menuError).TextColor(loginDanger)
		return
	}
	if len(a.menuOptions.Menus) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "暂无项目菜单").FontSize(18).Bold() })
		return
	}
	hasChildren := projectMenuHasChildren(a.menuOptions.Menus)
	adminTable(c, "project-menus-scroll", func() {
		styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Sticky().Top(0).Children(func() {
			for _, value := range []string{"菜单名称", "类型", "模块", "路径", "状态", "操作"} {
				ui.Text(c, value).Width(180).SingleLine().Bold().TextColor(portalCyan)
			}
		})
		for _, node := range projectMenuVisibleTree(a.menuOptions.Menus, a.menuCollapsed) {
			menu := node.Menu
			indent := strings.Repeat("　", node.Depth)
			if node.Depth > 0 {
				indent += "└ "
			}
			styledTableRow(ui.Row(c).FillWidth().Padding(9, 12).Gap(12), false).Children(func() {
				ui.Row(c).Width(180).Gap(4).AlignItems(ui.Center).Children(func() {
					if hasChildren[menu.ID] {
						fold := "▼"
						if a.menuCollapsed[menu.ID] {
							fold = "▶"
						}
						if ui.Button(c.Key("menu-fold-"+strconv.FormatInt(menu.ID, 10)), fold).Clicked() {
							a.toggleProjectMenuCollapsed(menu.ID)
						}
					}
					ui.Text(c, indent+menu.Name).Grow(1).SingleLine()
				})
				ui.Text(c, projectMenuTypeName(menu.MenuType)).Width(50)
				ui.Text(c, menu.ModuleCode).Width(130).SingleLine()
				ui.Text(c, menu.Path).Width(180).SingleLine()
				ui.Text(c, menu.Status+" / "+menu.Visible).Width(90)
				ui.Row(c).Gap(6).Children(func() {
					if a.menuOptions.Permissions.Update && ui.Button(c.Key("menu-edit-"+strconv.FormatInt(menu.ID, 10)), "编辑").Clicked() {
						a.openProjectMenuForm(&menu)
					}
					if a.menuOptions.Permissions.Delete && ui.Button(c.Key("menu-delete-"+strconv.FormatInt(menu.ID, 10)), "删除").Clicked() {
						a.requestProjectMenuDelete(menu)
					}
				})
			})
		}
	})
}

func (a *app) projectMenuDialog(c *ui.Context) {
	ui.Modal(c, &a.menuFormOpen, func() {
		ui.Scroll(c.Key("project-menu-form-scroll")).Width(620).MaxHeight(560).Children(func() {
			ui.Column(c).Width(620).Gap(10).Padding(4, 2).Children(func() {
				title := "新增菜单"
				if a.menuEditingID > 0 {
					title = "编辑菜单"
				}
				ui.Text(c, title).FontSize(20).Bold()
				ui.Text(c, "按类型填写对应字段；完整权限码由后端按“项目 ID : 模块编码 : 权限位/按钮编码”生成。").FontSize(11).TextColor(portalMuted)
				ui.TextInput(c.Key("menu-name"), &a.menuName).Label("菜单名称").Placeholder("例如：患者列表").FillWidth()
				parents := []string{"无（根节点）"}
				for _, node := range projectMenuParentCandidates(a.menuOptions.Menus, a.menuEditingID) {
					parents = append(parents, strings.Repeat("　", node.Depth)+menuFormParentLabel(node.Menu))
				}
				ui.Select(c.Key("menu-parent"), &a.menuParent, parents).Label("上级菜单").FillWidth()
				typeLabel := projectMenuTypeLabel(a.menuType)
				ui.Row(c).Gap(10).Children(func() {
					ui.Select(c.Key("menu-type"), &typeLabel, []string{"目录（M）", "菜单（C）", "按钮（F）"}).Label("类型").Grow(1)
					ui.TextInput(c.Key("menu-module"), &a.menuModule).Label("模块编码").Placeholder("例如：PATIENT").Grow(1)
				})
				if code := projectMenuTypeCode(typeLabel); code != "" {
					a.menuType = code
				}
				ui.Text(c, "目录用于分组，菜单对应页面路由，按钮对应权限动作。").FontSize(11).TextColor(portalMuted)
				if a.menuType == "F" {
					ui.TextInput(c.Key("menu-action"), &a.menuAction).Label("自定义动作编码").Placeholder("按钮类型，例如：PRINT").FillWidth()
				}
				ui.Row(c).Gap(10).Children(func() {
					ui.TextInput(c.Key("menu-path"), &a.menuPath).Label("路径").Placeholder("例如：patients").Grow(1)
					ui.TextInput(c.Key("menu-component"), &a.menuComponent).Label("组件").Placeholder("例如：menu-patient/list").Grow(1)
				})
				ui.Row(c).Gap(10).Children(func() {
					ui.TextInput(c.Key("menu-icon"), &a.menuIcon).Label("图标").Placeholder("可选，例如：User").Grow(1)
					ui.TextInput(c.Key("menu-order"), &a.menuOrder).Label("排序").Placeholder("数字越小越靠前，例如：10").Grow(1)
				})
				ui.Row(c).Gap(10).Children(func() {
					ui.Select(c.Key("menu-visible"), &a.menuVisible, []string{"显示", "隐藏"}).Label("可见性").Grow(1)
					ui.Select(c.Key("menu-status"), &a.menuStatus, []string{"正常", "停用"}).Label("状态").Grow(1)
				})
				if a.menuError != "" {
					ui.Text(c, a.menuError).TextColor(loginDanger)
				}
				ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
					if ui.Button(c, "取消").Clicked() {
						a.menuFormOpen = false
					}
					if ui.PrimaryButton(c, "保存菜单").Disabled(a.menuLoading).Clicked() {
						a.submitProjectMenu()
					}
				})
			})
		})
	})
}

func (a *app) projectMenuDeleteDialog(c *ui.Context) {
	ui.Modal(c, &a.menuDeleteOpen, func() {
		ui.Column(c).Width(440).Gap(12).Children(func() {
			ui.Text(c, "删除菜单").FontSize(20).Bold()
			ui.Text(c, "确认删除“"+a.menuDeleteLabel+"”？含子节点的菜单将被服务端拒绝。").TextColor(portalMuted)
			if a.menuError != "" {
				ui.Text(c, a.menuError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.menuDeleteOpen = false
				}
				if ui.PrimaryButton(c, "确认删除").Disabled(a.menuLoading).Clicked() {
					a.confirmProjectMenuDelete()
				}
			})
		})
	})
}

func (a *app) adminMigrationPlaceholder(c *ui.Context) {
	ui.Column(c).Grow(1).FillWidth().Center().Gap(10).Border(1, portalLine).Radius(8).Children(func() {
		ui.Text(c, nativePageIcon(a.activeMenu.Path)).FontSize(34)
		ui.Text(c, a.activeMenu.Name+"正在迁移为原生页面").FontSize(18).Bold()
		ui.Text(c, "此入口已不再打开浏览器；列表、表单与权限交互将在这里完成。").FontSize(12).TextColor(portalMuted)
	})
}

func (a *app) adminResourceView(c *ui.Context, resource string) {
	if resource == "dictionaries" && a.dictionaryResource == "dictionary-items" {
		resource = "dictionary-items"
	}
	permission := a.adminResources[resource]
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		if resource == "dictionary-items" && ui.Button(c, "返回字典类型").Clicked() {
			a.closeDictionaryItems()
		}
		ui.TextInput(c.Key("admin-search"), &a.adminSearch).Placeholder("搜索当前列表").Width(300)
		if ui.Button(c, "刷新").Disabled(a.adminLoading).Clicked() {
			a.loadAdminResource(resource)
		}
		ui.Text(c, fmt.Sprintf("共 %d 条", a.adminTotal)).FontSize(11).TextColor(portalMuted)
		if resource == "dictionary-items" {
			ui.Text(c, "字典类型："+a.dictionarySelectedType).FontSize(11).TextColor(portalCyan)
		}
		ui.Spacer(c)
		switch {
		case resource == "configs" && permission.Permissions.Create:
			if ui.PrimaryButton(c, "新增配置").Clicked() {
				a.openConfigForm(nil)
			}
		case resource == "campuses" && permission.Permissions.Create:
			if ui.PrimaryButton(c, "新增院区").Clicked() {
				a.openCampusForm(nil)
			}
		case resource == "dictionaries" && permission.Permissions.Create:
			if ui.PrimaryButton(c, "新增字典").Clicked() {
				a.openDictionaryForm(resource, nil)
			}
		case resource == "dictionary-items" && permission.Permissions.Create:
			if ui.PrimaryButton(c, "新增字典数据").Clicked() {
				a.openDictionaryForm(resource, nil)
			}
		}
	})
	a.configDialog(c)
	a.campusDialog(c)
	a.dictionaryDialog(c)
	a.deleteConfirmDialog(c)
	if a.adminLoading {
		loading.Inline(c, "正在加载管理数据…")
		return
	}
	if a.adminError != "" {
		ui.Text(c, a.adminError).TextColor(loginDanger)
		return
	}
	rows := a.adminRows
	if resource == "dictionary-items" && a.dictionarySelectedType != "" {
		rows = filterDictionaryType(rows, a.dictionarySelectedType)
	}
	rows = filterAdminRows(rows, a.adminSearch)
	if len(rows) == 0 {
		ui.Column(c).Grow(1).Center().Gap(6).Children(func() {
			ui.Text(c, "暂无数据").FontSize(18).Bold()
			ui.Text(c, "调整搜索条件或刷新后重试").TextColor(portalMuted)
		})
		return
	}
	pageRows, pages := paginateAdminRows(rows, a.adminPage, a.adminPageSize)
	switch resource {
	case "logs":
		a.auditLogRows(c, pageRows)
	case "configs":
		a.configRows(c, pageRows, permission)
	case "campuses":
		a.campusRows(c, pageRows, permission)
	case "dictionaries", "dictionary-items":
		a.dictionaryRows(c, resource, pageRows, permission)
	default:
		a.genericAdminRows(c, pageRows)
	}
	a.adminPagination(c, pages)
}

func filterDictionaryType(rows []map[string]any, dictType string) []map[string]any {
	result := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if adminString(row["dict_type"]) == dictType {
			result = append(result, row)
		}
	}
	return result
}

func paginateAdminRows[T any](rows []T, page, size int) ([]T, int) {
	if size <= 0 {
		size = 10
	}
	pages := (len(rows) + size - 1) / size
	if pages < 1 {
		pages = 1
	}
	if page < 0 {
		page = 0
	}
	if page >= pages {
		page = pages - 1
	}
	start := page * size
	if start >= len(rows) {
		return nil, pages
	}
	end := start + size
	if end > len(rows) {
		end = len(rows)
	}
	return rows[start:end], pages
}

func (a *app) adminPagination(c *ui.Context, pages int) {
	if pages <= 1 {
		return
	}
	ui.Row(c).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Children(func() {
		if ui.Button(c, "上一页").Disabled(a.adminPage <= 0).Clicked() {
			a.adminPage--
		}
		ui.Text(c, fmt.Sprintf("%d / %d", a.adminPage+1, pages)).TextColor(portalMuted)
		if ui.Button(c, "下一页").Disabled(a.adminPage >= pages-1).Clicked() {
			a.adminPage++
		}
	})
}

func filterAdminRows(rows []map[string]any, query string) []map[string]any {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return rows
	}
	result := make([]map[string]any, 0)
	for _, row := range rows {
		for _, value := range row {
			if strings.Contains(strings.ToLower(fmt.Sprint(value)), query) {
				result = append(result, row)
				break
			}
		}
	}
	return result
}

func (a *app) auditLogRows(c *ui.Context, rows []map[string]any) {
	adminTable(c, "audit-logs-table", func() {
		a.adminRow(c, []string{"操作人", "模块", "动作", "请求路径", "时间"}, true)
		for _, row := range rows {
			a.adminRow(c, []string{adminString(row["username"]), adminString(row["module"]), adminString(row["action"]), adminString(row["path"]), adminString(row["create_time"])}, false)
		}
	})
}

func (a *app) configRows(c *ui.Context, rows []map[string]any, permission api.AdminResource) {
	adminTable(c, "configs-table", func() {
		a.adminRow(c, []string{"配置名称", "参数键", "参数值", "类型", "操作"}, true)
		for _, row := range rows {
			value := row
			styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Children(func() {
				for _, field := range []string{"config_name", "config_key", "config_value", "config_type"} {
					ui.Text(c, adminString(value[field])).Width(180).SingleLine()
				}
				ui.Row(c).Width(160).Gap(6).Children(func() {
					if permission.Permissions.Update && ui.Button(c.Key("edit-"+adminString(value["config_id"])), "编辑").Clicked() {
						a.openConfigForm(value)
					}
					if permission.Permissions.Delete && ui.Button(c.Key("delete-"+adminString(value["config_id"])), "删除").Clicked() {
						a.requestDelete("configs", adminInt64(value["config_id"]), adminString(value["config_name"]))
					}
				})
			})
		}
	})
}

func (a *app) campusRows(c *ui.Context, rows []map[string]any, permission api.AdminResource) {
	adminTable(c, "campuses-table", func() {
		a.adminRow(c, []string{"院区编码", "院区名称", "绑定项目", "项目名称", "状态", "操作"}, true)
		for _, row := range rows {
			value := row
			styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Children(func() {
				ui.Text(c, adminString(value["code"])).Width(150).SingleLine()
				ui.Text(c, adminString(value["name"])).Width(150).SingleLine()
				ui.Text(c, adminString(value["project_count"])).Width(150).SingleLine()
				ui.Text(c, adminString(value["project_names"])).Width(150).SingleLine()
				status := "停用"
				if adminBool(value["enabled"]) {
					status = "启用"
				}
				ui.Text(c, status).Width(150)
				ui.Row(c).Width(180).Gap(6).Children(func() {
					id := adminInt64(value["campus_id"])
					if permission.Permissions.Update && ui.Button(c.Key(fmt.Sprintf("campus-edit-%d", id)), "编辑").Clicked() {
						a.openCampusForm(value)
					}
					if permission.Permissions.Delete && ui.Button(c.Key(fmt.Sprintf("campus-delete-%d", id)), "删除").Clicked() {
						a.requestDelete("campuses", id, adminString(value["name"]))
					}
				})
			})
		}
	})
}

func (a *app) dictionaryRows(c *ui.Context, resource string, rows []map[string]any, permission api.AdminResource) {
	adminTable(c, resource+"-table", func() {
		if resource == "dictionaries" {
			a.adminRow(c, []string{"字典名称", "字典类型", "状态", "说明", "操作"}, true)
		} else {
			a.adminRow(c, []string{"排序", "标签", "值", "状态", "操作"}, true)
		}
		for _, row := range rows {
			value := row
			styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Children(func() {
				id, label := adminInt64(value["dict_id"]), adminString(value["dict_name"])
				if resource == "dictionaries" {
					ui.Text(c, label).Width(180).SingleLine()
					ui.Text(c, adminString(value["dict_type"])).Width(180).SingleLine()
					ui.Text(c, dictionaryStatusLabel(value["status"])).Width(180)
					ui.Text(c, adminString(value["remark"])).Width(180).SingleLine()
				} else {
					id, label = adminInt64(value["dict_code"]), adminString(value["dict_label"])
					ui.Text(c, adminString(value["dict_sort"])).Width(180).SingleLine()
					ui.Text(c, label).Width(180).SingleLine()
					ui.Text(c, adminString(value["dict_value"])).Width(180).SingleLine()
					ui.Text(c, dictionaryStatusLabel(value["status"])).Width(180)
				}
				ui.Row(c).Width(230).Gap(6).Children(func() {
					if resource == "dictionaries" && a.adminResources["dictionary-items"].Permissions.Read && ui.Button(c.Key(fmt.Sprintf("dictionary-items-%d", id)), "维护字典数据").Clicked() {
						a.openDictionaryItems(adminString(value["dict_type"]))
					}
					if permission.Permissions.Update && ui.Button(c.Key(fmt.Sprintf("dictionary-edit-%s-%d", resource, id)), "编辑").Clicked() {
						a.openDictionaryForm(resource, value)
					}
					if permission.Permissions.Delete && ui.Button(c.Key(fmt.Sprintf("dictionary-delete-%s-%d", resource, id)), "删除").Clicked() {
						a.requestDelete(resource, id, label)
					}
				})
			})
		}
	})
}

func (a *app) genericAdminRows(c *ui.Context, rows []map[string]any) {
	ui.Column(c).Grow(1).FillWidth().Gap(6).Children(func() {
		for _, row := range rows {
			ui.Text(c, fmt.Sprint(row)).FontSize(11).Padding(10, 12).Border(1, portalLine).Radius(4)
		}
	})
}
func adminTable(c *ui.Context, key string, body func()) {
	ui.Column(c).Grow(1).FillWidth().Background(portalBG).Children(func() {
		ui.Scroll(c.Key(key)).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(1).Background(portalLine).Padding(1).Children(body)
		})
	})
}

func (a *app) adminRow(c *ui.Context, values []string, header bool) {
	row := ui.Row(c).FillWidth().Padding(10, 12).Gap(12).Background(portalBG)
	if header {
		row.Sticky().Top(0)
	} else {
		row = styledTableRow(row, false)
	}
	row.Children(func() {
		for _, value := range values {
			text := ui.Text(c, value).Width(180).SingleLine()
			if header {
				text.Bold().TextColor(portalCyan)
			}
		}
	})
}

func (a *app) usersAdminView(c *ui.Context) {
	permission := a.adminResources["users"]
	if a.userProjectID > 0 {
		permission.Permissions = a.userOptions.Permissions
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		labels := make([]string, 0, len(a.projects))
		for _, project := range a.projects {
			labels = append(labels, project.Name+"（"+project.Code+"）")
		}
		ui.Select(c.Key("user-project"), &a.userProjectSelection, labels).Label("所属项目").Width(250)
		for _, project := range a.projects {
			if a.userProjectSelection == project.Name+"（"+project.Code+"）" && project.ID != a.userProjectID {
				a.selectUserProject(project.ID)
			}
		}
		ui.TextInput(c.Key("user-search"), &a.adminSearch).Placeholder("搜索工号、姓名、部门或联系方式").Width(300)
		if ui.Button(c, "刷新").Disabled(a.adminLoading).Clicked() {
			a.loadUsersAdmin()
		}
		ui.Text(c, fmt.Sprintf("共 %d 名用户", a.adminTotal)).FontSize(11).TextColor(portalMuted)
		ui.Spacer(c)
		if permission.Permissions.Create && a.userProjectID > 0 && ui.PrimaryButton(c, "新增用户").Clicked() {
			a.openUserForm(nil)
		}
	})
	a.userDialog(c)
	a.deleteConfirmDialog(c)
	if a.adminLoading {
		loading.Inline(c, "正在加载用户与授权选项…")
		return
	}
	if a.adminError != "" {
		ui.Text(c, a.adminError).TextColor(loginDanger)
		return
	}
	rows := filterAdminRows(a.adminRows, a.adminSearch)
	if len(a.projects) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "暂无可管理项目").FontSize(18).Bold() })
		return
	}
	if len(rows) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "当前项目暂无用户").FontSize(18).Bold() })
		return
	}
	pageRows, pages := paginateAdminRows(rows, a.adminPage, a.adminPageSize)
	adminTable(c, "users-table", func() {
		a.adminRow(c, []string{"工号", "姓名", "部门", "联系方式", "状态", "操作"}, true)
		for _, row := range pageRows {
			value := row
			styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Children(func() {
				ui.Text(c, adminString(value["employee_no"])).Width(180).SingleLine()
				ui.Text(c, adminString(value["real_name"])).Width(180).SingleLine()
				ui.Text(c, adminString(value["dept_name"])).Width(180).SingleLine()
				contact := strings.TrimSpace(adminString(value["phonenumber"]) + " " + adminString(value["email"]))
				ui.Text(c, contact).Width(180).SingleLine()
				ui.Text(c, dictionaryStatusLabel(value["status"])).Width(180)
				id := adminInt64(value["user_id"])
				ui.Row(c).Width(180).Gap(6).Children(func() {
					if permission.Permissions.Update && ui.Button(c.Key(fmt.Sprintf("user-edit-%d", id)), "编辑").Clicked() {
						a.openUserForm(value)
					}
					if permission.Permissions.Delete && ui.Button(c.Key(fmt.Sprintf("user-delete-%d", id)), "删除").Clicked() {
						a.requestDelete("users", id, adminString(value["real_name"])+"（"+adminString(value["employee_no"])+"）")
					}
				})
			})
		}
	})
	a.adminPagination(c, pages)
}

func (a *app) userDialog(c *ui.Context) {
	ui.Modal(c, &a.userFormOpen, func() {
		ui.Column(c).Width(560).Gap(12).Children(func() {
			title := "新增用户"
			if a.adminEditingID > 0 {
				title = "编辑用户"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.Text(c, "所属项目："+a.userProjectLabel(a.userProjectID)).FontSize(11).TextColor(portalCyan)
			ui.TextInput(c.Key("user-employee-no"), &a.userEmployeeNo).Label("工号").FillWidth()
			ui.TextInput(c.Key("user-real-name"), &a.userRealName).Label("姓名").FillWidth()
			departments := make([]string, 0, len(a.userOptions.Departments))
			for _, department := range a.userOptions.Departments {
				if department.Status == "0" || userDepartmentLabel(department) == a.userDepartment {
					departments = append(departments, userDepartmentLabel(department))
				}
			}
			ui.Select(c.Key("user-department"), &a.userDepartment, departments).Label("部门").FillWidth()
			ui.Text(c, "项目角色").FontSize(12).TextColor(portalMuted)
			if len(a.userOptions.Roles) == 0 {
				ui.Text(c, "当前项目暂无可分配角色").TextColor(portalMuted)
			} else {
				ui.Column(c).Gap(7).Padding(10, 12).Border(1, portalLine).Radius(5).Children(func() {
					for index, role := range a.userOptions.Roles {
						ui.Checkbox(c.Key(fmt.Sprintf("user-role-%d", role.ID)), &a.userRoleChecks[index], role.Name+"（"+role.Key+"）")
					}
				})
			}
			ui.TextInput(c.Key("user-phone"), &a.userPhone).Label("手机号码").FillWidth()
			ui.TextInput(c.Key("user-email"), &a.userEmail).Label("电子邮箱").FillWidth()
			ui.Select(c.Key("user-status"), &a.userStatus, []string{"正常", "停用"}).Label("状态")
			password := ui.TextInput(c.Key("user-password"), &a.userPassword).Label("密码").Password().FillWidth()
			if a.adminEditingID > 0 {
				password.Placeholder("留空则保留原密码")
			} else {
				password.Placeholder("新增用户必须设置初始密码")
			}
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.userPassword, a.userFormOpen = "", false
				}
				if ui.PrimaryButton(c, "保存用户").Disabled(a.adminLoading).Clicked() {
					a.submitUser()
				}
			})
		})
	})
}

type roleMenuNode struct {
	Option api.RoleMenuOption
	Depth  int
}

type roleDepartmentNode struct {
	Option api.RoleDepartmentOption
	Depth  int
}

func (a *app) knowledgeDictionaryAdminView(c *ui.Context) {
	title := knowledgeDictionaryTitle(a.activeMenu.Path)
	permission := a.knowledgeDictionaryPermissions
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		labels := make([]string, 0, len(a.projects))
		for _, project := range a.projects {
			labels = append(labels, project.Name+"（"+project.Code+"）")
		}
		ui.Select(c.Key("dictionary-project"), &a.knowledgeDictionaryProjectSelection, labels).Label("所属项目").Width(250)
		for _, project := range a.projects {
			if a.knowledgeDictionaryProjectSelection == project.Name+"（"+project.Code+"）" && project.ID != a.knowledgeDictionaryProjectID {
				a.selectKnowledgeDictionaryProject(project.ID)
			}
		}
		ui.TextInput(c.Key("dictionary-search"), &a.knowledgeDictionaryKeyword).Placeholder("搜索编码、名称、拼音码或五笔码").Width(260)
		ui.Select(c.Key("dictionary-status"), &a.knowledgeDictionaryStatusLabel, []string{"全部", "正常", "停用"}).Label("状态").Width(120)
		if mapped := knowledgeDictionaryStatusValue(a.knowledgeDictionaryStatusLabel); mapped != a.knowledgeDictionaryStatus {
			a.knowledgeDictionaryStatus = mapped
			a.knowledgeDictionaryPage = 1
			a.loadKnowledgeDictionaryAdmin()
		}
		if ui.Button(c, "查询").Disabled(a.adminLoading).Clicked() {
			a.knowledgeDictionaryPage = 1
			a.loadKnowledgeDictionaryAdmin()
		}
		if ui.Button(c, "刷新").Disabled(a.adminLoading).Clicked() {
			a.loadKnowledgeDictionaryAdmin()
		}
		ui.Spacer(c)
		if permission.Update && a.knowledgeDictionaryProjectID > 0 && ui.Button(c, "导入 Excel").Disabled(a.adminLoading).Clicked() {
			a.importKnowledgeDictionary()
		}
		if permission.Read && a.knowledgeDictionaryProjectID > 0 && ui.Button(c, "导出 Excel").Disabled(a.adminLoading).Clicked() {
			a.exportKnowledgeDictionary()
		}
		if permission.Create && a.knowledgeDictionaryProjectID > 0 && ui.PrimaryButton(c, "新增"+title).Clicked() {
			a.openKnowledgeDictionaryForm(nil)
		}
	})
	a.knowledgeDictionaryDialog(c)
	a.deleteConfirmDialog(c)
	if a.adminLoading && !a.knowledgeDictionaryFormOpen {
		loading.Inline(c, "正在加载"+title+"…")
		return
	}
	if a.adminError != "" && !a.knowledgeDictionaryFormOpen {
		ui.Text(c, a.adminError).TextColor(loginDanger)
		return
	}
	if len(a.projects) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "暂无可管理项目").FontSize(18).Bold() })
		return
	}
	if len(a.knowledgeDictionaryEntries) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "当前筛选条件下暂无"+title+"条目").FontSize(18).Bold() })
	} else {
		adminTable(c, "knowledge-dictionary-table", func() {
			a.adminRow(c, []string{"编码", "名称", "拼音码", "五笔码", "排序", "状态", "操作"}, true)
			for _, entry := range a.knowledgeDictionaryEntries {
				value := entry
				styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Children(func() {
					ui.Text(c, value.Code).Width(140).SingleLine()
					ui.Text(c, value.Name).Width(220).SingleLine()
					ui.Text(c, value.PinyinCode).Width(140).SingleLine()
					ui.Text(c, value.WubiCode).Width(120).SingleLine()
					ui.Text(c, strconv.Itoa(value.OrderNum)).Width(60)
					ui.Text(c, dictionaryStatusLabel(value.Status)).Width(80)
					ui.Row(c).Width(160).Gap(6).Children(func() {
						if permission.Update && ui.Button(c.Key(fmt.Sprintf("dictionary-edit-%d", value.ID)), "编辑").Clicked() {
							item := value
							a.openKnowledgeDictionaryForm(&item)
						}
						if permission.Delete && ui.Button(c.Key(fmt.Sprintf("dictionary-delete-%d", value.ID)), "删除").Clicked() {
							a.requestDelete(knowledgeDictionaryResource(a.activeMenu.Path), value.ID, value.Name+"（"+value.Code+"）")
						}
					})
				})
			}
		})
	}
	a.knowledgeDictionaryPagination(c)
}

func (a *app) knowledgeDictionaryPagination(c *ui.Context) {
	pages := a.knowledgeDictionaryTotalPages
	if pages < 1 {
		pages = 1
	}
	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, fmt.Sprintf("共 %d 条，启用 %d，停用 %d", a.knowledgeDictionaryTotal, a.knowledgeDictionaryActive, a.knowledgeDictionaryInactive)).FontSize(11).TextColor(portalMuted)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "每页").FontSize(11).TextColor(portalMuted)
			ui.Select(c.Key("dictionary-page-size"), &a.knowledgeDictionaryPageSizeLabel, []string{"20", "50", "100"}).Width(80)
			if size, err := strconv.Atoi(a.knowledgeDictionaryPageSizeLabel); err == nil && size != a.knowledgeDictionaryPageSize && (size == 20 || size == 50 || size == 100) {
				a.knowledgeDictionaryPageSize = size
				a.knowledgeDictionaryPage = 1
				a.loadKnowledgeDictionaryAdmin()
			}
			if ui.Button(c, "上一页").Disabled(a.adminLoading || a.knowledgeDictionaryPage <= 1).Clicked() {
				a.knowledgeDictionaryPage--
				a.loadKnowledgeDictionaryAdmin()
			}
			ui.Text(c, fmt.Sprintf("%d / %d", a.knowledgeDictionaryPage, pages)).TextColor(portalMuted)
			if ui.Button(c, "下一页").Disabled(a.adminLoading || a.knowledgeDictionaryPage >= pages).Clicked() {
				a.knowledgeDictionaryPage++
				a.loadKnowledgeDictionaryAdmin()
			}
		})
	})
}

func (a *app) knowledgeDictionaryDialog(c *ui.Context) {
	ui.Modal(c, &a.knowledgeDictionaryFormOpen, func() {
		ui.Column(c).Width(620).Gap(12).Children(func() {
			title := "新增" + knowledgeDictionaryTitle(a.activeMenu.Path)
			if a.adminEditingID > 0 {
				title = "编辑" + knowledgeDictionaryTitle(a.activeMenu.Path)
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.Text(c, "所属项目："+a.knowledgeDictionaryProjectLabel(a.knowledgeDictionaryProjectID)).FontSize(11).TextColor(portalCyan)
			ui.Row(c).Gap(12).Children(func() {
				ui.TextInput(c.Key("dictionary-code"), &a.knowledgeDictionaryCode).Label("编码").Placeholder("请输入编码").Grow(1)
				ui.TextInput(c.Key("dictionary-name"), &a.knowledgeDictionaryName).Label("名称").Grow(1)
			})
			ui.Row(c).Gap(12).Children(func() {
				ui.TextInput(c.Key("dictionary-pinyin"), &a.knowledgeDictionaryPinyin).Label("拼音码").Grow(1)
				ui.TextInput(c.Key("dictionary-wubi"), &a.knowledgeDictionaryWubi).Label("五笔码").Grow(1)
			})
			ui.Row(c).Gap(12).Children(func() {
				ui.TextInput(c.Key("dictionary-order"), &a.knowledgeDictionaryOrder).Label("排序").Width(140)
				ui.Select(c.Key("dictionary-form-status"), &a.knowledgeDictionaryStatusForm, []string{"正常", "停用"}).Label("状态").Width(140)
			})
			ui.TextInput(c.Key("dictionary-comment"), &a.knowledgeDictionaryComment).Label("备注").FillWidth()
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.knowledgeDictionaryFormOpen = false
				}
				if ui.PrimaryButton(c, "保存").Disabled(a.adminLoading).Clicked() {
					a.submitKnowledgeDictionary()
				}
			})
		})
	})
}

func (a *app) medicationsAdminView(c *ui.Context) {
	permission := a.adminResources["medications"]
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		labels := make([]string, 0, len(a.projects))
		for _, project := range a.projects {
			labels = append(labels, project.Name+"（"+project.Code+"）")
		}
		ui.Select(c.Key("medication-project"), &a.medicationProjectSelection, labels).Label("所属项目").Width(250)
		for _, project := range a.projects {
			if a.medicationProjectSelection == project.Name+"（"+project.Code+"）" && project.ID != a.medicationProjectID {
				a.selectMedicationProject(project.ID)
			}
		}
		ui.TextInput(c.Key("medication-search"), &a.adminSearch).Placeholder("搜索药品编码、名称、通用名或厂家").Width(300)
		if ui.Button(c, "刷新").Disabled(a.adminLoading).Clicked() {
			a.loadMedicationsAdmin()
		}
		ui.Text(c, fmt.Sprintf("共 %d 条药品", a.adminTotal)).FontSize(11).TextColor(portalMuted)
		ui.Spacer(c)
		if permission.Permissions.Create && a.medicationProjectID > 0 && ui.PrimaryButton(c, "新增药品").Clicked() {
			a.openMedicationForm(nil)
		}
	})
	a.medicationDialog(c)
	a.deleteConfirmDialog(c)
	if a.adminLoading {
		loading.Inline(c, "正在加载药品数据…")
		return
	}
	if a.adminError != "" && !a.medicationFormOpen {
		ui.Text(c, a.adminError).TextColor(loginDanger)
		return
	}
	rows := filterAdminRows(a.adminRows, a.adminSearch)
	if len(a.projects) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "暂无可管理项目").FontSize(18).Bold() })
		return
	}
	if len(rows) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "当前项目暂无药品").FontSize(18).Bold() })
		return
	}
	pageRows, pages := paginateAdminRows(rows, a.adminPage, a.adminPageSize)
	adminTable(c, "medications-table", func() {
		a.adminRow(c, []string{"药品编码", "药品名称", "通用名", "规格", "剂型", "生产厂家", "状态", "操作"}, true)
		for _, row := range pageRows {
			value := row
			styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Children(func() {
				ui.Text(c, adminString(value["drug_code"])).Width(140).SingleLine()
				ui.Text(c, adminString(value["drug_name"])).Width(160).SingleLine()
				ui.Text(c, adminString(value["generic_name"])).Width(140).SingleLine()
				ui.Text(c, adminString(value["specification"])).Width(120).SingleLine()
				ui.Text(c, adminString(value["dosage_form"])).Width(100).SingleLine()
				ui.Text(c, adminString(value["manufacturer"])).Width(160).SingleLine()
				ui.Text(c, dictionaryStatusLabel(value["status"])).Width(80)
				id := adminInt64(value["medication_id"])
				ui.Row(c).Width(160).Gap(6).Children(func() {
					if permission.Permissions.Update && ui.Button(c.Key(fmt.Sprintf("medication-edit-%d", id)), "编辑").Clicked() {
						a.openMedicationForm(value)
					}
					if permission.Permissions.Delete && ui.Button(c.Key(fmt.Sprintf("medication-delete-%d", id)), "删除").Clicked() {
						a.requestDelete("medications", id, adminString(value["drug_name"])+"（"+adminString(value["drug_code"])+"）")
					}
				})
			})
		}
	})
	a.adminPagination(c, pages)
}

func (a *app) medicationDialog(c *ui.Context) {
	ui.Modal(c, &a.medicationFormOpen, func() {
		ui.Column(c).Width(620).Gap(12).Children(func() {
			title := "新增药品"
			if a.adminEditingID > 0 {
				title = "编辑药品"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.Text(c, "所属项目："+a.medicationProjectLabel(a.medicationProjectID)).FontSize(11).TextColor(portalCyan)
			ui.Row(c).Gap(12).Children(func() {
				ui.TextInput(c.Key("medication-code"), &a.medicationCode).Label("药品编码").Placeholder("请输入院内药品编码").Grow(1)
				ui.TextInput(c.Key("medication-name"), &a.medicationName).Label("药品名称").Grow(1)
			})
			ui.Row(c).Gap(12).Children(func() {
				ui.TextInput(c.Key("medication-generic"), &a.medicationGenericName).Label("通用名").Grow(1)
				ui.TextInput(c.Key("medication-pinyin"), &a.medicationPinyin).Label("拼音码").Grow(1)
			})
			ui.Row(c).Gap(12).Children(func() {
				ui.TextInput(c.Key("medication-spec"), &a.medicationSpecification).Label("规格").Grow(1)
				ui.TextInput(c.Key("medication-form"), &a.medicationDosageForm).Label("剂型").Grow(1)
				ui.TextInput(c.Key("medication-unit"), &a.medicationUnit).Label("单位").Grow(1)
			})
			ui.Row(c).Gap(12).Children(func() {
				ui.TextInput(c.Key("medication-manufacturer"), &a.medicationManufacturer).Label("生产厂家").Grow(1)
				ui.TextInput(c.Key("medication-approval"), &a.medicationApprovalNumber).Label("批准文号").Grow(1)
			})
			ui.Row(c).Gap(12).Children(func() {
				ui.TextInput(c.Key("medication-category"), &a.medicationCategory).Label("药品类别").Grow(1)
				ui.Select(c.Key("medication-status"), &a.medicationStatus, []string{"正常", "停用"}).Label("状态").Width(140)
			})
			ui.TextInput(c.Key("medication-remark"), &a.medicationRemark).Label("备注").FillWidth()
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.medicationFormOpen = false
				}
				if ui.PrimaryButton(c, "保存药品").Disabled(a.adminLoading).Clicked() {
					a.submitMedication()
				}
			})
		})
	})
}

func (a *app) rolesAdminView(c *ui.Context) {
	permission := a.adminResources["roles"]
	if a.roleProjectID > 0 {
		permission.Permissions = a.roleOptions.Permissions
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		labels := make([]string, 0, len(a.projects))
		for _, project := range a.projects {
			labels = append(labels, project.Name+"（"+project.Code+"）")
		}
		ui.Select(c.Key("role-project"), &a.roleProjectSelection, labels).Label("所属项目").Width(250)
		for _, project := range a.projects {
			if a.roleProjectSelection == project.Name+"（"+project.Code+"）" && project.ID != a.roleProjectID {
				a.selectRoleProject(project.ID)
			}
		}
		ui.TextInput(c.Key("role-search"), &a.adminSearch).Placeholder("搜索角色名称、标识或数据范围").Width(300)
		if ui.Button(c, "刷新").Disabled(a.adminLoading).Clicked() {
			a.loadRolesAdmin()
		}
		ui.Text(c, fmt.Sprintf("共 %d 个可管理角色", a.adminTotal)).FontSize(11).TextColor(portalMuted)
		ui.Spacer(c)
		if permission.Permissions.Create && a.roleProjectID > 0 && ui.PrimaryButton(c, "新增角色").Clicked() {
			a.openRoleForm(0)
		}
	})
	a.roleDialog(c)
	a.deleteConfirmDialog(c)
	if a.adminLoading && !a.roleFormOpen {
		loading.Inline(c, "正在加载角色授权…")
		return
	}
	if a.adminError != "" && !a.roleFormOpen {
		ui.Text(c, a.adminError).TextColor(loginDanger)
		return
	}
	roles := make([]api.RolePolicyRole, 0)
	needle := strings.ToLower(strings.TrimSpace(a.adminSearch))
	for _, role := range a.roleOptions.ManageableRoles {
		if needle == "" || strings.Contains(strings.ToLower(role.Name+" "+role.Key+" "+role.DataScope), needle) {
			roles = append(roles, role)
		}
	}
	if len(roles) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "当前委托链下暂无可管理角色").FontSize(18).Bold() })
		return
	}
	pageRoles, pages := paginateAdminRows(roles, a.adminPage, a.adminPageSize)
	adminTable(c, "roles-table", func() {
		a.adminRow(c, []string{"角色名称", "角色标识", "数据范围", "委托/有效期", "状态", "操作"}, true)
		for _, role := range pageRoles {
			value := role
			styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Children(func() {
				ui.Text(c, value.Name).Width(180).SingleLine()
				ui.Text(c, value.Key).Width(180).SingleLine()
				ui.Text(c, roleDataScopeLabel(value.DataScope)).Width(180)
				validity := "长期有效"
				if value.ValidFrom != "" || value.ValidUntil != "" {
					validity = value.ValidFrom + " 至 " + value.ValidUntil
				}
				if value.CanDelegate {
					validity = "可委托 · " + validity
				}
				ui.Text(c, validity).Width(180).SingleLine()
				ui.Text(c, dictionaryStatusLabel(value.Status)).Width(180)
				ui.Row(c).Width(180).Gap(6).Children(func() {
					if permission.Permissions.Update && ui.Button(c.Key(fmt.Sprintf("role-edit-%d", value.ID)), "编辑").Clicked() {
						a.openRoleForm(value.ID)
					}
					if permission.Permissions.Delete && ui.Button(c.Key(fmt.Sprintf("role-delete-%d", value.ID)), "删除").Clicked() {
						a.requestDelete("roles", value.ID, value.Name)
					}
				})
			})
		}
	})
	a.adminPagination(c, pages)
}

func (a *app) roleDialog(c *ui.Context) {
	ui.Modal(c, &a.roleFormOpen, func() {
		ui.Column(c).Width(760).Gap(10).Children(func() {
			title := "新增角色"
			if a.adminEditingID > 0 {
				title = "编辑角色"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.Text(c, "所属项目："+a.userProjectLabel(a.roleProjectID)).FontSize(11).TextColor(portalCyan)
			ui.Row(c).Gap(10).Children(func() {
				ui.TextInput(c.Key("role-name"), &a.roleName).Label("角色名称").Grow(1)
				ui.TextInput(c.Key("role-key"), &a.roleKey).Label("角色标识（新增可留空自动生成）").Disabled(a.adminEditingID > 0).Grow(1)
			})
			parentLabels := make([]string, 0, len(a.roleOptions.ParentRoles))
			for _, role := range a.roleOptions.ParentRoles {
				if role.ID != a.adminEditingID {
					parentLabels = append(parentLabels, roleParentLabel(role))
				}
			}
			ui.Select(c.Key("role-parent"), &a.roleParent, parentLabels).Label("委托来源角色").FillWidth()
			dataScopeLabels := make([]string, 0, len(a.roleOptions.AllowedDataScopes))
			for _, scope := range a.roleOptions.AllowedDataScopes {
				dataScopeLabels = append(dataScopeLabels, roleDataScopeLabel(scope))
			}
			ui.Row(c).Gap(10).Children(func() {
				ui.Select(c.Key("role-data-scope"), &a.roleDataScope, dataScopeLabels).Label("数据范围").Grow(1)
				ui.Select(c.Key("role-status"), &a.roleStatus, []string{"正常", "停用"}).Label("状态").Grow(1)
			})
			ui.Checkbox(c.Key("role-can-delegate"), &a.roleCanDelegate, "允许继续委托下级角色")
			ui.Row(c).Gap(10).Children(func() {
				ui.TextInput(c.Key("role-valid-from"), &a.roleValidFrom).Label("生效时间（YYYY-MM-DDTHH:MM）").Grow(1)
				ui.TextInput(c.Key("role-valid-until"), &a.roleValidUntil).Label("失效时间（YYYY-MM-DDTHH:MM）").Grow(1)
			})
			ui.TextInput(c.Key("role-remark"), &a.roleRemark).Label("备注").FillWidth()
			menus := []roleMenuNode{}
			flattenRoleMenus(a.roleOptions.MenuTree, 0, &menus)
			ui.Text(c, "菜单权限（查 / 增 / 改 / 删 / 导出 / 导入 / 审核）").FontSize(12).TextColor(portalMuted)
			if len(menus) == 0 {
				ui.Text(c, "当前委托链暂无可分配菜单权限").TextColor(portalMuted)
			} else {
				ui.Column(c).Gap(5).Padding(8, 10).Border(1, portalLine).Radius(5).Children(func() {
					for index, node := range menus {
						rowIndex, item := index, node
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Checkbox(c.Key(fmt.Sprintf("role-menu-node-%d", item.Option.Menu.ID)), &a.roleMenuSelected[rowIndex], strings.Repeat("　", item.Depth)+item.Option.Menu.Name).Disabled(!item.Option.Grantable).Width(210)
							for bit, label := range []string{"查", "增", "改", "删", "出", "入", "审"} {
								available := item.Option.Grantable && item.Option.Menu.MenuType != "M" && item.Option.Menu.MenuType != "F" && item.Option.AvailableMask&(1<<bit) != 0
								ui.Checkbox(c.Key(fmt.Sprintf("role-menu-%d-%d", item.Option.Menu.ID, bit)), &a.roleMenuChecks[rowIndex][bit], label).Disabled(!available)
								if a.roleMenuChecks[rowIndex][bit] {
									a.roleMenuSelected[rowIndex] = true
								}
							}
						})
					}
				})
			}
			if a.roleDataScope == "自定义部门" {
				departments := []roleDepartmentNode{}
				flattenRoleDepartments(a.roleOptions.Departments, 0, &departments)
				ui.Text(c, "部门范围").FontSize(12).TextColor(portalMuted)
				ui.Column(c).Gap(5).Padding(8, 10).Border(1, portalLine).Radius(5).Children(func() {
					for index, node := range departments {
						label := strings.Repeat("　", node.Depth) + node.Option.Department.Name
						if !node.Option.Available {
							label += "（仅路径可见）"
						}
						ui.Checkbox(c.Key(fmt.Sprintf("role-department-%d", node.Option.Department.ID)), &a.roleDepartmentChecks[index], label).Disabled(!node.Option.Available)
					}
				})
			}
			if a.adminLoading {
				loading.Status(c, "正在加载角色策略…")
			}
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.roleFormOpen = false
				}
				if ui.PrimaryButton(c, "保存角色").Disabled(a.adminLoading).Clicked() {
					a.submitRole()
				}
			})
		})
	})
}

type departmentTreeNode struct {
	Department api.DepartmentOption
	Depth      int
	Manageable bool
}

func buildDepartmentTree(options []api.DepartmentOption, writableRows []map[string]any, query string) []departmentTreeNode {
	writable := make(map[int64]bool, len(writableRows))
	for _, row := range writableRows {
		writable[adminInt64(row["dept_id"])] = true
	}
	byParent := make(map[int64][]api.DepartmentOption)
	byID := make(map[int64]api.DepartmentOption, len(options))
	for _, department := range options {
		byID[department.ID] = department
		byParent[department.ParentID] = append(byParent[department.ParentID], department)
	}
	for parentID := range byParent {
		sort.SliceStable(byParent[parentID], func(i, j int) bool {
			if byParent[parentID][i].Order == byParent[parentID][j].Order {
				return byParent[parentID][i].ID < byParent[parentID][j].ID
			}
			return byParent[parentID][i].Order < byParent[parentID][j].Order
		})
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	include := make(map[int64]bool, len(options))
	if needle == "" {
		for id := range byID {
			include[id] = true
		}
	} else {
		for _, department := range options {
			if !strings.Contains(strings.ToLower(department.Name), needle) {
				continue
			}
			for current := department; current.ID > 0 && !include[current.ID]; current = byID[current.ParentID] {
				include[current.ID] = true
			}
		}
	}
	result := make([]departmentTreeNode, 0, len(include))
	visited := make(map[int64]bool)
	var walk func(int64, int)
	walk = func(parentID int64, depth int) {
		for _, department := range byParent[parentID] {
			if visited[department.ID] {
				continue
			}
			visited[department.ID] = true
			if include[department.ID] {
				result = append(result, departmentTreeNode{Department: department, Depth: depth, Manageable: writable[department.ID]})
			}
			walk(department.ID, depth+1)
		}
	}
	walk(0, 0)
	return result
}

func (a *app) departmentsAdminView(c *ui.Context) {
	permission := a.adminResources["departments"]
	if a.departmentProjectID > 0 {
		permission.Permissions = a.departmentOptions.Permissions
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		labels := make([]string, 0, len(a.projects))
		for _, project := range a.projects {
			labels = append(labels, project.Name+"（"+project.Code+"）")
		}
		ui.Select(c.Key("department-project"), &a.departmentProjectSelection, labels).Label("所属项目").Width(250)
		for _, project := range a.projects {
			if a.departmentProjectSelection == project.Name+"（"+project.Code+"）" && project.ID != a.departmentProjectID {
				a.selectDepartmentProject(project.ID)
			}
		}
		ui.TextInput(c.Key("department-search"), &a.adminSearch).Placeholder("搜索部门名称（保留上级路径）").Width(300)
		if ui.Button(c, "刷新").Disabled(a.adminLoading).Clicked() {
			a.loadDepartmentsAdmin()
		}
		ui.Text(c, fmt.Sprintf("共 %d 个可管理部门", a.adminTotal)).FontSize(11).TextColor(portalMuted)
		ui.Spacer(c)
		if permission.Permissions.Create && a.departmentProjectID > 0 && ui.PrimaryButton(c, "新增部门").Clicked() {
			a.openDepartmentForm(nil)
		}
	})
	a.departmentDialog(c)
	a.deleteConfirmDialog(c)
	if a.adminLoading {
		loading.Inline(c, "正在加载部门树…")
		return
	}
	if a.adminError != "" {
		ui.Text(c, a.adminError).TextColor(loginDanger)
		return
	}
	nodes := buildDepartmentTree(a.departmentOptions.Departments, a.adminRows, a.adminSearch)
	if len(nodes) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "当前项目暂无部门").FontSize(18).Bold() })
		return
	}
	adminTable(c, "departments-table", func() {
		a.adminRow(c, []string{"部门层级", "排序", "状态", "操作"}, true)
		for _, node := range nodes {
			value := node
			styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Children(func() {
				prefix := strings.Repeat("　", value.Depth)
				if value.Depth > 0 {
					prefix += "└ "
				}
				ui.Text(c, prefix+value.Department.Name).Width(180).SingleLine()
				ui.Text(c, strconv.Itoa(value.Department.Order)).Width(180)
				ui.Text(c, dictionaryStatusLabel(value.Department.Status)).Width(180)
				ui.Row(c).Width(180).Gap(6).Children(func() {
					if !value.Manageable {
						ui.Text(c, "仅路径可见").FontSize(11).TextColor(portalMuted)
						return
					}
					row := map[string]any{"dept_id": value.Department.ID, "parent_id": value.Department.ParentID, "dept_name": value.Department.Name, "order_num": value.Department.Order, "status": value.Department.Status}
					if permission.Permissions.Update && ui.Button(c.Key(fmt.Sprintf("department-edit-%d", value.Department.ID)), "编辑").Clicked() {
						a.openDepartmentForm(row)
					}
					if permission.Permissions.Delete && ui.Button(c.Key(fmt.Sprintf("department-delete-%d", value.Department.ID)), "删除").Clicked() {
						a.requestDelete("departments", value.Department.ID, value.Department.Name)
					}
				})
			})
		}
	})
}

func (a *app) departmentDialog(c *ui.Context) {
	ui.Modal(c, &a.departmentFormOpen, func() {
		ui.Column(c).Width(520).Gap(12).Children(func() {
			title := "新增部门"
			if a.adminEditingID > 0 {
				title = "编辑部门"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.Text(c, "所属项目："+a.userProjectLabel(a.departmentProjectID)).FontSize(11).TextColor(portalCyan)
			ui.TextInput(c.Key("department-name"), &a.departmentName).Label("部门名称").FillWidth()
			parents := []string{"无（一级部门）"}
			for _, node := range buildDepartmentTree(a.departmentOptions.Departments, a.adminRows, "") {
				currentParent := node.Department.ID > 0 && departmentOptionLabel(node.Department, node.Depth) == a.departmentParent
				if (node.Manageable || currentParent) && node.Department.ID != a.adminEditingID && node.Depth < 2 {
					parents = append(parents, departmentOptionLabel(node.Department, node.Depth))
				}
			}
			ui.Select(c.Key("department-parent"), &a.departmentParent, parents).Label("上级部门").FillWidth()
			ui.TextInput(c.Key("department-order"), &a.departmentOrder).Label("排序").FillWidth()
			ui.Select(c.Key("department-status"), &a.departmentStatus, []string{"正常", "停用"}).Label("状态")
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.departmentFormOpen = false
				}
				if ui.PrimaryButton(c, "保存部门").Disabled(a.adminLoading).Clicked() {
					a.submitDepartment()
				}
			})
		})
	})
}

func (a *app) projectsAdminView(c *ui.Context) {
	if a.applicationCenterOpen {
		if a.applicationMenuOpen {
			a.businessApplicationMenusView(c)
		} else {
			a.businessApplicationsView(c)
		}
		return
	}
	permission := a.adminResources["projects"]
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c.Key("project-search"), &a.adminSearch).Placeholder("搜索项目名称、编码或地址").Width(320)
		if ui.Button(c, "刷新").Disabled(a.adminLoading).Clicked() {
			a.loadProjectsAdmin()
		}
		ui.Text(c, fmt.Sprintf("共 %d 个项目", len(a.projects))).FontSize(11).TextColor(portalMuted)
		ui.Spacer(c)
		if permission.Permissions.Create && ui.PrimaryButton(c, "新增项目").Clicked() {
			a.openProjectForm(nil)
		}
	})
	if a.adminLoading {
		loading.Inline(c, "正在加载项目…")
		return
	}
	if a.adminError != "" {
		ui.Text(c, a.adminError).TextColor(loginDanger)
	}
	projects := filterProjects(a.projects, a.adminSearch)
	if len(projects) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "暂无项目").FontSize(18).Bold() })
	} else {
		pageProjects, pages := paginateAdminRows(projects, a.adminPage, a.adminPageSize)
		adminTable(c, "projects-table", func() {
			a.adminRow(c, []string{"项目名称", "项目编码", "访问地址", "状态", "操作"}, true)
			for index := range pageProjects {
				project := pageProjects[index]
				styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Children(func() {
					ui.Text(c, project.Name).Width(180).SingleLine()
					ui.Text(c, project.Code).Width(180).SingleLine()
					ui.Text(c, project.BaseURL).Width(180).SingleLine()
					status := "停用"
					if project.Enabled {
						status = "正常"
					}
					ui.Text(c, status).Width(180)
					ui.Row(c).Width(180).Gap(4).Children(func() {
						if permission.Permissions.Read && ui.Button(c.Key(fmt.Sprintf("project-apps-%d", project.ID)), "业务中心").Clicked() {
							a.openApplicationCenter(project)
						}
						if permission.Permissions.Update && ui.Button(c.Key(fmt.Sprintf("project-edit-%d", project.ID)), "编辑").Clicked() {
							a.openProjectForm(&project)
						}
						if permission.Permissions.Delete && ui.Button(c.Key(fmt.Sprintf("project-delete-%d", project.ID)), "删除").Clicked() {
							a.requestDelete("projects", project.ID, project.Name)
						}
					})
				})
			}
		})
		a.adminPagination(c, pages)
	}
	a.projectDialog(c)
	a.deleteConfirmDialog(c)
}

type businessApplicationMenuTreeNode struct {
	Menu  api.BusinessApplicationMenu
	Depth int
}

var applicationMenuPermissionBits = []struct {
	Label string
	Mask  uint64
}{
	{"查询", 1},
	{"新增", 2},
	{"修改", 4},
	{"删除", 8},
	{"导出", 16},
	{"导入", 32},
}

func businessApplicationMenuParentID(menu api.BusinessApplicationMenu) int64 {
	if menu.ParentMenuID == nil || *menu.ParentMenuID <= 0 {
		return 0
	}
	return *menu.ParentMenuID
}

func businessApplicationMenuNodeLabel(nodeType string) string {
	if nodeType == "DIRECTORY" {
		return "目录"
	}
	return "页面"
}

func businessApplicationMenuParentLabel(menu api.BusinessApplicationMenu) string {
	return menu.Title + "（" + menu.Key + "）"
}

func businessApplicationMenuTree(menus []api.BusinessApplicationMenu) []businessApplicationMenuTreeNode {
	byParent := make(map[int64][]api.BusinessApplicationMenu)
	known := make(map[int64]bool, len(menus))
	for _, menu := range menus {
		known[menu.ID] = true
	}
	for _, menu := range menus {
		parentID := businessApplicationMenuParentID(menu)
		if parentID == menu.ID || (parentID > 0 && !known[parentID]) {
			parentID = 0
		}
		byParent[parentID] = append(byParent[parentID], menu)
	}
	for parentID := range byParent {
		sort.SliceStable(byParent[parentID], func(i, j int) bool {
			if byParent[parentID][i].Order != byParent[parentID][j].Order {
				return byParent[parentID][i].Order < byParent[parentID][j].Order
			}
			return byParent[parentID][i].ID < byParent[parentID][j].ID
		})
	}
	result := make([]businessApplicationMenuTreeNode, 0, len(menus))
	visited := make(map[int64]bool, len(menus))
	var walk func(int64, int)
	walk = func(parentID int64, depth int) {
		for _, menu := range byParent[parentID] {
			if visited[menu.ID] {
				continue
			}
			visited[menu.ID] = true
			result = append(result, businessApplicationMenuTreeNode{Menu: menu, Depth: depth})
			walk(menu.ID, depth+1)
		}
	}
	walk(0, 0)
	remaining := append([]api.BusinessApplicationMenu(nil), menus...)
	sort.SliceStable(remaining, func(i, j int) bool { return remaining[i].ID < remaining[j].ID })
	for _, menu := range remaining {
		if !visited[menu.ID] {
			walk(businessApplicationMenuParentID(menu), 0)
			if !visited[menu.ID] {
				result = append(result, businessApplicationMenuTreeNode{Menu: menu})
				visited[menu.ID] = true
				walk(menu.ID, 1)
			}
		}
	}
	return result
}

func businessApplicationMenuDirectories(menus []api.BusinessApplicationMenu) []businessApplicationMenuTreeNode {
	result := make([]businessApplicationMenuTreeNode, 0, len(menus))
	for _, node := range businessApplicationMenuTree(menus) {
		if node.Menu.NodeType == "DIRECTORY" {
			result = append(result, node)
		}
	}
	return result
}

func businessApplicationMenuSiblings(menus []api.BusinessApplicationMenu, menuID int64) []api.BusinessApplicationMenu {
	var parentID int64
	found := false
	for _, menu := range menus {
		if menu.ID == menuID {
			parentID = businessApplicationMenuParentID(menu)
			found = true
			break
		}
	}
	if !found {
		return nil
	}
	siblings := make([]api.BusinessApplicationMenu, 0)
	for _, menu := range menus {
		if businessApplicationMenuParentID(menu) == parentID {
			siblings = append(siblings, menu)
		}
	}
	sort.SliceStable(siblings, func(i, j int) bool {
		if siblings[i].Order != siblings[j].Order {
			return siblings[i].Order < siblings[j].Order
		}
		return siblings[i].ID < siblings[j].ID
	})
	return siblings
}

func permissionChecksFromMask(mask uint64) []bool {
	checks := make([]bool, len(applicationMenuPermissionBits))
	for i, bit := range applicationMenuPermissionBits {
		checks[i] = mask&bit.Mask != 0
	}
	return checks
}

func permissionMaskFromChecks(checks []bool) uint64 {
	var mask uint64
	for i, bit := range applicationMenuPermissionBits {
		if i < len(checks) && checks[i] {
			mask |= bit.Mask
		}
	}
	return mask
}

func validateApplicationMenuPath(path string) error {
	path = strings.TrimSpace(path)
	if len(path) < 2 || len(path) > 180 || !strings.HasPrefix(path, "/") || strings.Contains(path, "..") || strings.ContainsAny(path, "?#") || strings.Contains(path, "://") {
		return fmt.Errorf("菜单路径必须是站内绝对路径")
	}
	return nil
}

func (a *app) businessApplicationMenusView(c *ui.Context) {
	permission := a.applicationOptions.Permissions
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		if ui.Button(c, "返回应用列表").Clicked() {
			a.closeBusinessApplicationMenus()
		}
		ui.Text(c, "应用菜单 · "+a.applicationMenuAppName).Bold()
		if ui.Button(c, "刷新").Disabled(a.applicationLoading).Clicked() {
			a.loadBusinessApplications()
		}
		ui.Text(c, fmt.Sprintf("共 %d 个节点", len(a.currentApplicationMenus()))).FontSize(11).TextColor(portalMuted)
		ui.Spacer(c)
		if permission.Create && ui.PrimaryButton(c, "新增菜单").Disabled(a.applicationLoading).Clicked() {
			a.openBusinessApplicationMenuForm(nil)
		}
	})
	a.businessApplicationMenuDialog(c)
	a.businessApplicationMenuDeleteDialog(c)
	if a.applicationLoading {
		loading.Inline(c, "正在加载应用菜单…")
		return
	}
	if a.applicationError != "" && !a.applicationMenuFormOpen && !a.applicationMenuDeleteOpen {
		ui.Text(c, a.applicationError).TextColor(loginDanger)
		return
	}
	menus := a.currentApplicationMenus()
	if len(menus) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "当前应用暂无菜单").FontSize(18).Bold() })
		return
	}
	adminTable(c, "business-app-menus-table", func() {
		a.adminRow(c, []string{"菜单名称", "类型", "路径 / 模块", "权限", "状态", "操作"}, true)
		for _, node := range businessApplicationMenuTree(menus) {
			menu := node.Menu
			indent := strings.Repeat("　", node.Depth)
			if node.Depth > 0 {
				indent += "└ "
			}
			styledTableRow(ui.Row(c).FillWidth().Padding(9, 12).Gap(12), false).Children(func() {
				ui.Text(c, indent+menu.Title).Width(200).SingleLine()
				ui.Text(c, businessApplicationMenuNodeLabel(menu.NodeType)).Width(60)
				detail := menu.Path
				if menu.PermissionModule != "" {
					if detail != "" {
						detail += " / "
					}
					detail += menu.PermissionModule
				}
				ui.Text(c, detail).Width(200).SingleLine()
				ui.Text(c, applicationMenuPermissionSummary(menu)).Width(140).SingleLine()
				status := "停用"
				if menu.Enabled {
					status = "正常"
				}
				if !menu.NavigationVisible {
					status += " / 隐藏"
				}
				ui.Text(c, status).Width(90)
				ui.Row(c).Gap(5).Children(func() {
					if permission.Update && ui.Button(c.Key(fmt.Sprintf("app-menu-up-%d", menu.ID)), "上移").Clicked() {
						a.moveBusinessApplicationMenu(menu.ID, -1)
					}
					if permission.Update && ui.Button(c.Key(fmt.Sprintf("app-menu-down-%d", menu.ID)), "下移").Clicked() {
						a.moveBusinessApplicationMenu(menu.ID, 1)
					}
					if permission.Update && ui.Button(c.Key(fmt.Sprintf("app-menu-edit-%d", menu.ID)), "编辑").Clicked() {
						a.openBusinessApplicationMenuForm(&menu)
					}
					if permission.Delete && ui.Button(c.Key(fmt.Sprintf("app-menu-delete-%d", menu.ID)), "删除").Clicked() {
						a.requestBusinessApplicationMenuDelete(menu)
					}
				})
			})
		}
	})
}

func applicationMenuPermissionSummary(menu api.BusinessApplicationMenu) string {
	if menu.NodeType == "DIRECTORY" {
		return "—"
	}
	labels := make([]string, 0, len(applicationMenuPermissionBits)+len(menu.ButtonPermissions))
	for _, bit := range applicationMenuPermissionBits {
		if menu.PermissionMask&bit.Mask != 0 {
			labels = append(labels, bit.Label)
		}
	}
	if len(menu.ButtonPermissions) > 0 {
		labels = append(labels, fmt.Sprintf("按钮 %d", len(menu.ButtonPermissions)))
	}
	if len(labels) == 0 {
		return "未配置"
	}
	return strings.Join(labels, "、")
}

func (a *app) businessApplicationMenuDialog(c *ui.Context) {
	ui.Modal(c, &a.applicationMenuFormOpen, func() {
		ui.Column(c).Width(680).Gap(10).Children(func() {
			title := "新增应用菜单"
			if a.applicationMenuEditingID > 0 {
				title = "编辑应用菜单"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.Row(c).Gap(10).Children(func() {
				ui.Select(c.Key("app-menu-type"), &a.applicationMenuNodeType, []string{"页面", "目录"}).Label("菜单类型").Disabled(a.applicationMenuEditingID > 0).Grow(1)
				ui.TextInput(c.Key("app-menu-title"), &a.applicationMenuTitle).Label("菜单名称").Grow(1)
			})
			ui.Row(c).Gap(10).Children(func() {
				ui.TextInput(c.Key("app-menu-key"), &a.applicationMenuKey).Label("菜单标识").Disabled(a.applicationMenuEditingID > 0).Grow(1)
				ui.TextInput(c.Key("app-menu-icon"), &a.applicationMenuIcon).Label("图标编码").Grow(1)
				ui.TextInput(c.Key("app-menu-order"), &a.applicationMenuOrder).Label("排序").Grow(1)
			})
			if a.applicationMenuNodeType == "页面" {
				parents := []string{"无（根节点）"}
				for _, node := range businessApplicationMenuDirectories(a.currentApplicationMenus()) {
					parents = append(parents, strings.Repeat("　", node.Depth)+businessApplicationMenuParentLabel(node.Menu))
				}
				ui.Select(c.Key("app-menu-parent"), &a.applicationMenuParent, parents).Label("上级目录").FillWidth()
				ui.Row(c).Gap(10).Children(func() {
					ui.TextInput(c.Key("app-menu-path"), &a.applicationMenuPath).Label("菜单路径").Grow(1)
					ui.TextInput(c.Key("app-menu-component"), &a.applicationMenuComponent).Label("页面组件").Grow(1)
				})
				ui.Row(c).Gap(10).Children(func() {
					ui.TextInput(c.Key("app-menu-group"), &a.applicationMenuGroup).Label("分组名称").Grow(1)
					ui.TextInput(c.Key("app-menu-module"), &a.applicationMenuModule).Label("权限模块").Grow(1)
				})
				if len(a.applicationMenuPermissionChecks) != len(applicationMenuPermissionBits) {
					a.applicationMenuPermissionChecks = permissionChecksFromMask(0)
				}
				ui.Row(c).Gap(8).Children(func() {
					for i, bit := range applicationMenuPermissionBits {
						i, bit := i, bit
						ui.Checkbox(c.Key(fmt.Sprintf("app-menu-perm-%d", i)), &a.applicationMenuPermissionChecks[i], bit.Label)
					}
				})
				ui.Checkbox(c, &a.applicationMenuPatientContext, "需要患者上下文")
				ui.Text(c, "自定义按钮（已保存的编码和名称不可修改）").FontSize(12).Bold()
				for index, button := range a.applicationMenuButtons {
					index, button := index, button
					label := button.Code + "  " + button.Name
					if button.ID > 0 {
						label += "（已保存）"
					}
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, label).Grow(1)
						if button.ID == 0 && ui.Button(c.Key(fmt.Sprintf("app-menu-button-remove-%d", index)), "移除").Clicked() {
							a.removeBusinessApplicationMenuButton(index)
						}
					})
				}
				ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
					ui.TextInput(c.Key("app-menu-button-code"), &a.applicationMenuButtonCode).Label("按钮编码").Grow(1)
					ui.TextInput(c.Key("app-menu-button-name"), &a.applicationMenuButtonName).Label("按钮名称").Grow(1)
					if ui.Button(c, "添加按钮").Clicked() {
						a.addBusinessApplicationMenuButton()
					}
				})
			}
			ui.Row(c).Gap(16).Children(func() {
				ui.Checkbox(c, &a.applicationMenuEnabled, "启用菜单")
				ui.Checkbox(c, &a.applicationMenuVisible, "在导航中显示")
			})
			if a.applicationError != "" {
				ui.Text(c, a.applicationError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.applicationMenuFormOpen = false
				}
				if ui.PrimaryButton(c, "保存菜单").Disabled(a.applicationLoading).Clicked() {
					a.submitBusinessApplicationMenu()
				}
			})
		})
	})
}

func (a *app) businessApplicationMenuDeleteDialog(c *ui.Context) {
	ui.Modal(c, &a.applicationMenuDeleteOpen, func() {
		ui.Column(c).Width(440).Gap(12).Children(func() {
			ui.Text(c, "删除应用菜单").FontSize(20).Bold()
			ui.Text(c, "确认删除“"+a.applicationMenuDeleteLabel+"”？目录下仍有子菜单时将无法删除。").TextColor(portalMuted)
			if a.applicationError != "" {
				ui.Text(c, a.applicationError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.applicationMenuDeleteOpen = false
				}
				if ui.PrimaryButton(c, "确认删除").Disabled(a.applicationLoading).Clicked() {
					a.confirmBusinessApplicationMenuDelete()
				}
			})
		})
	})
}

func (a *app) businessApplicationsView(c *ui.Context) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		if ui.Button(c, "返回项目列表").Clicked() {
			a.closeApplicationCenter()
		}
		ui.Text(c, "业务中心配置 · "+a.userProjectLabel(a.applicationProjectID)).Bold()
		if ui.Button(c, "刷新").Disabled(a.applicationLoading).Clicked() {
			a.loadBusinessApplications()
		}
		ui.Spacer(c)
		if a.applicationOptions.Permissions.Create && ui.Button(c, "跨院区复制").Disabled(a.applicationLoading).Clicked() {
			a.openBusinessApplicationCatalog()
		}
		if a.applicationOptions.Permissions.Create && ui.PrimaryButton(c, "新增业务应用").Disabled(a.applicationLoading).Clicked() {
			a.openBusinessApplicationForm(nil)
		}
	})
	a.businessApplicationDialog(c)
	a.businessApplicationDeleteDialog(c)
	a.businessApplicationCatalogDialog(c)
	if a.applicationLoading {
		loading.Inline(c, "正在加载业务应用…")
		return
	}
	if a.applicationError != "" {
		ui.Text(c, a.applicationError).TextColor(loginDanger)
		return
	}
	if len(a.applicationOptions.Applications) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "当前项目暂无业务应用").FontSize(18).Bold() })
		return
	}
	adminTable(c, "business-apps-table", func() {
		a.adminRow(c, []string{"应用名称", "标识", "默认路径", "菜单数", "状态", "操作"}, true)
		for _, item := range a.applicationOptions.Applications {
			application := item
			styledTableRow(ui.Row(c).FillWidth().Padding(10, 12).Gap(12), false).Children(func() {
				ui.Text(c, application.Name).Width(180).SingleLine()
				ui.Text(c, application.Key).Width(140).SingleLine()
				ui.Text(c, application.DefaultPath).Width(180).SingleLine()
				ui.Text(c, strconv.Itoa(len(application.Menus))).Width(80)
				status := "停用"
				if application.Enabled {
					status = "正常"
				}
				ui.Text(c, status).Width(80)
				ui.Row(c).Gap(5).Children(func() {
					if ui.Button(c.Key(fmt.Sprintf("application-menus-%d", application.ID)), "菜单").Clicked() {
						a.openBusinessApplicationMenus(application)
					}
					if a.applicationOptions.Permissions.Update && ui.Button(c.Key(fmt.Sprintf("application-edit-%d", application.ID)), "编辑").Clicked() {
						a.openBusinessApplicationForm(&application)
					}
					if a.applicationOptions.Permissions.Delete && ui.Button(c.Key(fmt.Sprintf("application-delete-%d", application.ID)), "删除").Clicked() {
						a.requestBusinessApplicationDelete(application)
					}
				})
			})
		}
	})
}

func (a *app) businessApplicationDialog(c *ui.Context) {
	ui.Modal(c, &a.applicationFormOpen, func() {
		ui.Column(c).Width(620).Gap(10).Children(func() {
			title := "新增业务应用"
			if a.applicationEditingID > 0 {
				title = "编辑业务应用"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.Row(c).Gap(10).Children(func() {
				ui.TextInput(c.Key("application-name"), &a.applicationName).Label("应用名称").Grow(1)
				ui.TextInput(c.Key("application-key"), &a.applicationKey).Label("应用标识").Disabled(a.applicationEditingID > 0).Grow(1)
			})
			ui.Row(c).Gap(10).Children(func() {
				ui.TextInput(c.Key("application-short"), &a.applicationShortName).Label("应用简称").Grow(1)
				ui.TextInput(c.Key("application-icon"), &a.applicationIcon).Label("图标编码").Grow(1)
			})
			ui.TextInput(c.Key("application-description"), &a.applicationDescription).Label("应用说明").FillWidth()
			ui.Row(c).Gap(10).Children(func() {
				ui.TextInput(c.Key("application-color"), &a.applicationColor).Label("主题色").Grow(1)
				ui.TextInput(c.Key("application-soft-color"), &a.applicationSoftColor).Label("浅色背景").Grow(1)
			})
			ui.Row(c).Gap(10).Children(func() {
				ui.TextInput(c.Key("application-path"), &a.applicationDefaultPath).Label("默认路径").Grow(1)
				ui.TextInput(c.Key("application-order"), &a.applicationOrder).Label("排序").Grow(1)
			})
			ui.Checkbox(c, &a.applicationEnabled, "启用应用")
			if a.applicationError != "" {
				ui.Text(c, a.applicationError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.applicationFormOpen = false
				}
				if ui.PrimaryButton(c, "保存应用").Disabled(a.applicationLoading).Clicked() {
					a.submitBusinessApplication()
				}
			})
		})
	})
}

func (a *app) businessApplicationDeleteDialog(c *ui.Context) {
	ui.Modal(c, &a.applicationDeleteOpen, func() {
		ui.Column(c).Width(440).Gap(12).Children(func() {
			ui.Text(c, "删除业务应用").FontSize(20).Bold()
			ui.Text(c, "确认删除“"+a.applicationDeleteLabel+"”？应用菜单和按钮权限将一并删除。").TextColor(portalMuted)
			if a.applicationError != "" {
				ui.Text(c, a.applicationError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.applicationDeleteOpen = false
				}
				if ui.PrimaryButton(c, "确认删除").Disabled(a.applicationLoading).Clicked() {
					a.confirmBusinessApplicationDelete()
				}
			})
		})
	})
}

func (a *app) businessApplicationCatalogDialog(c *ui.Context) {
	ui.Modal(c, &a.applicationCatalogOpen, func() {
		ui.Column(c).Width(700).Gap(10).Children(func() {
			ui.Text(c, "跨院区应用库").FontSize(20).Bold()
			ui.Row(c).Gap(8).Children(func() {
				ui.TextInput(c.Key("application-catalog-query"), &a.applicationCatalogQuery).Placeholder("搜索应用、院区或项目").Grow(1)
				if ui.Button(c, "搜索").Disabled(a.applicationCatalogLoading).Clicked() {
					a.searchBusinessApplicationCatalog()
				}
			})
			if a.applicationCatalogLoading {
				loading.Status(c, "正在读取跨院区应用…")
			}
			if a.applicationCatalogError != "" {
				ui.Text(c, a.applicationCatalogError).TextColor(loginDanger)
			}
			for index, item := range a.applicationCatalog {
				index, item := index, item
				label := item.Application.Name + " · " + item.SourceCampusName + " / " + item.SourceProjectName
				if item.AlreadyAdded {
					label += "（已添加）"
				}
				if ui.Button(c.Key(fmt.Sprintf("catalog-%d-%d", item.SourceProjectID, item.Application.ID)), label).Disabled(item.AlreadyAdded).FillWidth().Clicked() {
					a.selectBusinessApplicationCatalog(index)
				}
			}
			if a.applicationCatalogSelected >= 0 {
				ui.Text(c, "复制后应用信息").Bold()
				ui.Row(c).Gap(8).Children(func() {
					ui.TextInput(c.Key("copy-application-name"), &a.applicationName).Label("应用名称").Grow(1)
					ui.TextInput(c.Key("copy-application-key"), &a.applicationKey).Label("应用标识（沿用来源）").Disabled(true).Grow(1)
				})
				ui.Row(c).Gap(8).Children(func() {
					ui.TextInput(c.Key("copy-application-icon"), &a.applicationIcon).Label("图标编码").Grow(1)
					ui.TextInput(c.Key("copy-application-order"), &a.applicationOrder).Label("排序").Grow(1)
				})
				ui.Checkbox(c, &a.applicationCopyMenus, "复制菜单树和按钮权限")
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.closeBusinessApplicationCatalog()
				}
				if ui.PrimaryButton(c, "复制应用").Disabled(a.applicationCatalogSelected < 0 || a.applicationLoading).Clicked() {
					a.copyBusinessApplication()
				}
			})
		})
	})
}

func filterProjects(projects []api.Project, query string) []api.Project {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return projects
	}
	result := make([]api.Project, 0)
	for _, project := range projects {
		if strings.Contains(strings.ToLower(project.Name+" "+project.Code+" "+project.BaseURL+" "+project.Description), query) {
			result = append(result, project)
		}
	}
	return result
}

func (a *app) projectDialog(c *ui.Context) {
	ui.Modal(c, &a.projectFormOpen, func() {
		ui.Column(c).Width(520).Gap(12).Children(func() {
			title := "新增项目"
			if a.projectEditingID > 0 {
				title = "编辑项目"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.Form(c, func() {
				ui.Field(c, "项目名称", func() {
					ui.TextInput(c.Key("project-name"), &a.projectName).Placeholder("例如：急诊系统").FillWidth()
				})
				ui.Field(c, "项目说明", func() {
					ui.TextInput(c.Key("project-description"), &a.projectDescription).Placeholder("简要说明项目用途，可选").FillWidth()
				})
				ui.Field(c, "访问地址", func() {
					ui.TextInput(c.Key("project-url"), &a.projectBaseURL).Placeholder("https://example.com").FillWidth()
				})
				ui.Field(c, "启用状态", func() {
					ui.Checkbox(c, &a.projectEnabled, "启用项目")
				})
			})
			ui.Text(c, "项目编码和系统标识由系统自动生成，无需填写。").FontSize(12).TextColor(portalMuted)
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.projectFormOpen = false
				}
				if ui.PrimaryButton(c, "保存项目").Disabled(a.adminLoading).Clicked() {
					a.submitProject()
				}
			})
		})
	})
}

func (a *app) campusDialog(c *ui.Context) {
	ui.Modal(c, &a.campusFormOpen, func() {
		ui.Column(c).Width(540).Gap(12).Children(func() {
			title := "新增院区"
			if a.adminEditingID > 0 {
				title = "编辑院区"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.TextInput(c.Key("campus-name"), &a.campusName).Label("院区名称").FillWidth()
			ui.TextInput(c.Key("campus-description"), &a.campusDescription).Label("院区说明").FillWidth()
			ui.Text(c, "绑定项目").FontSize(12).TextColor(portalMuted)
			if len(a.projects) == 0 {
				ui.Text(c, "暂无可绑定项目").TextColor(portalMuted)
			} else {
				ui.Column(c).Gap(7).Padding(10, 12).Border(1, portalLine).Radius(5).Children(func() {
					for index, project := range a.projects {
						ui.Checkbox(c.Key(fmt.Sprintf("campus-project-%d", project.ID)), &a.campusProjectChecks[index], project.Name)
					}
				})
			}
			ui.Checkbox(c, &a.campusEnabled, "启用院区")
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.campusFormOpen = false
				}
				if ui.PrimaryButton(c, "保存院区").Disabled(a.adminLoading).Clicked() {
					a.submitCampus()
				}
			})
		})
	})
}

func (a *app) dictionaryDialog(c *ui.Context) {
	ui.Modal(c, &a.dictionaryFormOpen, func() {
		ui.Column(c).Width(520).Gap(12).Children(func() {
			item := a.dictionaryResource == "dictionary-items"
			title, save := "新增字典", "保存字典"
			if item {
				title, save = "新增字典数据", "保存字典数据"
			}
			if a.adminEditingID > 0 {
				if item {
					title = "编辑字典数据"
				} else {
					title = "编辑字典"
				}
			}
			ui.Text(c, title).FontSize(20).Bold()
			if item {
				ui.TextInput(c.Key("dictionary-sort"), &a.dictionarySort).Label("排序").FillWidth()
				ui.TextInput(c.Key("dictionary-label"), &a.dictionaryLabel).Label("标签").FillWidth()
				ui.TextInput(c.Key("dictionary-value"), &a.dictionaryValue).Label("值").FillWidth()
			} else {
				ui.TextInput(c.Key("dictionary-name"), &a.dictionaryName).Label("字典名称").FillWidth()
			}
			ui.TextInput(c.Key("dictionary-type"), &a.dictionaryType).Label("字典类型").FillWidth()
			ui.Select(c, &a.dictionaryStatus, []string{"正常", "停用"}).Label("状态")
			ui.TextInput(c.Key("dictionary-remark"), &a.dictionaryRemark).Label("说明").FillWidth()
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.dictionaryFormOpen = false
				}
				if ui.PrimaryButton(c, save).Disabled(a.adminLoading).Clicked() {
					a.submitDictionary()
				}
			})
		})
	})
}

func (a *app) deleteConfirmDialog(c *ui.Context) {
	ui.Modal(c, &a.deleteConfirmOpen, func() {
		ui.Column(c).Width(440).Gap(12).Children(func() {
			ui.Text(c, "确认删除").FontSize(20).Bold()
			ui.Text(c, "删除后无法恢复。确定删除“"+a.deleteLabel+"”吗？").TextColor(portalMuted)
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.deleteConfirmOpen = false
				}
				if ui.PrimaryButton(c, "确认删除").Disabled(a.adminLoading).Clicked() {
					a.confirmDelete()
				}
			})
		})
	})
}

func (a *app) configDialog(c *ui.Context) {
	ui.Modal(c, &a.adminFormOpen, func() {
		ui.Column(c).Width(500).Gap(12).Children(func() {
			title := "新增配置"
			if a.adminEditingID > 0 {
				title = "编辑配置"
			}
			ui.Text(c, title).FontSize(20).Bold()
			ui.TextInput(c.Key("config-name"), &a.configName).Label("配置名称").FillWidth()
			ui.TextInput(c.Key("config-key"), &a.configKey).Label("参数键").FillWidth()
			ui.TextInput(c.Key("config-value"), &a.configValue).Label("参数值").FillWidth()
			ui.Select(c, &a.configType, []string{"Y", "N"}).Label("配置类型")
			ui.TextInput(c.Key("config-remark"), &a.configRemark).Label("说明").FillWidth()
			if a.adminError != "" {
				ui.Text(c, a.adminError).TextColor(loginDanger)
			}
			ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button(c, "取消").Clicked() {
					a.adminFormOpen = false
				}
				if ui.PrimaryButton(c, "保存配置").Disabled(a.adminLoading).Clicked() {
					a.submitConfig()
				}
			})
		})
	})
}

func (a *app) platformSidebar(c *ui.Context) {
	primary, settings := splitPortalMenus(a.menuGroups)
	ui.Column(c).Width(232).FillHeight().Background(portalSidebar).BorderWidth(0, 1, 0, 0).BorderColor(portalLine).Children(func() {
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(16, 12).Gap(2).Children(func() {
				a.sidebarItem(c, "admin-menu-workbench", "工作台", iconHome, false, func() {
					a.closePlatformMenu()
				})
				for _, item := range primary {
					menu := item
					a.sidebarItem(c, fmt.Sprintf("admin-menu-%d", menu.ID), menu.Name, menuIcon(menu.Path), menu.ID == a.activeMenu.ID, func() {
						a.openPlatformMenu(menu)
					})
				}
				if len(settings) > 0 {
					ui.Box(c).FillWidth().Height(1).Margin(10, 8, 8, 8).Background(portalLine)
					ui.Text(c, "系统设置").FontSize(12).TextColor(portalMuted).Padding(8, 12)
					for _, item := range settings {
						menu := item
						a.sidebarItem(c, fmt.Sprintf("admin-menu-%d", menu.ID), menu.Name, menuIcon(menu.Path), menu.ID == a.activeMenu.ID, func() {
							a.openPlatformMenu(menu)
						})
					}
				}
			})
		})
	})
}

func splitPortalMenus(groups []api.PortalMenuGroup) (primary, settings []api.PortalMenu) {
	for _, group := range groups {
		if isSettingsMenuGroup(group) {
			settings = append(settings, group.Items...)
			continue
		}
		primary = append(primary, group.Items...)
	}
	return primary, settings
}

func isSettingsMenuGroup(group api.PortalMenuGroup) bool {
	return group.Key == "settings" || group.Name == "系统设置"
}

func (a *app) sidebarItem(c *ui.Context, key, label string, icon *ui.SVG, active bool, onClick func()) {
	bg, ink := ui.Color{}, portalInk
	if active {
		bg, ink = portalActiveBG, portalActiveInk
	}
	item := ui.Button(c.Key(key), "").Label(label).FillWidth().Height(40).Radius(8).Background(bg).TextColor(ink).Border(0, ui.Color{})
	item.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(0, 12).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).Size(18, 18)
			}
			ui.Text(c, label).FontSize(14)
		})
	})
	if item.Hovered() && !active {
		item.Background(portalSelected)
	}
	if !active && item.Clicked() {
		onClick()
	}
}

func nativePageDescription(path string) string {
	descriptions := map[string]string{
		"/campuses": "维护院区及其项目绑定关系", "/projects": "管理业务项目、访问地址与业务中心", "/project-menus": "配置项目菜单树与按钮权限",
		"/users": "维护用户工号、部门、角色与状态", "/roles": "管理角色、委托链与数据范围", "/departments": "维护项目部门层级与数据边界",
		"/dictionaries": "维护平台数据字典和字典项", "/knowledge-base": "维护知识库、节点、选项和部门权限", "/surgery-dictionary": "维护手术编码与名称字典",
		"/disease-dictionary": "维护疾病编码与名称字典", "/medications": "维护药品基础信息", "/files": "管理平台文件上传与下载", "/configs": "维护平台运行配置", "/logs": "查看平台操作审计日志",
	}
	if value := descriptions[path]; value != "" {
		return value
	}
	return "管理身份平台资源与权限边界"
}

func nativePageIcon(path string) string {
	icons := map[string]string{"/campuses": "🏥", "/projects": "▦", "/project-menus": "☷", "/users": "♙", "/roles": "◇", "/departments": "⌘", "/dictionaries": "▤", "/knowledge-base": "▣", "/surgery-dictionary": "✚", "/disease-dictionary": "♡", "/medications": "◉", "/files": "▱", "/configs": "⚙", "/logs": "≡"}
	if value := icons[path]; value != "" {
		return value
	}
	return "◆"
}
