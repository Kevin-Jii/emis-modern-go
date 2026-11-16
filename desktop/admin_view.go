package main

import (
	"fmt"
	"strings"

	"emis-desktop/internal/api"
	"github.com/egoist/mygo/ui"
)

func (a *app) platformAdminView(c *ui.Context) {
	ui.Row(c).Fill().Background(portalBG).TextColor(portalInk).Children(func() {
		a.platformSidebar(c)
		ui.Column(c).Grow(1).FillHeight().Children(func() {
			ui.Row(c).FillWidth().Height(76).Padding(0, 32).AlignItems(ui.Center).Justify(ui.SpaceBetween).BorderWidth(0, 0, 1, 0).BorderColor(ui.Hex("#355273")).Children(func() {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, "身份平台  /  "+a.activeMenu.GroupName).FontSize(10).TextColor(portalMuted)
					ui.Text(c, a.activeMenu.Name).FontSize(20).Bold()
				})
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "● 认证服务在线").FontSize(11).TextColor(portalCyan)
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
					ui.Text(c, "原生平台管理").FontSize(11).TextColor(portalCyan).Padding(7, 10).Border(1, ui.Hex("#355273")).Radius(5)
				})
				if a.activeMenu.Path == "/projects" {
					a.projectsAdminView(c)
				} else if a.activeMenu.Path == "/users" {
					a.usersAdminView(c)
				} else if resource := adminResourceForPath(a.activeMenu.Path); resource != "" {
					a.adminResourceView(c, resource)
				} else {
					a.adminMigrationPlaceholder(c)
				}
			})
		})
	})
}

func (a *app) adminMigrationPlaceholder(c *ui.Context) {
	ui.Column(c).Grow(1).FillWidth().Center().Gap(10).Border(1, ui.Hex("#355273")).Radius(8).Children(func() {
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
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "正在加载管理数据…").TextColor(portalMuted) })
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
	ui.Column(c).Grow(1).FillWidth().Gap(1).Background(ui.Hex("#355273")).Padding(1).Children(func() {
		a.adminRow(c, []string{"操作人", "模块", "动作", "请求路径", "时间"}, true)
		for _, row := range rows {
			a.adminRow(c, []string{adminString(row["username"]), adminString(row["module"]), adminString(row["action"]), adminString(row["path"]), adminString(row["create_time"])}, false)
		}
	})
}

func (a *app) configRows(c *ui.Context, rows []map[string]any, permission api.AdminResource) {
	ui.Column(c).Grow(1).FillWidth().Gap(1).Background(ui.Hex("#355273")).Padding(1).Children(func() {
		a.adminRow(c, []string{"配置名称", "参数键", "参数值", "类型", "操作"}, true)
		for _, row := range rows {
			value := row
			ui.Row(c).FillWidth().Padding(10, 12).Gap(12).Background(portalBG).Children(func() {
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
	ui.Column(c).Grow(1).FillWidth().Gap(1).Background(ui.Hex("#355273")).Padding(1).Children(func() {
		a.adminRow(c, []string{"院区编码", "院区名称", "绑定项目", "项目名称", "状态", "操作"}, true)
		for _, row := range rows {
			value := row
			ui.Row(c).FillWidth().Padding(10, 12).Gap(12).Background(portalBG).Children(func() {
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
	ui.Column(c).Grow(1).FillWidth().Gap(1).Background(ui.Hex("#355273")).Padding(1).Children(func() {
		if resource == "dictionaries" {
			a.adminRow(c, []string{"字典名称", "字典类型", "状态", "说明", "操作"}, true)
		} else {
			a.adminRow(c, []string{"排序", "标签", "值", "状态", "操作"}, true)
		}
		for _, row := range rows {
			value := row
			ui.Row(c).FillWidth().Padding(10, 12).Gap(12).Background(portalBG).Children(func() {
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
			ui.Text(c, fmt.Sprint(row)).FontSize(11).Padding(10, 12).Border(1, ui.Hex("#355273")).Radius(4)
		}
	})
}
func (a *app) adminRow(c *ui.Context, values []string, header bool) {
	ui.Row(c).FillWidth().Padding(10, 12).Gap(12).Background(portalBG).Children(func() {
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
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "正在加载用户与授权选项…").TextColor(portalMuted) })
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
	ui.Column(c).Grow(1).FillWidth().Gap(1).Background(ui.Hex("#355273")).Padding(1).Children(func() {
		a.adminRow(c, []string{"工号", "姓名", "部门", "联系方式", "状态", "操作"}, true)
		for _, row := range pageRows {
			value := row
			ui.Row(c).FillWidth().Padding(10, 12).Gap(12).Background(portalBG).Children(func() {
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
				ui.Column(c).Gap(7).Padding(10, 12).Border(1, ui.Hex("#355273")).Radius(5).Children(func() {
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

func (a *app) projectsAdminView(c *ui.Context) {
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
		ui.Column(c).Grow(1).Center().Children(func() { ui.Text(c, "正在加载项目…").TextColor(portalMuted) })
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
		ui.Column(c).Grow(1).FillWidth().Gap(1).Background(ui.Hex("#355273")).Padding(1).Children(func() {
			a.adminRow(c, []string{"项目名称", "项目编码", "访问地址", "状态", "操作"}, true)
			for index := range pageProjects {
				project := pageProjects[index]
				ui.Row(c).FillWidth().Padding(10, 12).Gap(12).Background(portalBG).Children(func() {
					ui.Text(c, project.Name).Width(180).SingleLine()
					ui.Text(c, project.Code).Width(180).SingleLine()
					ui.Text(c, project.BaseURL).Width(180).SingleLine()
					status := "停用"
					if project.Enabled {
						status = "正常"
					}
					ui.Text(c, status).Width(180)
					ui.Row(c).Width(180).Gap(5).Children(func() {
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
			ui.TextInput(c.Key("project-name"), &a.projectName).Label("项目名称").FillWidth()
			ui.TextInput(c.Key("project-description"), &a.projectDescription).Label("项目说明").FillWidth()
			ui.TextInput(c.Key("project-url"), &a.projectBaseURL).Label("访问地址").Placeholder("https://example.com").FillWidth()
			ui.Checkbox(c, &a.projectEnabled, "启用项目")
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
				ui.Column(c).Gap(7).Padding(10, 12).Border(1, ui.Hex("#355273")).Radius(5).Children(func() {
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
	ui.Column(c).Width(244).FillHeight().Padding(24, 16).Gap(18).Background(ui.Hex("#10223b")).BorderWidth(0, 1, 0, 0).BorderColor(ui.Hex("#355273")).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Padding(0, 8).Children(func() {
			brandMark(c, 38)
			ui.Column(c).Gap(2).Children(func() {
				ui.Text(c, "EMIS").Bold().TextColor(portalCyan)
				ui.Text(c, "主身份认证平台").FontSize(10).TextColor(portalMuted)
			})
		})
		if ui.Button(c, "⌂  工作台").FillWidth().Clicked() {
			a.closePlatformMenu()
		}
		for _, group := range a.menuGroups {
			groupValue := group
			ui.Column(c.Key("admin-group-" + group.Key)).Gap(6).Children(func() {
				ui.Text(c, groupValue.Name).FontSize(10).TextColor(portalMuted).Padding(5, 8)
				for _, item := range groupValue.Items {
					menu := item
					label := nativePageIcon(menu.Path) + "  " + menu.Name
					button := ui.Button(c.Key(fmt.Sprintf("admin-menu-%d", menu.ID)), label).Label(menu.Name).FillWidth()
					if menu.ID == a.activeMenu.ID {
						button.Disabled(true)
					}
					if button.Clicked() {
						a.openPlatformMenu(menu)
					}
				}
			})
		}
		ui.Spacer(c)
		ui.Text(c, "当前用户："+a.user.EmployeeNo).FontSize(10).TextColor(portalMuted).Padding(0, 8)
	})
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
