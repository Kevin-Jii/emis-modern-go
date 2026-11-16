package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"emis-desktop/internal/api"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const accessTokenKey = "access-token"

type platformAPI interface {
	Login(context.Context, string, string) (api.LoginData, error)
	Me(context.Context, string) (api.User, error)
	Projects(context.Context, string) ([]api.Project, error)
	CreateProject(context.Context, string, api.Project) (api.Project, error)
	UpdateProject(context.Context, string, api.Project) error
	DeleteProject(context.Context, string, int64) error
	PortalMenus(context.Context, string) ([]api.PortalMenuGroup, error)
	AdminResources(context.Context, string) ([]api.AdminResource, error)
	AdminRows(context.Context, string, string, int64) (api.AdminRows, error)
	UserAdminOptions(context.Context, string, int64) (api.UserAdminOptions, error)
	CreateAdminRow(context.Context, string, string, map[string]string) error
	UpdateAdminRow(context.Context, string, string, int64, map[string]string) error
	DeleteAdminRow(context.Context, string, string, int64, int64) error
	Notifications(context.Context, string, bool, string) (api.NotificationPage, error)
	SubscribeNotifications(context.Context, string, func(api.NotificationSummary)) error
	MarkNotificationRead(context.Context, string, int64) error
	MarkAllNotificationsRead(context.Context, string) error
	UpdateProfile(context.Context, string, string, string, string) (api.User, error)
	ChangePassword(context.Context, string, string, string) error
	ResolveURL(string) (string, error)
	Logout(context.Context, string) error
}

type secretStore interface {
	Get(string) ([]byte, error)
	Set(string, []byte) error
	Delete(string) error
}

type preferences interface {
	RememberedUsername() string
	SetRememberedUsername(string) error
}

type externalOpener interface {
	OpenExternal(string) error
}

type screen uint8

const (
	screenRestoring screen = iota
	screenLogin
	screenWorkbench
	screenPlatformAdmin
)

type app struct {
	api     platformAPI
	secrets secretStore
	prefs   preferences
	opener  externalOpener
	update  func(func())
	async   func(func())
	now     func() time.Time
	watch   func(func())

	screen       screen
	pending      bool
	username     string
	password     string
	showPassword bool
	remember     bool
	slider       ui.Point
	verified     bool
	errorMessage string

	token                  string
	user                   api.User
	projects               []api.Project
	menuGroups             []api.PortalMenuGroup
	projectPage            int
	activeMenu             api.PortalMenu
	adminResources         map[string]api.AdminResource
	adminRows              []map[string]any
	adminTotal             int
	adminSearch            string
	adminLoading           bool
	adminLoadID            uint64
	adminError             string
	adminFormOpen          bool
	adminEditingID         int64
	adminPage              int
	adminPageSize          int
	deleteConfirmOpen      bool
	deleteResource         string
	deleteID               int64
	deleteLabel            string
	configName             string
	configKey              string
	configValue            string
	configType             string
	configRemark           string
	projectFormOpen        bool
	projectEditingID       int64
	projectName            string
	projectDescription     string
	projectBaseURL         string
	projectEnabled         bool
	campusFormOpen         bool
	campusName             string
	campusDescription      string
	campusEnabled          bool
	campusProjectIDs       map[int64]bool
	campusProjectChecks    []bool
	dictionaryResource     string
	dictionarySelectedType string
	dictionaryFormOpen     bool
	dictionaryName         string
	dictionaryType         string
	dictionaryStatus       string
	dictionaryRemark       string
	dictionarySort         string
	dictionaryLabel        string
	dictionaryValue        string
	userProjectID          int64
	userProjectSelection   string
	userOptions            api.UserAdminOptions
	userFormOpen           bool
	userEmployeeNo         string
	userRealName           string
	userDepartment         string
	userRoleChecks         []bool
	userPhone              string
	userEmail              string
	userStatus             string
	userPassword           string

	accountMenuOpen bool
	profileOpen     bool
	passwordOpen    bool
	profileName     string
	profilePhone    string
	profileEmail    string
	currentPassword string
	newPassword     string
	confirmPassword string
	accountMessage  string

	notificationOpen     bool
	notificationUnread   bool
	notificationCategory string
	notificationLoading  bool
	notificationPage     api.NotificationPage
	notificationError    string
	notificationStatus   string
	notificationCancel   context.CancelFunc
	notificationRetry    time.Duration
}

func newApp(client platformAPI, secrets secretStore, prefs preferences) *app {
	a := &app{api: client, secrets: secrets, prefs: prefs, opener: mygoShellOpener{}, screen: screenRestoring}
	a.update = func(fn func()) { fn() }
	a.async = func(fn func()) { go fn() }
	a.now = time.Now
	a.notificationRetry = 60 * time.Second
	a.adminPageSize = 10
	if prefs != nil {
		a.username = prefs.RememberedUsername()
		a.remember = a.username != ""
	}
	return a
}

func (a *app) post(fn func()) { a.update(fn) }

func (a *app) restoreSession() {
	a.pending = true
	a.async(func() {
		raw, err := a.secrets.Get(accessTokenKey)
		if err != nil || len(raw) == 0 {
			a.post(func() { a.showLogin("") })
			return
		}
		token := string(raw)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		user, err := a.api.Me(ctx, token)
		if err != nil {
			_ = a.secrets.Delete(accessTokenKey)
			a.post(func() { a.showLogin(sessionError(err)) })
			return
		}
		projects, err := a.api.Projects(ctx, token)
		if err != nil {
			if errors.Is(err, api.ErrUnauthorized) {
				_ = a.secrets.Delete(accessTokenKey)
				a.post(func() { a.showLogin("登录已失效，请重新登录") })
				return
			}
			a.post(func() { a.showLogin(err.Error()) })
			return
		}
		menus, err := a.api.PortalMenus(ctx, token)
		if err != nil {
			if errors.Is(err, api.ErrUnauthorized) {
				_ = a.secrets.Delete(accessTokenKey)
				a.post(func() { a.showLogin("登录已失效，请重新登录") })
				return
			}
			a.post(func() { a.showLogin(err.Error()) })
			return
		}
		a.post(func() { a.showWorkbench(token, user, projects, menus) })
	})
}

func (a *app) submitLogin() {
	if a.pending {
		return
	}
	if strings.TrimSpace(a.username) == "" || a.password == "" {
		a.errorMessage = "请输入工号和密码"
		return
	}
	if !a.verified {
		a.errorMessage = "请先完成滑动验证"
		return
	}
	a.pending = true
	a.errorMessage = ""
	username, password, remember := a.username, a.password, a.remember
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		login, err := a.api.Login(ctx, username, password)
		if err == nil {
			err = a.secrets.Set(accessTokenKey, []byte(login.AccessToken))
		}
		var projects []api.Project
		var menus []api.PortalMenuGroup
		if err == nil {
			projects, err = a.api.Projects(ctx, login.AccessToken)
		}
		if err == nil {
			menus, err = a.api.PortalMenus(ctx, login.AccessToken)
		}
		if err != nil {
			if login.AccessToken != "" {
				_ = a.secrets.Delete(accessTokenKey)
			}
			a.post(func() {
				a.pending = false
				a.password = ""
				a.resetSlider()
				a.errorMessage = loginError(err)
			})
			return
		}
		if a.prefs != nil {
			if remember {
				_ = a.prefs.SetRememberedUsername(strings.TrimSpace(username))
			} else {
				_ = a.prefs.SetRememberedUsername("")
			}
		}
		a.post(func() { a.showWorkbench(login.AccessToken, login.User, projects, menus) })
	})
}

func (a *app) startNotificationStream() {
	a.stopNotificationStream()
	if a.watch == nil || a.token == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.notificationCancel = cancel
	token, retry := a.token, a.notificationRetry
	a.watch(func() {
		for {
			a.post(func() { a.notificationStatus = "正在连接实时通知" })
			err := a.api.SubscribeNotifications(ctx, token, func(summary api.NotificationSummary) {
				a.post(func() {
					a.notificationPage.UnreadTotal = summary.UnreadTotal
					a.notificationPage.CriticalUnread = summary.CriticalUnread
					a.notificationStatus = "实时通知已连接"
					if a.notificationOpen {
						a.refreshNotifications()
					}
				})
			})
			if ctx.Err() != nil {
				return
			}
			a.post(func() {
				a.notificationStatus = "实时连接重试中 · 已降级为定时同步"
				a.refreshNotifications()
			})
			timer := time.NewTimer(retry)
			select {
			case <-ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}
				return
			case <-timer.C:
			}
			_ = err
		}
	})
}

func (a *app) stopNotificationStream() {
	if a.notificationCancel != nil {
		a.notificationCancel()
		a.notificationCancel = nil
	}
	a.notificationStatus = ""
}

func (a *app) toggleNotifications() {
	a.notificationOpen = !a.notificationOpen
	if a.notificationOpen {
		a.refreshNotifications()
	}
}

func (a *app) refreshNotifications() {
	if a.notificationLoading {
		return
	}
	a.notificationLoading, a.notificationError = true, ""
	token, unreadOnly, category := a.token, a.notificationUnread, notificationCategoryCode(a.notificationCategory)
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		page, err := a.api.Notifications(ctx, token, unreadOnly, category)
		a.post(func() {
			a.notificationLoading = false
			if err != nil {
				a.notificationError = "通知服务暂不可用"
				return
			}
			a.notificationPage, a.notificationError = page, ""
		})
	})
}

func (a *app) openNotification(notification api.Notification) {
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		var err error
		if !notification.Read {
			err = a.api.MarkNotificationRead(ctx, a.token, notification.ID)
		}
		a.post(func() {
			if err != nil {
				a.notificationError = "通知状态同步失败"
				return
			}
			if notification.TargetURL != "" {
				a.launchPlatformPath(notification.TargetURL, "通知目标地址无效", "无法打开通知目标：")
			}
			a.refreshNotifications()
		})
	})
}

func (a *app) markAllNotificationsRead() {
	if a.notificationLoading {
		return
	}
	a.notificationLoading = true
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		err := a.api.MarkAllNotificationsRead(ctx, a.token)
		a.post(func() {
			a.notificationLoading = false
			if err != nil {
				a.notificationError = "全部已读操作失败"
				return
			}
			a.refreshNotifications()
		})
	})
}

func (a *app) openPlatformMenu(menu api.PortalMenu) {
	a.activeMenu = menu
	a.screen = screenPlatformAdmin
	a.adminLoadID++
	a.adminLoading = false
	a.errorMessage, a.adminSearch, a.adminError, a.adminPage = "", "", "", 0
	if menu.Path == "/dictionaries" {
		a.dictionaryResource, a.dictionarySelectedType = "dictionaries", ""
	}
	if menu.Path == "/projects" {
		a.loadProjectsAdmin()
		return
	}
	if menu.Path == "/users" {
		a.loadUsersAdmin()
		return
	}
	if resource := adminResourceForPath(menu.Path); resource != "" {
		a.loadAdminResource(resource)
	}
}

func adminResourceForPath(path string) string {
	switch path {
	case "/configs":
		return "configs"
	case "/logs":
		return "logs"
	case "/campuses":
		return "campuses"
	case "/users":
		return "users"
	case "/roles":
		return "roles"
	case "/departments":
		return "departments"
	case "/dictionaries":
		return "dictionaries"
	case "/medications":
		return "medications"
	case "/files":
		return "files"
	default:
		return ""
	}
}

func (a *app) loadAdminResource(resource string) {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token := a.token
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resources, err := a.api.AdminResources(ctx, token)
		var rows api.AdminRows
		var projects []api.Project
		if err == nil {
			rows, err = a.api.AdminRows(ctx, token, resource, 0)
		}
		if err == nil && resource == "campuses" {
			projects, err = a.api.Projects(ctx, token)
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != pathForAdminResource(resource) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminResources = make(map[string]api.AdminResource, len(resources))
			for _, item := range resources {
				a.adminResources[item.Key] = item
			}
			a.adminRows, a.adminTotal = rows.Rows, rows.Total
			if resource == "campuses" {
				a.projects = projects
			}
		})
	})
}

func pathForAdminResource(resource string) string {
	if resource == "dictionary-items" {
		return "/dictionaries"
	}
	return "/" + resource
}

func (a *app) loadUsersAdmin() {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token, selectedID := a.token, a.userProjectID
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resources, err := a.api.AdminResources(ctx, token)
		var projects []api.Project
		if err == nil {
			projects, err = a.api.Projects(ctx, token)
		}
		if selectedID <= 0 && len(projects) > 0 {
			selectedID = projects[0].ID
		}
		var rows api.AdminRows
		var options api.UserAdminOptions
		if err == nil && selectedID > 0 {
			rows, err = a.api.AdminRows(ctx, token, "users", selectedID)
		}
		if err == nil && selectedID > 0 {
			options, err = a.api.UserAdminOptions(ctx, token, selectedID)
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != "/users" || (a.userProjectID > 0 && selectedID != a.userProjectID) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminResources = make(map[string]api.AdminResource, len(resources))
			for _, item := range resources {
				a.adminResources[item.Key] = item
			}
			a.projects, a.userProjectID, a.userOptions = projects, selectedID, options
			a.userProjectSelection = a.userProjectLabel(selectedID)
			a.adminRows, a.adminTotal = rows.Rows, rows.Total
		})
	})
}

func (a *app) userProjectLabel(id int64) string {
	for _, project := range a.projects {
		if project.ID == id {
			return project.Name + "（" + project.Code + "）"
		}
	}
	return ""
}

func userDepartmentLabel(department api.DepartmentOption) string {
	return fmt.Sprintf("%s（#%d）", department.Name, department.ID)
}

func (a *app) selectUserProject(id int64) {
	if id <= 0 || id == a.userProjectID {
		return
	}
	a.userProjectID, a.userProjectSelection, a.adminPage = id, a.userProjectLabel(id), 0
	a.loadUsersAdmin()
}

func (a *app) loadProjectsAdmin() {
	a.adminLoadID++
	loadID := a.adminLoadID
	a.adminLoading, a.adminError = true, ""
	token := a.token
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		resources, err := a.api.AdminResources(ctx, token)
		var projects []api.Project
		if err == nil {
			projects, err = a.api.Projects(ctx, token)
		}
		a.post(func() {
			if loadID != a.adminLoadID || a.activeMenu.Path != "/projects" {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminResources = make(map[string]api.AdminResource, len(resources))
			for _, item := range resources {
				a.adminResources[item.Key] = item
			}
			a.projects, a.adminTotal = projects, len(projects)
		})
	})
}

func (a *app) openProjectForm(project *api.Project) {
	a.projectFormOpen, a.projectEditingID = true, 0
	a.projectName, a.projectDescription, a.projectBaseURL, a.projectEnabled = "", "", "", true
	if project == nil {
		return
	}
	a.projectEditingID, a.projectName, a.projectDescription, a.projectBaseURL, a.projectEnabled = project.ID, project.Name, project.Description, project.BaseURL, project.Enabled
}

func (a *app) submitProject() {
	if a.adminLoading {
		return
	}
	if strings.TrimSpace(a.projectName) == "" {
		a.adminError = "项目名称不能为空"
		return
	}
	address := strings.TrimSpace(a.projectBaseURL)
	if address != "" {
		parsed, err := url.ParseRequestURI(address)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			a.adminError = "访问地址必须是有效的 HTTP(S) URL"
			return
		}
	}
	project := api.Project{ID: a.projectEditingID, Name: a.projectName, Description: a.projectDescription, BaseURL: address, Enabled: a.projectEnabled}
	token := a.token
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if project.ID > 0 {
			err = a.api.UpdateProject(ctx, token, project)
		} else {
			_, err = a.api.CreateProject(ctx, token, project)
		}
		a.post(func() {
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.projectFormOpen = false
			a.loadProjectsAdmin()
		})
	})
}

func (a *app) requestDelete(resource string, id int64, label string) {
	a.deleteResource, a.deleteID, a.deleteLabel, a.deleteConfirmOpen = resource, id, label, true
}

func (a *app) confirmDelete() {
	if a.adminLoading || a.deleteID <= 0 {
		return
	}
	resource, id, token := a.deleteResource, a.deleteID, a.token
	projectID := int64(0)
	if resource == "users" {
		projectID = a.userProjectID
	}
	a.adminLoadID++
	mutationID, path := a.adminLoadID, a.activeMenu.Path
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if resource == "projects" {
			err = a.api.DeleteProject(ctx, token, id)
		} else {
			err = a.api.DeleteAdminRow(ctx, token, resource, id, projectID)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || (resource == "users" && projectID != a.userProjectID) {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.deleteConfirmOpen = false
			if resource == "projects" {
				a.loadProjectsAdmin()
			} else if resource == "users" {
				a.loadUsersAdmin()
			} else {
				a.loadAdminResource(resource)
			}
		})
	})
}

func (a *app) openUserForm(row map[string]any) {
	a.userFormOpen, a.adminEditingID = true, 0
	a.userEmployeeNo, a.userRealName, a.userDepartment = "", "", ""
	a.userPhone, a.userEmail, a.userStatus, a.userPassword = "", "", "正常", ""
	a.userRoleChecks = make([]bool, len(a.userOptions.Roles))
	if row == nil {
		return
	}
	a.adminEditingID = adminInt64(row["user_id"])
	a.userEmployeeNo, a.userRealName = adminString(row["employee_no"]), adminString(row["real_name"])
	a.userPhone, a.userEmail = adminString(row["phonenumber"]), adminString(row["email"])
	a.userStatus = dictionaryStatusLabel(row["status"])
	deptID := adminInt64(row["dept_id"])
	for _, department := range a.userOptions.Departments {
		if department.ID == deptID {
			a.userDepartment = userDepartmentLabel(department)
		}
	}
	selected := map[int64]bool{}
	for _, value := range strings.Split(adminString(row["role_ids"]), ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
			selected[id] = true
		}
	}
	for index, role := range a.userOptions.Roles {
		a.userRoleChecks[index] = selected[role.ID]
	}
}

func (a *app) submitUser() {
	if a.adminLoading {
		return
	}
	employeeNo, realName := strings.TrimSpace(a.userEmployeeNo), strings.TrimSpace(a.userRealName)
	if a.userProjectID <= 0 || employeeNo == "" || realName == "" || a.userDepartment == "" {
		a.adminError = "项目、工号、姓名和部门不能为空"
		return
	}
	if a.adminEditingID == 0 && a.userPassword == "" {
		a.adminError = "新增用户必须设置初始密码"
		return
	}
	deptID := int64(0)
	for _, department := range a.userOptions.Departments {
		if userDepartmentLabel(department) == a.userDepartment {
			deptID = department.ID
		}
	}
	roleIDs := make([]string, 0)
	for index, role := range a.userOptions.Roles {
		if index < len(a.userRoleChecks) && a.userRoleChecks[index] {
			roleIDs = append(roleIDs, strconv.FormatInt(role.ID, 10))
		}
	}
	status := "0"
	if a.userStatus == "停用" {
		status = "1"
	}
	values := map[string]string{"projectId": strconv.FormatInt(a.userProjectID, 10), "employeeNo": employeeNo, "realName": realName, "deptId": strconv.FormatInt(deptID, 10), "roleIds": strings.Join(roleIDs, ","), "phonenumber": strings.TrimSpace(a.userPhone), "email": strings.TrimSpace(a.userEmail), "status": status, "password": a.userPassword}
	id, token, projectID := a.adminEditingID, a.token, a.userProjectID
	a.adminLoadID++
	mutationID, path := a.adminLoadID, a.activeMenu.Path
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			err = a.api.UpdateAdminRow(ctx, token, "users", id, values)
		} else {
			err = a.api.CreateAdminRow(ctx, token, "users", values)
		}
		a.post(func() {
			if mutationID != a.adminLoadID || path != a.activeMenu.Path || projectID != a.userProjectID {
				return
			}
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.userPassword, a.userFormOpen = "", false
			a.loadUsersAdmin()
		})
	})
}

func (a *app) openCampusForm(row map[string]any) {
	a.adminEditingID, a.campusFormOpen = 0, true
	a.campusName, a.campusDescription, a.campusEnabled = "", "", true
	a.campusProjectIDs = map[int64]bool{}
	if row != nil {
		a.adminEditingID = adminInt64(row["campus_id"])
		a.campusName, a.campusDescription = adminString(row["name"]), adminString(row["description"])
		a.campusEnabled = adminBool(row["enabled"])
		for _, item := range strings.Split(adminString(row["project_ids"]), ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64); err == nil {
				a.campusProjectIDs[id] = true
			}
		}
	}
	a.campusProjectChecks = make([]bool, len(a.projects))
	for index, project := range a.projects {
		a.campusProjectChecks[index] = a.campusProjectIDs[project.ID]
	}
}

func (a *app) submitCampus() {
	if a.adminLoading {
		return
	}
	if strings.TrimSpace(a.campusName) == "" {
		a.adminError = "院区名称不能为空"
		return
	}
	ids := make([]string, 0)
	for index, project := range a.projects {
		if index < len(a.campusProjectChecks) && a.campusProjectChecks[index] {
			ids = append(ids, strconv.FormatInt(project.ID, 10))
		}
	}
	values := map[string]string{"name": a.campusName, "description": a.campusDescription, "enabled": strconv.FormatBool(a.campusEnabled), "projectIds": strings.Join(ids, ",")}
	id, token := a.adminEditingID, a.token
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			err = a.api.UpdateAdminRow(ctx, token, "campuses", id, values)
		} else {
			err = a.api.CreateAdminRow(ctx, token, "campuses", values)
		}
		a.post(func() {
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.campusFormOpen = false
			a.loadAdminResource("campuses")
		})
	})
}

func (a *app) openDictionaryItems(dictType string) {
	a.dictionaryResource, a.dictionarySelectedType = "dictionary-items", dictType
	a.adminSearch, a.adminPage = "", 0
	a.loadAdminResource("dictionary-items")
}

func (a *app) closeDictionaryItems() {
	a.dictionaryResource, a.dictionarySelectedType = "dictionaries", ""
	a.adminSearch, a.adminPage = "", 0
	a.loadAdminResource("dictionaries")
}

func (a *app) openDictionaryForm(resource string, row map[string]any) {
	a.dictionaryResource, a.dictionaryFormOpen, a.adminEditingID = resource, true, 0
	a.dictionaryName, a.dictionaryType, a.dictionaryStatus = "", "", "正常"
	a.dictionaryRemark, a.dictionarySort, a.dictionaryLabel, a.dictionaryValue = "", "0", "", ""
	if resource == "dictionary-items" {
		a.dictionaryType = a.dictionarySelectedType
	}
	if row == nil {
		return
	}
	if resource == "dictionaries" {
		a.adminEditingID, a.dictionaryName, a.dictionaryType = adminInt64(row["dict_id"]), adminString(row["dict_name"]), adminString(row["dict_type"])
	} else {
		a.adminEditingID = adminInt64(row["dict_code"])
		a.dictionarySort, a.dictionaryLabel = adminString(row["dict_sort"]), adminString(row["dict_label"])
		a.dictionaryValue, a.dictionaryType = adminString(row["dict_value"]), adminString(row["dict_type"])
	}
	a.dictionaryStatus = dictionaryStatusLabel(row["status"])
	a.dictionaryRemark = adminString(row["remark"])
}

func (a *app) submitDictionary() {
	resource := a.dictionaryResource
	if a.adminLoading {
		return
	}
	status := "0"
	if a.dictionaryStatus == "停用" {
		status = "1"
	}
	values := map[string]string{"dictType": strings.TrimSpace(a.dictionaryType), "status": status, "remark": a.dictionaryRemark}
	if resource == "dictionaries" {
		if strings.TrimSpace(a.dictionaryName) == "" || values["dictType"] == "" {
			a.adminError = "字典名称和字典类型不能为空"
			return
		}
		values["dictName"] = a.dictionaryName
	} else {
		if strings.TrimSpace(a.dictionaryLabel) == "" || strings.TrimSpace(a.dictionaryValue) == "" || values["dictType"] == "" {
			a.adminError = "标签、值和字典类型不能为空"
			return
		}
		values["dictSort"], values["dictLabel"], values["dictValue"] = a.dictionarySort, a.dictionaryLabel, a.dictionaryValue
	}
	id, token := a.adminEditingID, a.token
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			err = a.api.UpdateAdminRow(ctx, token, resource, id, values)
		} else {
			err = a.api.CreateAdminRow(ctx, token, resource, values)
		}
		a.post(func() {
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.dictionaryFormOpen = false
			a.loadAdminResource(resource)
		})
	})
}

func adminBool(value any) bool {
	text := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(fmt.Sprint(value), ".0")))
	return text == "1" || text == "true"
}

func dictionaryStatusLabel(value any) string {
	if strings.TrimSpace(strings.TrimSuffix(fmt.Sprint(value), ".0")) == "1" {
		return "停用"
	}
	return "正常"
}

func (a *app) openConfigForm(row map[string]any) {
	a.adminFormOpen, a.adminEditingID = true, 0
	a.configName, a.configKey, a.configValue, a.configType, a.configRemark = "", "", "", "Y", ""
	if row == nil {
		return
	}
	a.adminEditingID = adminInt64(row["config_id"])
	a.configName, a.configKey, a.configValue = adminString(row["config_name"]), adminString(row["config_key"]), adminString(row["config_value"])
	a.configType, a.configRemark = adminString(row["config_type"]), adminString(row["remark"])
}

func (a *app) submitConfig() {
	if a.adminLoading {
		return
	}
	if strings.TrimSpace(a.configName) == "" || strings.TrimSpace(a.configKey) == "" {
		a.adminError = "配置名称和参数键不能为空"
		return
	}
	values := map[string]string{"configName": a.configName, "configKey": a.configKey, "configValue": a.configValue, "configType": a.configType, "remark": a.configRemark}
	id, token := a.adminEditingID, a.token
	a.adminLoading, a.adminError = true, ""
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var err error
		if id > 0 {
			err = a.api.UpdateAdminRow(ctx, token, "configs", id, values)
		} else {
			err = a.api.CreateAdminRow(ctx, token, "configs", values)
		}
		a.post(func() {
			a.adminLoading = false
			if err != nil {
				a.adminError = err.Error()
				return
			}
			a.adminFormOpen = false
			a.loadAdminResource("configs")
		})
	})
}

func adminString(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}
func adminInt64(value any) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSuffix(fmt.Sprint(value), ".0"), 10, 64)
	return parsed
}

func (a *app) closePlatformMenu() {
	a.activeMenu = api.PortalMenu{}
	a.screen = screenWorkbench
}

func (a *app) openProfile() {
	a.accountMenuOpen, a.profileOpen, a.passwordOpen = false, true, false
	a.profileName, a.profilePhone, a.profileEmail = a.user.RealName, a.user.Phone, a.user.Email
	a.accountMessage = ""
}

func (a *app) openPassword() {
	a.accountMenuOpen, a.passwordOpen, a.profileOpen = false, true, false
	a.currentPassword, a.newPassword, a.confirmPassword, a.accountMessage = "", "", "", ""
}

func (a *app) submitProfile() {
	if a.pending {
		return
	}
	if strings.TrimSpace(a.profileName) == "" {
		a.accountMessage = "姓名不能为空"
		return
	}
	a.pending, a.accountMessage = true, ""
	name, phone, email, token := a.profileName, a.profilePhone, a.profileEmail, a.token
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		updated, err := a.api.UpdateProfile(ctx, token, name, phone, email)
		a.post(func() {
			a.pending = false
			if err != nil {
				a.accountMessage = err.Error()
				return
			}
			a.user.RealName, a.user.Phone, a.user.Email = updated.RealName, updated.Phone, updated.Email
			a.profileOpen, a.accountMessage = false, "个人信息已更新"
		})
	})
}

func (a *app) submitPassword() {
	if a.pending {
		return
	}
	if a.currentPassword == "" {
		a.accountMessage = "请输入原密码"
		return
	}
	if a.newPassword != a.confirmPassword {
		a.accountMessage = "两次输入的新密码不一致"
		return
	}
	if len([]rune(a.newPassword)) < 8 {
		a.accountMessage = "新密码至少需要8个字符"
		return
	}
	a.pending, a.accountMessage = true, ""
	current, next, token := a.currentPassword, a.newPassword, a.token
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.ChangePassword(ctx, token, current, next)
		a.post(func() {
			a.pending = false
			a.currentPassword, a.newPassword, a.confirmPassword = "", "", ""
			if err != nil {
				a.accountMessage = err.Error()
				return
			}
			a.passwordOpen, a.accountMessage = false, "密码已修改，其他登录会话已退出"
		})
	})
}

func (a *app) logout() {
	if a.pending {
		return
	}
	a.pending = true
	a.stopNotificationStream()
	token := a.token
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = a.api.Logout(ctx, token)
		_ = a.secrets.Delete(accessTokenKey)
		a.post(func() { a.showLogin("") })
	})
}

func (a *app) showLogin(message string) {
	a.stopNotificationStream()
	a.screen, a.pending = screenLogin, false
	a.token, a.password = "", ""
	a.user, a.projects, a.menuGroups, a.activeMenu = api.User{}, nil, nil, api.PortalMenu{}
	a.accountMenuOpen, a.profileOpen, a.passwordOpen, a.notificationOpen = false, false, false, false
	a.currentPassword, a.newPassword, a.confirmPassword = "", "", ""
	a.errorMessage, a.accountMessage = message, ""
	a.resetSlider()
}

func (a *app) showWorkbench(token string, user api.User, projects []api.Project, menus []api.PortalMenuGroup) {
	a.screen, a.pending = screenWorkbench, false
	a.token, a.user, a.projects, a.menuGroups, a.activeMenu = token, user, projects, menus, api.PortalMenu{}
	a.projectPage, a.notificationUnread = 0, true
	a.notificationCategory = "全部类型"
	a.notificationPage, a.notificationError = api.NotificationPage{}, ""
	a.password, a.errorMessage, a.accountMessage = "", "", ""
	a.resetSlider()
	a.startNotificationStream()
}

func (a *app) resetSlider() { a.slider, a.verified = ui.Point{}, false }

func loginError(err error) string {
	switch {
	case errors.Is(err, api.ErrUnauthorized):
		return "工号或密码错误"
	case errors.Is(err, api.ErrForbidden):
		return "当前账号没有访问权限"
	case errors.Is(err, errors.ErrUnsupported):
		return "系统安全凭据存储不可用，无法安全保存登录状态"
	case err == nil:
		return ""
	default:
		return err.Error()
	}
}

func sessionError(err error) string {
	if errors.Is(err, api.ErrUnauthorized) {
		return "登录已失效，请重新登录"
	}
	return loginError(err)
}

// mygoSecretStore 让令牌只进入操作系统凭据存储。
type mygoShellOpener struct{}

func (mygoShellOpener) OpenExternal(target string) error { return mygo.Shell.OpenExternal(target) }

type mygoSecretStore struct{}

func (mygoSecretStore) Get(key string) ([]byte, error)     { return mygo.Secrets.Get(key) }
func (mygoSecretStore) Set(key string, value []byte) error { return mygo.Secrets.Set(key, value) }
func (mygoSecretStore) Delete(key string) error            { return mygo.Secrets.Delete(key) }
