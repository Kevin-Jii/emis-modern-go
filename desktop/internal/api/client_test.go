package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLoginAndAuthenticatedRequests(t *testing.T) {
	var sawProjects, sawProjectCreate, sawProjectUpdate, sawProjectDelete, sawMenus, sawProjectMenuOptions, sawProjectMenuCreate, sawProjectMenuUpdate, sawProjectMenuDelete, sawAppOptions, sawAppCreate, sawAppUpdate, sawAppDelete, sawAppCatalog, sawAppCopy, sawAppMenus, sawAppMenuCreate, sawAppMenuUpdate, sawAppMenuDelete, sawAppMenuReorder, sawAdminResources, sawAdminRows, sawUserOptions, sawDepartmentOptions, sawRoleOptions, sawRolePolicy, sawAdminCreate, sawAdminUpdate, sawAdminDelete, sawNotifications, sawRead, sawReadAll, sawProfile, sawPassword, sawLogout bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/auth/login":
			if r.Method != http.MethodPost || !strings.Contains(r.Header.Get("Content-Type"), "application/json") {
				t.Fatalf("登录请求不符合契约: %s %s", r.Method, r.Header.Get("Content-Type"))
			}
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"accessToken":"secret","tokenType":"Bearer","expiresIn":3600,"user":{"userId":7,"employeeNo":"A001","empName":"测试用户"}}}`))
		case "/api/v1/projects":
			if r.Header.Get("Authorization") != "Bearer secret" {
				t.Fatalf("缺少 Bearer 认证头")
			}
			if r.Method == http.MethodPost {
				sawProjectCreate = true
				_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"id":3,"code":"PRJ-3","name":"新项目","baseUrl":"https://new.test","enabled":true}}`))
			} else {
				sawProjects = true
				_, _ = w.Write([]byte(`{"code":200,"message":"success","data":[{"id":2,"code":"ER","name":"急诊系统","baseUrl":"http://er.test","enabled":true}]}`))
			}
		case "/api/v1/projects/3":
			if r.Method == http.MethodPut {
				sawProjectUpdate = true
			} else if r.Method == http.MethodDelete {
				sawProjectDelete = true
			}
			_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
		case "/api/v1/portal/menus":
			sawMenus = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":[{"groupKey":"assets","groupName":"平台资产","items":[{"menuId":9,"menuName":"项目管理","path":"/projects"}]}]}`))
		case "/api/v1/projects/2/menus/options":
			sawProjectMenuOptions = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"menus":[{"menuId":11,"projectId":2,"parentId":0,"menuName":"急诊工作台","path":"workbench","menuType":"M","moduleCode":"ER_HOME","perms":"2:ER_HOME:0000","orderNum":3,"visible":"1","status":"1"}],"permissions":{"read":true,"create":true,"update":true,"delete":false},"standardPermissionBits":[{"key":"query","label":"查询","mask":1},{"key":"approve","label":"审核","mask":64}],"standardPermissionMask":127}}`))
		case "/api/v1/projects/2/menus":
			if r.Method != http.MethodPost {
				t.Fatalf("菜单创建方法错误: %s", r.Method)
			}
			sawProjectMenuCreate = true
			_, _ = w.Write([]byte(`{"code":200,"message":"创建成功","data":{"menuId":12,"projectId":2,"menuName":"患者列表","menuType":"C"}}`))
		case "/api/v1/projects/2/menus/12":
			switch r.Method {
			case http.MethodPut:
				sawProjectMenuUpdate = true
			case http.MethodDelete:
				sawProjectMenuDelete = true
			default:
				t.Fatalf("菜单 mutation 方法错误: %s", r.Method)
			}
			_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
		case "/api/v1/projects/2/application-center/applications/options":
			sawAppOptions = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"applications":[{"applicationId":5,"projectId":2,"applicationKey":"nursing","name":"护理工作站","iconKey":"user-filled","color":"#16856F","softColor":"#E8F6F2","version":3}],"permissions":{"read":true,"create":true,"update":true,"delete":true}}}`))
		case "/api/v1/projects/2/application-center/applications":
			sawAppCreate = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"applicationId":6,"applicationKey":"doctor","name":"医生工作站","version":1}}`))
		case "/api/v1/projects/2/application-center/applications/6":
			if r.Method == http.MethodPut {
				sawAppUpdate = true
			} else if r.Method == http.MethodDelete {
				sawAppDelete = true
			}
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"applicationId":6,"applicationKey":"doctor","name":"医生工作站","version":2}}`))
		case "/api/v1/projects/2/application-center/application-catalog":
			sawAppCatalog = true
			if r.URL.Query().Get("query") != "护理 工作站" {
				t.Errorf("应用目录查询参数错误: %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":[{"sourceProjectId":9,"sourceProjectName":"护理项目","application":{"applicationId":8,"applicationKey":"nursing","name":"护理工作站"},"menuCount":3,"buttonPermissionCount":2}]}`))
		case "/api/v1/projects/2/application-center/application-copies":
			sawAppCopy = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"applicationId":7,"applicationKey":"nursing-copy","name":"护理工作站副本"}}`))
		case "/api/v1/projects/2/application-center/applications/6/menus":
			if r.Method == http.MethodGet {
				sawAppMenus = true
				_, _ = w.Write([]byte(`{"code":200,"message":"success","data":[{"menuId":9,"applicationId":6,"menuKey":"triage","title":"分诊","nodeType":"PAGE","permissionMask":3,"buttonPermissions":[{"buttonId":1,"code":"PRINT","name":"打印"}]}]}`))
			} else if r.Method == http.MethodPost {
				sawAppMenuCreate = true
				_, _ = w.Write([]byte(`{"code":200,"message":"创建成功","data":{"menuId":10,"applicationId":6,"menuKey":"nurse-board","title":"护理看板","nodeType":"PAGE","version":1}}`))
			} else {
				t.Fatalf("应用菜单集合方法错误: %s", r.Method)
			}
		case "/api/v1/projects/2/application-center/applications/6/menus/reorder":
			if r.Method != http.MethodPut {
				t.Fatalf("应用菜单重排方法错误: %s", r.Method)
			}
			sawAppMenuReorder = true
			_, _ = w.Write([]byte(`{"code":200,"message":"移动成功"}`))
		case "/api/v1/projects/2/application-center/applications/6/menus/10":
			switch r.Method {
			case http.MethodPut:
				sawAppMenuUpdate = true
				_, _ = w.Write([]byte(`{"code":200,"message":"保存成功","data":{"menuId":10,"applicationId":6,"title":"护理看板","version":2}}`))
			case http.MethodDelete:
				sawAppMenuDelete = true
				_, _ = w.Write([]byte(`{"code":200,"message":"删除成功"}`))
			default:
				t.Fatalf("应用菜单 mutation 方法错误: %s", r.Method)
			}
		case "/api/v1/admin/resources":
			sawAdminResources = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":[{"key":"configs","label":"配置管理","permissions":{"read":true,"create":true,"update":true,"delete":true}}]}`))
		case "/api/v1/admin/users/options":
			sawUserOptions = true
			if r.Method != http.MethodGet || r.URL.Query().Get("project_id") != "2" {
				t.Errorf("用户选项项目参数错误: %s %q", r.Method, r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"departments":[{"deptId":6,"deptName":"急诊科","status":"0"}],"roles":[{"roleId":9,"roleName":"护士","roleKey":"nurse","status":"0"}],"permissions":{"read":true,"create":false,"update":true,"delete":false}}}`))
		case "/api/v1/admin/departments/options":
			sawDepartmentOptions = true
			if r.Method != http.MethodGet || r.URL.Query().Get("project_id") != "2" {
				t.Errorf("部门选项项目参数错误: %s %q", r.Method, r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"departments":[{"deptId":6,"projectId":2,"parentId":0,"deptName":"急诊科","orderNum":3,"status":"0"}],"permissions":{"read":true,"create":true,"update":true,"delete":false}}}`))
		case "/api/v1/admin/roles/options":
			sawRoleOptions = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"manageableRoles":[{"roleId":8,"roleName":"护士","roleKey":"nurse"}],"parentRoles":[{"roleId":7,"roleName":"主管","roleKey":"manager"}],"menuTree":[{"menu":{"menuId":3,"menuName":"患者"},"grantable":true,"availableMask":7}],"departments":[{"department":{"deptId":6,"deptName":"急诊科"},"available":true}],"allowedDataScopes":["DEPARTMENT_TREE","DEPARTMENT","CUSTOM","SELF"],"permissions":{"read":true,"create":true,"update":true,"delete":true}}}`))
		case "/api/v1/admin/roles/8/policy":
			sawRolePolicy = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"role":{"roleId":8,"parentRoleId":7,"roleName":"护士","roleKey":"nurse","dataScope":"DEPARTMENT"},"menuGrants":[{"menuId":3,"permissionMask":5}],"departmentIds":[6]}}`))
		case "/api/v1/admin/configs":
			switch r.Method {
			case http.MethodGet:
				sawAdminRows = true
				_, _ = w.Write([]byte(`{"code":200,"message":"success","data":[{"config_id":1,"config_name":"主题","config_key":"theme"}],"total":1}`))
			case http.MethodPost:
				sawAdminCreate = true
				_, _ = w.Write([]byte(`{"code":200,"message":"创建成功"}`))
			}
		case "/api/v1/admin/configs/1":
			if r.Method == http.MethodPut {
				sawAdminUpdate = true
			}
			_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
		case "/api/v1/admin/users/31":
			if r.Method != http.MethodDelete || r.URL.Query().Get("project_id") != "2" {
				t.Errorf("用户移除请求错误: %s %q", r.Method, r.URL.RawQuery)
			}
			sawAdminDelete = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
		case "/api/v1/notifications":
			sawNotifications = true
			if r.URL.Query().Get("status") != "unread" || r.URL.Query().Get("category") != "BED" {
				t.Errorf("通知状态参数错误: %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"code":200,"message":"success","data":{"rows":[{"notificationId":8,"category":"BED","title":"床位提醒","read":false}],"total":1,"unreadTotal":1,"criticalUnread":0}}`))
		case "/api/v1/notifications/8/read":
			sawRead = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
		case "/api/v1/notifications/read-all":
			sawReadAll = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
		case "/api/v1/auth/profile":
			sawProfile = true
			_, _ = w.Write([]byte(`{"code":200,"message":"个人信息已更新","data":{"userId":7,"empName":"新姓名","phonenumber":"13800138000","email":"new@example.com"}}`))
		case "/api/v1/auth/password":
			sawPassword = true
			_, _ = w.Write([]byte(`{"code":200,"message":"密码已修改，其他登录会话已退出"}`))
		case "/api/v1/auth/logout":
			sawLogout = true
			_, _ = w.Write([]byte(`{"code":200,"message":"success"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	login, err := client.Login(context.Background(), " A001 ", "password")
	if err != nil || login.AccessToken != "secret" || login.User.RealName != "测试用户" {
		t.Fatalf("登录响应错误: %#v, %v", login, err)
	}
	projects, err := client.Projects(context.Background(), login.AccessToken)
	if err != nil || len(projects) != 1 || projects[0].Name != "急诊系统" {
		t.Fatalf("项目响应错误: %#v, %v", projects, err)
	}
	createdProject, err := client.CreateProject(context.Background(), login.AccessToken, Project{Name: "新项目", BaseURL: "https://new.test", Enabled: true})
	if err != nil || createdProject.ID != 3 {
		t.Fatalf("创建项目错误: %#v, %v", createdProject, err)
	}
	if err := client.UpdateProject(context.Background(), login.AccessToken, createdProject); err != nil {
		t.Fatal(err)
	}
	if err := client.DeleteProject(context.Background(), login.AccessToken, createdProject.ID); err != nil {
		t.Fatal(err)
	}
	menus, err := client.PortalMenus(context.Background(), login.AccessToken)
	if err != nil || len(menus) != 1 || menus[0].Items[0].Name != "项目管理" {
		t.Fatalf("菜单响应错误: %#v, %v", menus, err)
	}
	if resolved, err := client.ResolveURL("/projects"); err != nil || resolved != server.URL+"/projects" {
		t.Fatalf("菜单 URL 错误: %q, %v", resolved, err)
	}
	menuOptions, err := client.ProjectMenuAdminOptions(context.Background(), login.AccessToken, 2)
	if err != nil || len(menuOptions.Menus) != 1 || menuOptions.Menus[0].Visible != "1" || menuOptions.Menus[0].Status != "1" || !menuOptions.Permissions.Create || menuOptions.Permissions.Delete || len(menuOptions.StandardPermissionBits) != 2 || menuOptions.StandardPermissionMask != 127 {
		t.Fatalf("项目菜单管理选项错误: %#v, %v", menuOptions, err)
	}
	createdMenu, err := client.CreateProjectMenu(context.Background(), login.AccessToken, 2, ProjectMenu{Name: "患者列表", MenuType: "C"})
	if err != nil || createdMenu.ID != 12 {
		t.Fatalf("创建项目菜单错误: %#v, %v", createdMenu, err)
	}
	if err := client.UpdateProjectMenu(context.Background(), login.AccessToken, 2, createdMenu); err != nil {
		t.Fatal(err)
	}
	if err := client.DeleteProjectMenu(context.Background(), login.AccessToken, 2, createdMenu.ID); err != nil {
		t.Fatal(err)
	}
	appOptions, err := client.BusinessApplicationAdminOptions(context.Background(), login.AccessToken, 2)
	if err != nil || len(appOptions.Applications) != 1 || appOptions.Applications[0].Version != 3 || !appOptions.Permissions.Create {
		t.Fatalf("业务应用管理选项错误: %#v, %v", appOptions, err)
	}
	createdApp, err := client.CreateBusinessApplication(context.Background(), login.AccessToken, 2, BusinessApplication{Key: "doctor", Name: "医生工作站"})
	if err != nil || createdApp.ID != 6 {
		t.Fatalf("创建业务应用错误: %#v, %v", createdApp, err)
	}
	updatedApp, err := client.UpdateBusinessApplication(context.Background(), login.AccessToken, 2, createdApp)
	if err != nil || updatedApp.Version != 2 {
		t.Fatalf("更新业务应用错误: %#v, %v", updatedApp, err)
	}
	if err := client.DeleteBusinessApplication(context.Background(), login.AccessToken, 2, createdApp.ID); err != nil {
		t.Fatal(err)
	}
	catalog, err := client.BusinessApplicationCatalog(context.Background(), login.AccessToken, 2, "护理 工作站")
	if err != nil || len(catalog) != 1 || catalog[0].MenuCount != 3 {
		t.Fatalf("跨院区应用目录错误: %#v, %v", catalog, err)
	}
	copied, err := client.CopyBusinessApplication(context.Background(), login.AccessToken, 2, BusinessApplicationCopyInput{SourceProjectID: 9, SourceApplicationID: 8, SourceVersion: 6, CopyMenus: true, Application: BusinessApplication{Key: "nursing-copy"}})
	if err != nil || copied.ID != 7 {
		t.Fatalf("复制业务应用错误: %#v, %v", copied, err)
	}
	appMenus, err := client.ListBusinessApplicationMenus(context.Background(), login.AccessToken, 2, 6)
	if err != nil || len(appMenus) != 1 || appMenus[0].Title != "分诊" || appMenus[0].PermissionMask != 3 || appMenus[0].ButtonPermissions[0].Code != "PRINT" {
		t.Fatalf("应用菜单列表错误: %#v, %v", appMenus, err)
	}
	createdAppMenu, err := client.CreateBusinessApplicationMenu(context.Background(), login.AccessToken, 2, 6, BusinessApplicationMenu{Key: "nurse-board", Title: "护理看板", NodeType: "PAGE"})
	if err != nil || createdAppMenu.ID != 10 {
		t.Fatalf("创建应用菜单错误: %#v, %v", createdAppMenu, err)
	}
	updatedAppMenu, err := client.UpdateBusinessApplicationMenu(context.Background(), login.AccessToken, 2, 6, createdAppMenu)
	if err != nil || updatedAppMenu.Version != 2 {
		t.Fatalf("更新应用菜单错误: %#v, %v", updatedAppMenu, err)
	}
	if err := client.ReorderBusinessApplicationMenus(context.Background(), login.AccessToken, 2, 6, BusinessApplicationMenuReorderInput{Menus: []BusinessApplicationMenuReorderItem{{MenuID: 10, Order: 20, Version: 2}}}); err != nil {
		t.Fatalf("重排应用菜单错误: %v", err)
	}
	if err := client.DeleteBusinessApplicationMenu(context.Background(), login.AccessToken, 2, 6, createdAppMenu.ID); err != nil {
		t.Fatal(err)
	}
	resources, err := client.AdminResources(context.Background(), login.AccessToken)
	if err != nil || len(resources) != 1 || !resources[0].Permissions.Create {
		t.Fatalf("管理资源能力错误: %#v, %v", resources, err)
	}
	adminRows, err := client.AdminRows(context.Background(), login.AccessToken, "configs", 0)
	if err != nil || adminRows.Total != 1 || adminRows.Rows[0]["config_key"] != "theme" {
		t.Fatalf("管理资源列表错误: %#v, %v", adminRows, err)
	}
	options, err := client.UserAdminOptions(context.Background(), login.AccessToken, 2)
	if err != nil || len(options.Departments) != 1 || options.Departments[0].Name != "急诊科" || options.Roles[0].Key != "nurse" || !options.Permissions.Read || !options.Permissions.Update || options.Permissions.Create || options.Permissions.Delete {
		t.Fatalf("用户选项响应错误: %#v, %v", options, err)
	}
	departmentOptions, err := client.DepartmentAdminOptions(context.Background(), login.AccessToken, 2)
	if err != nil || len(departmentOptions.Departments) != 1 || departmentOptions.Departments[0].ProjectID != 2 || departmentOptions.Departments[0].Order != 3 || !departmentOptions.Permissions.Create || departmentOptions.Permissions.Delete {
		t.Fatalf("部门选项响应错误: %#v, %v", departmentOptions, err)
	}
	roleOptions, err := client.RoleAdminOptions(context.Background(), login.AccessToken, 2)
	if err != nil || len(roleOptions.ManageableRoles) != 1 || !roleOptions.MenuTree[0].Grantable || roleOptions.MenuTree[0].AvailableMask != 7 || !roleOptions.Departments[0].Available || len(roleOptions.AllowedDataScopes) != 4 || roleOptions.AllowedDataScopes[0] != "DEPARTMENT_TREE" || roleOptions.AllowedDataScopes[3] != "SELF" {
		t.Fatalf("角色选项响应错误: %#v, %v", roleOptions, err)
	}
	policy, err := client.RolePolicy(context.Background(), login.AccessToken, 2, 8)
	if err != nil || policy.Role.ParentRoleID != 7 || policy.MenuGrants[0].PermissionMask != 5 || policy.DepartmentIDs[0] != 6 {
		t.Fatalf("角色策略响应错误: %#v, %v", policy, err)
	}
	if err := client.CreateAdminRow(context.Background(), login.AccessToken, "configs", map[string]string{"configName": "主题"}); err != nil {
		t.Fatal(err)
	}
	if err := client.UpdateAdminRow(context.Background(), login.AccessToken, "configs", 1, map[string]string{"configName": "主题"}); err != nil {
		t.Fatal(err)
	}
	if err := client.DeleteAdminRow(context.Background(), login.AccessToken, "users", 31, 2); err != nil {
		t.Fatal(err)
	}
	notifications, err := client.Notifications(context.Background(), login.AccessToken, true, "BED")
	if err != nil || notifications.UnreadTotal != 1 || notifications.Rows[0].Title != "床位提醒" {
		t.Fatalf("通知响应错误: %#v, %v", notifications, err)
	}
	if err := client.MarkNotificationRead(context.Background(), login.AccessToken, 8); err != nil {
		t.Fatalf("标记通知失败: %v", err)
	}
	if err := client.MarkAllNotificationsRead(context.Background(), login.AccessToken); err != nil {
		t.Fatalf("全部已读失败: %v", err)
	}
	profile, err := client.UpdateProfile(context.Background(), login.AccessToken, "新姓名", "13800138000", "new@example.com")
	if err != nil || profile.RealName != "新姓名" {
		t.Fatalf("资料响应错误: %#v, %v", profile, err)
	}
	if err := client.ChangePassword(context.Background(), login.AccessToken, "old-password", "new-password"); err != nil {
		t.Fatalf("修改密码失败: %v", err)
	}
	if err := client.Logout(context.Background(), login.AccessToken); err != nil {
		t.Fatal(err)
	}
	if !sawProjects || !sawProjectCreate || !sawProjectUpdate || !sawProjectDelete || !sawMenus || !sawProjectMenuOptions || !sawProjectMenuCreate || !sawProjectMenuUpdate || !sawProjectMenuDelete || !sawAppOptions || !sawAppCreate || !sawAppUpdate || !sawAppDelete || !sawAppCatalog || !sawAppCopy || !sawAppMenus || !sawAppMenuCreate || !sawAppMenuUpdate || !sawAppMenuDelete || !sawAppMenuReorder || !sawAdminResources || !sawAdminRows || !sawUserOptions || !sawDepartmentOptions || !sawRoleOptions || !sawRolePolicy || !sawAdminCreate || !sawAdminUpdate || !sawAdminDelete || !sawNotifications || !sawRead || !sawReadAll || !sawProfile || !sawPassword || !sawLogout {
		t.Fatal("未完成认证请求")
	}
}

func TestSubscribeNotificationsParsesSummaryAndCancels(t *testing.T) {
	connected := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer stream-token" {
			t.Errorf("实时通知缺少认证头")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("测试服务不支持 flush")
		}
		_, _ = w.Write([]byte("event: notification-summary\ndata: {\"unreadTotal\":3,\"criticalUnread\":1}\n\n"))
		flusher.Flush()
		close(connected)
		<-r.Context().Done()
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, server.Client())
	ctx, cancel := context.WithCancel(context.Background())
	received := make(chan NotificationSummary, 1)
	done := make(chan error, 1)
	go func() {
		done <- client.SubscribeNotifications(ctx, "stream-token", func(summary NotificationSummary) { received <- summary })
	}()
	select {
	case summary := <-received:
		if summary.UnreadTotal != 3 || summary.CriticalUnread != 1 {
			t.Fatalf("摘要错误: %#v", summary)
		}
	case <-time.After(time.Second):
		t.Fatal("未收到实时摘要")
	}
	<-connected
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("取消错误: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("订阅取消超时")
	}
}

func TestAuthenticationAndBusinessErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"HTTP 401", http.StatusUnauthorized, `{"code":401,"message":"登录已失效"}`, ErrUnauthorized},
		{"响应体 401", http.StatusOK, `{"code":401,"message":"登录已失效"}`, ErrUnauthorized},
		{"HTTP 403", http.StatusForbidden, `{"code":403,"message":"没有权限"}`, ErrForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()
			client, _ := NewClient(server.URL, server.Client())
			_, err := client.Me(context.Background(), "expired")
			if !errors.Is(err, tt.want) {
				t.Fatalf("得到 %v，期望 %v", err, tt.want)
			}
		})
	}
}

func TestClientRejectsInvalidInputsAndResponses(t *testing.T) {
	if _, err := NewClient("file:///tmp/platform", nil); err == nil {
		t.Fatal("应拒绝非 HTTP 平台地址")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not-json"))
	}))
	defer server.Close()
	client, _ := NewClient(server.URL, server.Client())
	if _, err := client.Me(context.Background(), "token"); err == nil || err.Error() != "平台返回了无效数据" {
		t.Fatalf("无效响应错误不正确: %v", err)
	}
}
