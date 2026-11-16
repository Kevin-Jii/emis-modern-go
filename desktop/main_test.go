package main

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"emis-desktop/internal/api"
	"github.com/egoist/mygo/ui"
)

type fakeAPI struct {
	login                        api.LoginData
	me                           api.User
	projects                     []api.Project
	menus                        []api.PortalMenuGroup
	loginErr, meErr, projectsErr error
	profileErr, passwordErr      error
	notifications                api.NotificationPage
	summaries                    []api.NotificationSummary
	subscribeCalls               atomic.Int32
	profileCalls, passwordCalls  int
	readCalls, readAllCalls      int
	adminRows                    api.AdminRows
	adminRowsByResource          map[string]api.AdminRows
	adminRowsByProject           map[int64]api.AdminRows
	adminResources               []api.AdminResource
	userOptions                  api.UserAdminOptions
	userOptionsByProject         map[int64]api.UserAdminOptions
	lastAdminProjectID           int64
	adminCreateCalls             int
	adminUpdateCalls             int
	adminDeleteCalls             int
	lastAdminResource            string
	lastAdminID                  int64
	lastAdminValues              map[string]string
	projectCreateCalls           int
	projectUpdateCalls           int
	projectDeleteCalls           int
	logoutCalls                  int
}

func (f *fakeAPI) Login(context.Context, string, string) (api.LoginData, error) {
	return f.login, f.loginErr
}
func (f *fakeAPI) Me(context.Context, string) (api.User, error) { return f.me, f.meErr }
func (f *fakeAPI) Projects(context.Context, string) ([]api.Project, error) {
	return f.projects, f.projectsErr
}
func (f *fakeAPI) CreateProject(_ context.Context, _ string, project api.Project) (api.Project, error) {
	f.projectCreateCalls++
	project.ID = 99
	return project, nil
}
func (f *fakeAPI) UpdateProject(context.Context, string, api.Project) error {
	f.projectUpdateCalls++
	return nil
}
func (f *fakeAPI) DeleteProject(context.Context, string, int64) error {
	f.projectDeleteCalls++
	return nil
}
func (f *fakeAPI) PortalMenus(context.Context, string) ([]api.PortalMenuGroup, error) {
	return f.menus, nil
}
func (f *fakeAPI) AdminResources(context.Context, string) ([]api.AdminResource, error) {
	return f.adminResources, nil
}
func (f *fakeAPI) AdminRows(_ context.Context, _ string, resource string, projectID int64) (api.AdminRows, error) {
	f.lastAdminProjectID = projectID
	if rows, ok := f.adminRowsByProject[projectID]; ok && resource == "users" {
		return rows, nil
	}
	if rows, ok := f.adminRowsByResource[resource]; ok {
		return rows, nil
	}
	return f.adminRows, nil
}
func (f *fakeAPI) UserAdminOptions(_ context.Context, _ string, projectID int64) (api.UserAdminOptions, error) {
	f.lastAdminProjectID = projectID
	if options, ok := f.userOptionsByProject[projectID]; ok {
		return options, nil
	}
	return f.userOptions, nil
}
func (f *fakeAPI) CreateAdminRow(_ context.Context, _ string, resource string, values map[string]string) error {
	f.adminCreateCalls++
	f.lastAdminResource, f.lastAdminValues = resource, values
	return nil
}
func (f *fakeAPI) UpdateAdminRow(_ context.Context, _ string, resource string, id int64, values map[string]string) error {
	f.adminUpdateCalls++
	f.lastAdminResource, f.lastAdminID, f.lastAdminValues = resource, id, values
	return nil
}
func (f *fakeAPI) DeleteAdminRow(_ context.Context, _ string, resource string, id, projectID int64) error {
	f.adminDeleteCalls++
	f.lastAdminResource, f.lastAdminID, f.lastAdminProjectID = resource, id, projectID
	return nil
}
func (f *fakeAPI) Notifications(context.Context, string, bool, string) (api.NotificationPage, error) {
	return f.notifications, nil
}
func (f *fakeAPI) SubscribeNotifications(ctx context.Context, _ string, callback func(api.NotificationSummary)) error {
	f.subscribeCalls.Add(1)
	for _, summary := range f.summaries {
		callback(summary)
	}
	<-ctx.Done()
	return ctx.Err()
}
func (f *fakeAPI) MarkNotificationRead(context.Context, string, int64) error {
	f.readCalls++
	return nil
}
func (f *fakeAPI) MarkAllNotificationsRead(context.Context, string) error {
	f.readAllCalls++
	return nil
}
func (f *fakeAPI) UpdateProfile(_ context.Context, _ string, name, phone, email string) (api.User, error) {
	f.profileCalls++
	return api.User{RealName: name, Phone: phone, Email: email}, f.profileErr
}
func (f *fakeAPI) ChangePassword(context.Context, string, string, string) error {
	f.passwordCalls++
	return f.passwordErr
}
func (f *fakeAPI) ResolveURL(path string) (string, error) {
	return "https://platform.example" + path, nil
}
func (f *fakeAPI) Logout(context.Context, string) error { f.logoutCalls++; return nil }

type memorySecrets struct {
	mu    sync.Mutex
	value []byte
	err   error
}

func (s *memorySecrets) Get(string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.value...), s.err
}
func (s *memorySecrets) Set(_ string, v []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = append([]byte(nil), v...)
	return s.err
}
func (s *memorySecrets) Delete(string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = nil
	return nil
}

type memoryPrefs struct{ username string }

func (p *memoryPrefs) RememberedUsername() string           { return p.username }
func (p *memoryPrefs) SetRememberedUsername(v string) error { p.username = v; return nil }

func eventually(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !condition() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !condition() {
		t.Fatal("等待异步状态更新超时")
	}
}

func TestLoginViewValidationAndPasswordVisibility(t *testing.T) {
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{username: "admin"})
	a.async = func(fn func()) { fn() }
	a.showLogin("")
	tt := ui.NewTester(a.view, 1280, 800)
	if !tt.HasText("登录认证平台") || !tt.HasText("一处身份，") || !tt.HasText("记住账号") {
		t.Fatalf("登录关键文本缺失: %q", tt.Texts())
	}
	if err := tt.Click("登录平台"); err != nil {
		t.Fatal(err)
	}
	if a.errorMessage != "请输入工号和密码" {
		t.Fatalf("校验错误: %q", a.errorMessage)
	}
	if err := tt.Click("密码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("secret")
	if err := tt.Click("显示密码"); err != nil {
		t.Fatal(err)
	}
	if !a.showPassword {
		t.Fatal("密码显隐未切换")
	}
}

func TestLoginSuccessPersistsTokenAndShowsWorkbench(t *testing.T) {
	service := &fakeAPI{
		login:    api.LoginData{AccessToken: "token", User: api.User{ID: 1, RealName: "管理员", EmployeeNo: "A001"}},
		projects: []api.Project{{ID: 2, Name: "急诊系统", Enabled: true}},
	}
	secrets, prefs := &memorySecrets{}, &memoryPrefs{}
	a := newApp(service, secrets, prefs)
	a.async = func(fn func()) { fn() }
	a.showLogin("")
	a.username, a.password, a.remember, a.verified = "A001", "secret", true, true
	a.submitLogin()
	eventually(t, func() bool { return a.screen == screenWorkbench })
	if string(secrets.value) != "token" || prefs.username != "A001" || a.password != "" {
		t.Fatalf("登录持久化状态错误: token=%q prefs=%q password=%q", secrets.value, prefs.username, a.password)
	}
	tt := ui.NewTester(a.view, 1280, 800)
	if !tt.HasText("急诊系统") || !tt.HasText("认证服务在线") || !tt.HasText("管理员") {
		t.Fatalf("工作台关键文本缺失: %q", tt.Texts())
	}
}

func TestNotificationStreamStartsUpdatesAndStops(t *testing.T) {
	service := &fakeAPI{summaries: []api.NotificationSummary{{UnreadTotal: 4, CriticalUnread: 1}}}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	updates := make(chan func(), 8)
	a.update = func(fn func()) { updates <- fn }
	a.watch = func(fn func()) { go fn() }
	a.showWorkbench("token", api.User{RealName: "管理员"}, nil, nil)
	deadline := time.After(time.Second)
	for a.notificationPage.UnreadTotal != 4 {
		select {
		case fn := <-updates:
			fn()
		case <-deadline:
			t.Fatal("实时摘要更新超时")
		}
	}
	if a.notificationStatus != "实时通知已连接" || service.subscribeCalls.Load() != 1 {
		t.Fatalf("实时状态错误: %q calls=%d", a.notificationStatus, service.subscribeCalls.Load())
	}
	a.showLogin("")
	if a.notificationCancel != nil || a.notificationStatus != "" {
		t.Fatalf("通知订阅未停止: cancel=%v status=%q", a.notificationCancel != nil, a.notificationStatus)
	}
}

func TestNotificationCenterLoadsAndMarksRead(t *testing.T) {
	service := &fakeAPI{notifications: api.NotificationPage{Rows: []api.Notification{{ID: 8, Category: "BED", Title: "新床位可用", Content: "急诊留观区", OccurredAt: "2026-11-13 18:40"}}, UnreadTotal: 1}}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{RealName: "管理员", EmployeeNo: "A001"}, nil, nil)
	tt := ui.NewTester(a.view, 1024, 768)
	if err := tt.Click("消息中心"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.notificationOpen || !tt.HasText("新床位可用") || !tt.HasText("全部标为已读") {
		t.Fatalf("通知中心内容缺失: %q", tt.Texts())
	}
	if err := tt.Click("床位提醒：新床位可用"); err != nil {
		t.Fatal(err)
	}
	if service.readCalls != 1 {
		t.Fatalf("单条已读调用次数: %d", service.readCalls)
	}
	if err := tt.Click("全部标为已读"); err != nil {
		t.Fatal(err)
	}
	if service.readAllCalls != 1 {
		t.Fatalf("全部已读调用次数: %d", service.readAllCalls)
	}
}

func TestNativeAdminLogsAndConfigForm(t *testing.T) {
	service := &fakeAPI{
		adminResources: []api.AdminResource{{Key: "configs", Label: "配置管理", Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}}, {Key: "logs", Label: "系统日志", ReadOnly: true, Permissions: api.AdminPermissions{Read: true}}},
		adminRows:      api.AdminRows{Rows: []map[string]any{{"config_id": float64(1), "config_name": "平台主题", "config_key": "theme", "config_value": "dark", "config_type": "Y"}}, Total: 1},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 1, GroupName: "系统设置", Name: "配置管理", Path: "/configs"})
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("平台主题") || !tt.HasText("新增配置") || !tt.HasText("共 1 条") {
		t.Fatalf("配置原生列表缺失: %q", tt.Texts())
	}
	if err := tt.Click("新增配置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("保存配置") || !a.adminFormOpen {
		t.Fatalf("配置表单未打开: %q", tt.Texts())
	}
	a.configName, a.configKey, a.configValue = "新配置", "new.key", "value"
	a.submitConfig()
	if service.adminCreateCalls != 1 || a.adminFormOpen {
		t.Fatalf("配置创建失败: calls=%d open=%v", service.adminCreateCalls, a.adminFormOpen)
	}
	a.requestDelete("configs", 1, "平台主题")
	tt.Frame()
	if !tt.HasText("删除后无法恢复。确定删除“平台主题”吗？") {
		t.Fatalf("配置删除确认缺失: %q", tt.Texts())
	}
	a.confirmDelete()
	if service.adminDeleteCalls != 1 || a.deleteConfirmOpen {
		t.Fatalf("配置删除失败: calls=%d open=%v", service.adminDeleteCalls, a.deleteConfirmOpen)
	}

	service.adminRows = api.AdminRows{Rows: []map[string]any{{"username": "admin", "module": "configs", "action": "update", "path": "/api/v1/admin/configs/1", "create_time": "2026-11-16 18:00"}}, Total: 1}
	a.openPlatformMenu(api.PortalMenu{ID: 2, GroupName: "系统设置", Name: "系统日志", Path: "/logs"})
	tt.Frame()
	if !tt.HasText("admin") || !tt.HasText("请求路径") || tt.HasText("新增配置") {
		t.Fatalf("日志只读列表错误: %q", tt.Texts())
	}
}

func TestNativeProjectManagementAndDeleteConfirmation(t *testing.T) {
	service := &fakeAPI{
		projects:       []api.Project{{ID: 7, Code: "PRJ-7", Name: "急诊系统", Description: "急诊业务", BaseURL: "https://er.example.com", Enabled: true}},
		adminResources: []api.AdminResource{{Key: "projects", Label: "项目管理", Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}}},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 9, GroupName: "项目资产", Name: "项目管理", Path: "/projects"})
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("急诊系统") || !tt.HasText("PRJ-7") || !tt.HasText("新增项目") {
		t.Fatalf("项目原生列表缺失: %q", tt.Texts())
	}
	if err := tt.Click("新增项目"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.projectName, a.projectBaseURL = "病历系统", "https://emr.example.com"
	a.submitProject()
	if service.projectCreateCalls != 1 || a.projectFormOpen {
		t.Fatalf("项目创建失败: calls=%d open=%v", service.projectCreateCalls, a.projectFormOpen)
	}
	a.requestDelete("projects", 7, "急诊系统")
	tt.Frame()
	if !tt.HasText("删除后无法恢复。确定删除“急诊系统”吗？") {
		t.Fatalf("删除确认缺失: %q", tt.Texts())
	}
	a.confirmDelete()
	if service.projectDeleteCalls != 1 || a.deleteConfirmOpen {
		t.Fatalf("项目删除失败: calls=%d open=%v", service.projectDeleteCalls, a.deleteConfirmOpen)
	}
}

func TestNativeCampusManagementAndProjectBinding(t *testing.T) {
	service := &fakeAPI{
		projects: []api.Project{{ID: 11, Name: "急诊系统"}, {ID: 22, Name: "病历系统"}},
		adminResources: []api.AdminResource{{
			Key: "campuses", Label: "院区配置",
			Permissions: api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true},
		}},
		adminRows: api.AdminRows{Rows: []map[string]any{{
			"campus_id": float64(3), "code": "12345678", "name": "东院区", "description": "东区",
			"project_ids": "11", "project_count": float64(1), "project_names": "急诊系统", "enabled": true,
		}}, Total: 1},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 10, GroupName: "项目资产", Name: "院区配置", Path: "/campuses"})
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("东院区") || !tt.HasText("12345678") || !tt.HasText("新增院区") || !tt.HasText("急诊系统") {
		t.Fatalf("院区原生列表缺失: %q", tt.Texts())
	}
	a.openCampusForm(service.adminRows.Rows[0])
	tt.Frame()
	if !tt.HasText("绑定项目") || !tt.HasText("病历系统") || len(a.campusProjectChecks) != 2 || !a.campusProjectChecks[0] || a.campusProjectChecks[1] {
		t.Fatalf("院区项目绑定初始化错误: checks=%v texts=%q", a.campusProjectChecks, tt.Texts())
	}
	a.campusProjectChecks[1] = true
	a.submitCampus()
	if service.adminUpdateCalls != 1 || service.lastAdminResource != "campuses" || service.lastAdminID != 3 || service.lastAdminValues["projectIds"] != "11,22" || a.campusFormOpen {
		t.Fatalf("院区更新错误: calls=%d resource=%q id=%d values=%v open=%v", service.adminUpdateCalls, service.lastAdminResource, service.lastAdminID, service.lastAdminValues, a.campusFormOpen)
	}
	a.openCampusForm(nil)
	a.campusName = "西院区"
	a.submitCampus()
	if service.adminCreateCalls != 1 || service.lastAdminResource != "campuses" {
		t.Fatalf("院区创建错误: calls=%d resource=%q", service.adminCreateCalls, service.lastAdminResource)
	}
	a.requestDelete("campuses", 3, "东院区")
	a.confirmDelete()
	if service.adminDeleteCalls != 1 || service.lastAdminResource != "campuses" || service.lastAdminID != 3 {
		t.Fatalf("院区删除错误: calls=%d resource=%q id=%d", service.adminDeleteCalls, service.lastAdminResource, service.lastAdminID)
	}
}

func TestNativeUserManagementProjectScopeAndPasswordSemantics(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	userRow := map[string]any{
		"user_id": float64(31), "employee_no": "N001", "real_name": "张护士", "dept_id": float64(6),
		"dept_name": "急诊科", "role_ids": "9", "phonenumber": "13800138000", "email": "nurse@example.com", "status": "0",
	}
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}, {ID: 3, Code: "EMR", Name: "病历系统"}},
		adminResources: []api.AdminResource{{Key: "users", Label: "用户与工号", Permissions: permissions}},
		adminRowsByResource: map[string]api.AdminRows{
			"users": {Rows: []map[string]any{userRow}, Total: 1},
		},
		userOptions: api.UserAdminOptions{
			Departments: []api.DepartmentOption{{ID: 6, Name: "急诊科", Status: "0"}, {ID: 7, Name: "停用科室", Status: "1"}},
			Roles:       []api.RoleOption{{ID: 9, Name: "护士", Key: "nurse", Status: "0"}, {ID: 10, Name: "医生", Key: "doctor", Status: "0"}},
			Permissions: permissions,
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 12, GroupName: "权限治理", Name: "用户与工号", Path: "/users"})
	if a.userProjectID != 2 || service.lastAdminProjectID != 2 {
		t.Fatalf("用户列表未按默认项目加载: selected=%d request=%d", a.userProjectID, service.lastAdminProjectID)
	}
	tt := ui.NewTester(a.view, 1280, 900)
	if !tt.HasText("急诊系统（ER）") || !tt.HasText("张护士") || !tt.HasText("急诊科") || !tt.HasText("新增用户") {
		t.Fatalf("用户原生列表缺失: %q", tt.Texts())
	}

	a.openUserForm(nil)
	a.userEmployeeNo, a.userRealName, a.userDepartment = "N002", "李护士", "急诊科（#6）"
	a.submitUser()
	if service.adminCreateCalls != 0 || a.adminError != "新增用户必须设置初始密码" {
		t.Fatalf("新增密码校验错误: calls=%d error=%q", service.adminCreateCalls, a.adminError)
	}
	a.userPassword = "initial-secret"
	a.userRoleChecks[0] = true
	a.userPhone, a.userEmail = "13900139000", "new@example.com"
	a.submitUser()
	if service.adminCreateCalls != 1 || service.lastAdminResource != "users" || a.userFormOpen {
		t.Fatalf("用户创建失败: calls=%d resource=%q open=%v", service.adminCreateCalls, service.lastAdminResource, a.userFormOpen)
	}
	values := service.lastAdminValues
	if values["projectId"] != "2" || values["deptId"] != "6" || values["roleIds"] != "9" || values["password"] != "initial-secret" || values["employeeNo"] != "N002" {
		t.Fatalf("用户创建参数错误: %v", values)
	}

	a.openUserForm(userRow)
	if a.adminEditingID != 31 || a.userDepartment != "急诊科（#6）" || len(a.userRoleChecks) != 2 || !a.userRoleChecks[0] || a.userRoleChecks[1] {
		t.Fatalf("用户编辑初始化错误: id=%d department=%q roles=%v", a.adminEditingID, a.userDepartment, a.userRoleChecks)
	}
	a.userRoleChecks[1] = true
	a.userPassword = ""
	a.submitUser()
	if service.adminUpdateCalls != 1 || service.lastAdminValues["roleIds"] != "9,10" || service.lastAdminValues["password"] != "" {
		t.Fatalf("用户更新或空密码语义错误: calls=%d values=%v", service.adminUpdateCalls, service.lastAdminValues)
	}

	a.selectUserProject(3)
	if a.userProjectID != 3 || service.lastAdminProjectID != 3 || a.adminPage != 0 {
		t.Fatalf("用户项目切换错误: selected=%d request=%d page=%d", a.userProjectID, service.lastAdminProjectID, a.adminPage)
	}
	a.requestDelete("users", 31, "张护士（N001）")
	a.confirmDelete()
	if service.adminDeleteCalls != 1 || service.lastAdminResource != "users" || service.lastAdminID != 31 || service.lastAdminProjectID != 3 {
		t.Fatalf("用户 scoped 删除错误: calls=%d resource=%q id=%d project=%d", service.adminDeleteCalls, service.lastAdminResource, service.lastAdminID, service.lastAdminProjectID)
	}
}

func TestAdminAsyncResultsDoNotOverwriteNewerMenu(t *testing.T) {
	service := &fakeAPI{
		adminResources: []api.AdminResource{
			{Key: "users", Permissions: api.AdminPermissions{Read: true}},
			{Key: "configs", Permissions: api.AdminPermissions{Read: true}},
		},
		projects: []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}},
		adminRowsByResource: map[string]api.AdminRows{
			"users":   {Rows: []map[string]any{{"user_id": float64(31), "real_name": "旧用户结果"}}, Total: 1},
			"configs": {Rows: []map[string]any{{"config_id": float64(8), "config_name": "新配置结果"}}, Total: 1},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "用户与工号", Path: "/users"})
	a.openPlatformMenu(api.PortalMenu{Name: "配置管理", Path: "/configs"})
	if len(queued) != 2 {
		t.Fatalf("预期两个待执行加载，实际 %d", len(queued))
	}
	queued[1]()
	queued[0]()
	if a.activeMenu.Path != "/configs" || len(a.adminRows) != 1 || a.adminRows[0]["config_name"] != "新配置结果" || a.adminRows[0]["real_name"] != nil {
		t.Fatalf("旧菜单异步结果覆盖了当前页面: menu=%q rows=%#v", a.activeMenu.Path, a.adminRows)
	}
}

func TestAdminMutationCallbacksDoNotPolluteNewerPage(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}},
		adminResources: []api.AdminResource{{Key: "users", Permissions: permissions}, {Key: "configs", Permissions: permissions}},
		adminRowsByResource: map[string]api.AdminRows{
			"configs": {Rows: []map[string]any{{"config_id": float64(8), "config_name": "当前配置"}}, Total: 1},
		},
		userOptions: api.UserAdminOptions{
			Departments: []api.DepartmentOption{{ID: 6, Name: "急诊科"}},
			Roles:       []api.RoleOption{{ID: 9, Name: "护士"}},
			Permissions: permissions,
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "用户与工号", Path: "/users"})

	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.openUserForm(nil)
	a.userEmployeeNo, a.userRealName, a.userDepartment, a.userPassword = "N002", "李护士", "急诊科（#6）", "initial-secret"
	a.userRoleChecks[0] = true
	a.submitUser()
	a.openPlatformMenu(api.PortalMenu{Name: "配置管理", Path: "/configs"})
	if len(queued) != 2 {
		t.Fatalf("预期用户提交和配置加载各一个异步任务，实际 %d", len(queued))
	}
	queued[0]()
	if a.activeMenu.Path != "/configs" || !a.userFormOpen || a.adminError != "" {
		t.Fatalf("旧用户提交回调污染了新页面: menu=%q form=%v error=%q", a.activeMenu.Path, a.userFormOpen, a.adminError)
	}
	queued[1]()
	if len(a.adminRows) != 1 || a.adminRows[0]["config_name"] != "当前配置" {
		t.Fatalf("新页面未保持配置结果: %#v", a.adminRows)
	}

	queued = nil
	a.openPlatformMenu(api.PortalMenu{Name: "用户与工号", Path: "/users"})
	queued[0]()
	queued = nil
	a.requestDelete("users", 31, "张护士")
	a.confirmDelete()
	a.selectUserProject(2) // 同项目不触发加载；改用切页使旧删除回调失效。
	a.openPlatformMenu(api.PortalMenu{Name: "配置管理", Path: "/configs"})
	if len(queued) != 2 {
		t.Fatalf("预期用户删除和配置加载各一个异步任务，实际 %d", len(queued))
	}
	queued[0]()
	if a.activeMenu.Path != "/configs" || !a.deleteConfirmOpen || a.adminError != "" {
		t.Fatalf("旧删除回调污染了新页面: menu=%q confirm=%v error=%q", a.activeMenu.Path, a.deleteConfirmOpen, a.adminError)
	}
}

func TestUserProjectAsyncResultsKeepLatestSelection(t *testing.T) {
	service := &fakeAPI{
		adminResources: []api.AdminResource{{Key: "users", Permissions: api.AdminPermissions{Read: true}}},
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}, {ID: 3, Code: "EMR", Name: "病历系统"}},
		adminRowsByProject: map[int64]api.AdminRows{
			2: {Rows: []map[string]any{{"user_id": float64(2), "real_name": "急诊用户"}}, Total: 1},
			3: {Rows: []map[string]any{{"user_id": float64(3), "real_name": "病历用户"}}, Total: 1},
		},
		userOptionsByProject: map[int64]api.UserAdminOptions{
			2: {Departments: []api.DepartmentOption{{ID: 2, Name: "急诊科"}}},
			3: {Departments: []api.DepartmentOption{{ID: 3, Name: "病案科"}}},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{Name: "用户与工号", Path: "/users"})

	var queued []func()
	a.async = func(fn func()) { queued = append(queued, fn) }
	a.selectUserProject(3)
	a.selectUserProject(2)
	if len(queued) != 2 {
		t.Fatalf("预期两个项目加载，实际 %d", len(queued))
	}
	queued[1]()
	queued[0]()
	if a.userProjectID != 2 || len(a.adminRows) != 1 || a.adminRows[0]["real_name"] != "急诊用户" || a.userOptions.Departments[0].Name != "急诊科" {
		t.Fatalf("旧项目异步结果覆盖了最新选择: project=%d rows=%#v options=%#v", a.userProjectID, a.adminRows, a.userOptions)
	}
}

func TestNativeDictionaryAndItemsCRUD(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	dictionaryRow := map[string]any{"dict_id": float64(5), "dict_name": "患者性别", "dict_type": "PATIENT_SEX", "status": "0", "remark": "通用"}
	itemRow := map[string]any{"dict_code": float64(8), "dict_sort": float64(1), "dict_label": "男", "dict_value": "M", "dict_type": "PATIENT_SEX", "status": "0"}
	service := &fakeAPI{
		adminResources: []api.AdminResource{{Key: "dictionaries", Label: "数据字典", Permissions: permissions}, {Key: "dictionary-items", Label: "字典数据", Permissions: permissions}},
		adminRowsByResource: map[string]api.AdminRows{
			"dictionaries":     {Rows: []map[string]any{dictionaryRow}, Total: 1},
			"dictionary-items": {Rows: []map[string]any{itemRow, {"dict_code": float64(9), "dict_label": "启用", "dict_value": "1", "dict_type": "STATUS", "status": "0"}}, Total: 2},
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 11, GroupName: "系统设置", Name: "数据字典", Path: "/dictionaries"})
	tt := ui.NewTester(a.view, 1200, 800)
	if !tt.HasText("患者性别") || !tt.HasText("维护字典数据") || !tt.HasText("新增字典") {
		t.Fatalf("字典类型列表缺失: %q", tt.Texts())
	}

	a.openDictionaryForm("dictionaries", nil)
	a.dictionaryName, a.dictionaryType = "就诊状态", "VISIT_STATUS"
	a.submitDictionary()
	if service.adminCreateCalls != 1 || service.lastAdminResource != "dictionaries" || service.lastAdminValues["dictName"] != "就诊状态" {
		t.Fatalf("字典创建错误: calls=%d resource=%q values=%v", service.adminCreateCalls, service.lastAdminResource, service.lastAdminValues)
	}
	a.openDictionaryForm("dictionaries", dictionaryRow)
	a.dictionaryName = "患者性别选项"
	a.submitDictionary()
	if service.adminUpdateCalls != 1 || service.lastAdminResource != "dictionaries" || service.lastAdminID != 5 {
		t.Fatalf("字典更新错误: calls=%d resource=%q id=%d", service.adminUpdateCalls, service.lastAdminResource, service.lastAdminID)
	}
	a.requestDelete("dictionaries", 5, "患者性别")
	a.confirmDelete()
	if service.adminDeleteCalls != 1 || service.lastAdminResource != "dictionaries" {
		t.Fatalf("字典删除错误: calls=%d resource=%q", service.adminDeleteCalls, service.lastAdminResource)
	}

	a.openDictionaryItems("PATIENT_SEX")
	tt.Frame()
	if !tt.HasText("字典类型：PATIENT_SEX") || !tt.HasText("男") || tt.HasText("启用") || !tt.HasText("新增字典数据") || !tt.HasText("返回字典类型") {
		t.Fatalf("字典数据筛选列表错误: %q", tt.Texts())
	}
	a.openDictionaryForm("dictionary-items", nil)
	if a.dictionaryType != "PATIENT_SEX" {
		t.Fatalf("新增字典数据未继承类型: %q", a.dictionaryType)
	}
	a.dictionaryLabel, a.dictionaryValue, a.dictionarySort = "女", "F", "2"
	a.submitDictionary()
	if service.adminCreateCalls != 2 || service.lastAdminResource != "dictionary-items" || service.lastAdminValues["dictType"] != "PATIENT_SEX" {
		t.Fatalf("字典数据创建错误: calls=%d resource=%q values=%v", service.adminCreateCalls, service.lastAdminResource, service.lastAdminValues)
	}
	a.openDictionaryForm("dictionary-items", itemRow)
	a.dictionaryLabel = "男性"
	a.submitDictionary()
	if service.adminUpdateCalls != 2 || service.lastAdminResource != "dictionary-items" || service.lastAdminID != 8 {
		t.Fatalf("字典数据更新错误: calls=%d resource=%q id=%d", service.adminUpdateCalls, service.lastAdminResource, service.lastAdminID)
	}
	a.requestDelete("dictionary-items", 8, "男")
	a.confirmDelete()
	if service.adminDeleteCalls != 2 || service.lastAdminResource != "dictionary-items" || service.lastAdminID != 8 {
		t.Fatalf("字典数据删除错误: calls=%d resource=%q id=%d", service.adminDeleteCalls, service.lastAdminResource, service.lastAdminID)
	}
}

func TestAdminPagination(t *testing.T) {
	rows := make([]int, 23)
	for index := range rows {
		rows[index] = index + 1
	}
	page, pages := paginateAdminRows(rows, 1, 10)
	if pages != 3 || len(page) != 10 || page[0] != 11 || page[9] != 20 {
		t.Fatalf("分页错误: page=%v pages=%d", page, pages)
	}
	page, pages = paginateAdminRows(rows, 99, 10)
	if pages != 3 || len(page) != 3 || page[0] != 21 {
		t.Fatalf("尾页分页错误: page=%v pages=%d", page, pages)
	}
}

func TestPlatformMenuNavigatesNativelyWithoutBrowser(t *testing.T) {
	opener := &fakeOpener{}
	menu := api.PortalMenu{ID: 9, GroupKey: "assets", GroupName: "项目资产", Name: "项目管理", Path: "/projects"}
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.opener = opener
	a.showWorkbench("token", api.User{RealName: "管理员", EmployeeNo: "A001"}, nil, []api.PortalMenuGroup{{Key: "assets", Name: "项目资产", Items: []api.PortalMenu{menu}}})
	tt := ui.NewTester(a.view, 1024, 768)
	if err := tt.Click("项目管理"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.screen != screenPlatformAdmin || a.activeMenu.Path != "/projects" {
		t.Fatalf("未进入原生页面: screen=%d menu=%#v", a.screen, a.activeMenu)
	}
	if opener.target != "" {
		t.Fatalf("平台菜单不得打开浏览器: %q", opener.target)
	}
	if !tt.HasText("原生平台管理") || !tt.HasText("返回工作台") {
		t.Fatalf("原生管理壳缺失: %q", tt.Texts())
	}
	if err := tt.Click("返回工作台"); err != nil {
		t.Fatal(err)
	}
	if a.screen != screenWorkbench {
		t.Fatalf("未返回工作台: %d", a.screen)
	}
}

func TestAccountMenuOpensProfileAndPasswordDialogs(t *testing.T) {
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{})
	a.showWorkbench("token", api.User{RealName: "管理员", EmployeeNo: "A001"}, nil, nil)
	tt := ui.NewTester(a.view, 1024, 768)
	if err := tt.Click("账户菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("修改个人信息") || !tt.HasText("修改密码") || !tt.HasText("退出登录") {
		t.Fatalf("账户菜单内容缺失: %q", tt.Texts())
	}
	if err := tt.Click("修改个人信息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.profileOpen || !tt.HasText("保存信息") || !tt.HasText("手机号") || !tt.HasText("邮箱") {
		t.Fatalf("个人资料弹窗缺失: %q", tt.Texts())
	}
	a.profileOpen = false
	a.openPassword()
	tt.Frame()
	if !tt.HasText("原密码") || !tt.HasText("确认新密码") || !tt.HasText("确认修改") {
		t.Fatalf("密码弹窗内容缺失: %q", tt.Texts())
	}
}

func TestAccountProfileAndPasswordFlows(t *testing.T) {
	service := &fakeAPI{}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{RealName: "原姓名", EmployeeNo: "A001"}, nil, nil)

	a.openProfile()
	if !a.profileOpen || a.profileName != "原姓名" {
		t.Fatalf("资料弹窗初始化错误: %#v", a)
	}
	a.profileName, a.profilePhone, a.profileEmail = "新姓名", "13800138000", "new@example.com"
	a.submitProfile()
	if a.profileOpen || a.user.RealName != "新姓名" || service.profileCalls != 1 {
		t.Fatalf("资料更新错误: user=%#v calls=%d", a.user, service.profileCalls)
	}

	a.openPassword()
	a.currentPassword, a.newPassword, a.confirmPassword = "old-password", "new-password", "different"
	a.submitPassword()
	if a.accountMessage != "两次输入的新密码不一致" || service.passwordCalls != 0 {
		t.Fatalf("密码确认校验错误: %q", a.accountMessage)
	}
	a.confirmPassword = "new-password"
	a.submitPassword()
	if a.passwordOpen || service.passwordCalls != 1 || a.currentPassword != "" || a.accountMessage != "密码已修改，其他登录会话已退出" {
		t.Fatalf("密码更新错误: calls=%d message=%q", service.passwordCalls, a.accountMessage)
	}
}

func TestRestoreSessionAndLogout(t *testing.T) {
	service := &fakeAPI{
		me:       api.User{ID: 1, RealName: "管理员", EmployeeNo: "A001"},
		projects: []api.Project{{ID: 2, Name: "急诊系统"}},
	}
	secrets := &memorySecrets{value: []byte("saved-token")}
	a := newApp(service, secrets, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.restoreSession()
	if a.screen != screenWorkbench || a.token != "saved-token" || len(a.projects) != 1 {
		t.Fatalf("会话恢复错误: screen=%d token=%q projects=%d", a.screen, a.token, len(a.projects))
	}
	a.logout()
	if a.screen != screenLogin || len(secrets.value) != 0 || service.logoutCalls != 1 {
		t.Fatalf("退出错误: screen=%d token=%q calls=%d", a.screen, secrets.value, service.logoutCalls)
	}
}

func TestRestoreInvalidSessionClearsToken(t *testing.T) {
	service := &fakeAPI{meErr: api.ErrUnauthorized}
	secrets := &memorySecrets{value: []byte("expired")}
	a := newApp(service, secrets, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.restoreSession()
	eventually(t, func() bool { return a.screen == screenLogin })
	if len(secrets.value) != 0 || a.errorMessage != "登录已失效，请重新登录" {
		t.Fatalf("失效会话处理错误: token=%q error=%q", secrets.value, a.errorMessage)
	}
}

func TestLoginRejectsUnavailableCredentialStore(t *testing.T) {
	a := newApp(&fakeAPI{login: api.LoginData{AccessToken: "token"}}, &memorySecrets{err: errors.ErrUnsupported}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showLogin("")
	a.username, a.password, a.verified = "A001", "secret", true
	a.submitLogin()
	eventually(t, func() bool { return !a.pending })
	if a.errorMessage != "系统安全凭据存储不可用，无法安全保存登录状态" {
		t.Fatalf("安全存储错误不正确: %q", a.errorMessage)
	}
}
