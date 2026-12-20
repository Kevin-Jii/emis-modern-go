package main

import (
	"image"
	"testing"

	"emis-desktop/internal/api"

	"github.com/egoist/mygo/ui"
)

func TestPlatformSidebarUsesIconNavAndThemeToggle(t *testing.T) {
	prefs := &memoryPrefs{}
	a := newApp(&fakeAPI{}, &memorySecrets{}, prefs)
	a.showWorkbench("token", api.User{RealName: "管理员", EmployeeNo: "A001"}, nil, []api.PortalMenuGroup{
		{Key: "assets", Name: "项目资产", Items: []api.PortalMenu{
			{ID: 10, GroupName: "项目资产", Name: "院区配置", Path: "/campuses"},
			{ID: 9, GroupName: "项目资产", Name: "项目管理", Path: "/projects"},
			{ID: 8, GroupName: "项目资产", Name: "菜单管理", Path: "/project-menus"},
		}},
		{Key: "access", Name: "权限治理", Items: []api.PortalMenu{
			{ID: 12, GroupName: "权限治理", Name: "用户与工号", Path: "/users"},
			{ID: 13, GroupName: "权限治理", Name: "角色权限", Path: "/roles"},
			{ID: 14, GroupName: "权限治理", Name: "部门管理", Path: "/departments"},
		}},
		{Key: "settings", Name: "系统设置", Items: []api.PortalMenu{
			{ID: 11, GroupName: "系统设置", Name: "数据字典", Path: "/dictionaries"},
			{ID: 15, GroupName: "系统设置", Name: "知识库", Path: "/knowledge-base"},
		}},
	})
	a.openPlatformMenu(api.PortalMenu{ID: 12, GroupName: "权限治理", Name: "用户与工号", Path: "/users"})
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	for _, want := range []string{"工作台", "院区配置", "用户与工号", "系统设置", "数据字典", "浅色", "深色"} {
		if !tt.HasText(want) {
			t.Fatalf("侧边栏或主题按钮缺少 %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("⌂  工作台") {
		t.Fatalf("侧边栏仍在使用旧的图标文字: %q", tt.Texts())
	}
	if a.currentTheme() != themeDark {
		t.Fatalf("默认应为深色主题，得到 %s", a.currentTheme())
	}
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("点击浅色: %v", err)
	}
	tt.Frame()
	if a.currentTheme() != themeLight || prefs.theme != themeLight {
		t.Fatalf("浅色主题未生效: mode=%s prefs=%s", a.currentTheme(), prefs.theme)
	}
	if err := tt.Click("深色"); err != nil {
		t.Fatalf("点击深色: %v", err)
	}
	tt.Frame()
	if a.currentTheme() != themeDark {
		t.Fatalf("深色主题未恢复: %s", a.currentTheme())
	}
	if err := tt.Click("工作台"); err != nil {
		t.Fatalf("点击工作台: %v", err)
	}
	tt.Frame()
	if a.screen != screenWorkbench {
		t.Fatalf("未返回工作台: %d", a.screen)
	}
}

func TestLoginControlsStayLightOnDarkAppearance(t *testing.T) {
	a := newApp(&fakeAPI{}, &memorySecrets{}, &memoryPrefs{username: "admin", theme: themeDark})
	a.showLogin("")
	tt := ui.NewTesterWith(a.view, 1280, 800, ui.TesterOptions{Dark: true})
	rect, ok := tt.Find("工号")
	if !ok {
		t.Fatalf("找不到工号输入框: %q", tt.Texts())
	}
	img := tt.Image()
	x, y := int(rect.X+rect.W/2), int(rect.Y+rect.H/2)
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		t.Fatalf("工号输入框位置超出画面: %#v", rect)
	}
	pixel := img.RGBAAt(x, y)
	if pixel.R < 200 || pixel.G < 200 || pixel.B < 200 {
		t.Fatalf("深色系统外观下登录输入框仍是深色: %#v at %d,%d", pixel, x, y)
	}
	if !tt.HasText("按住滑块，向右拖动") {
		t.Fatalf("滑块提示缺失: %q", tt.Texts())
	}
}

func TestThemePreferenceRestoredOnNewApp(t *testing.T) {
	prefs := &memoryPrefs{theme: themeLight}
	a := newApp(&fakeAPI{}, &memorySecrets{}, prefs)
	if a.currentTheme() != themeLight {
		t.Fatalf("未恢复已保存的浅色主题: %s", a.currentTheme())
	}
}

func TestTableRowFillUsesHoverAndSelectedColors(t *testing.T) {
	for _, mode := range []string{themeDark, themeLight} {
		applyPalette(mode)
		if got, want := tableRowFill(false, false), portalBG; got != want {
			t.Fatalf("%s 默认行背景错误: got=%#v want=%#v", mode, got, want)
		}
		if got, want := tableRowFill(false, true), portalHover; got != want {
			t.Fatalf("%s 悬浮行背景错误: got=%#v want=%#v", mode, got, want)
		}
		if got, want := tableRowFill(true, false), portalSelected; got != want {
			t.Fatalf("%s 选中行背景错误: got=%#v want=%#v", mode, got, want)
		}
		if got, want := tableRowFill(true, true), portalSelectedHover; got != want {
			t.Fatalf("%s 选中行悬浮背景错误: got=%#v want=%#v", mode, got, want)
		}
		if tableRowFill(false, true) == tableRowFill(false, false) {
			t.Fatalf("%s 悬浮背景不能和默认行背景相同", mode)
		}
		if tableRowFill(true, true) == tableRowFill(true, false) {
			t.Fatalf("%s 选中行悬浮背景不能和选中背景相同", mode)
		}
	}
	applyPalette(themeDark)
}

func TestTableRowHoverUsesLighterBackground(t *testing.T) {
	permissions := api.AdminPermissions{Read: true, Create: true, Update: true, Delete: true}
	userRow := map[string]any{
		"user_id": float64(31), "employee_no": "N001", "real_name": "张护士", "dept_id": float64(6),
		"dept_name": "急诊科", "role_ids": "9", "phonenumber": "13800138000", "email": "nurse@example.com", "status": "0",
	}
	service := &fakeAPI{
		projects:       []api.Project{{ID: 2, Code: "ER", Name: "急诊系统"}},
		adminResources: []api.AdminResource{{Key: "users", Label: "用户与工号", Permissions: permissions}},
		adminRowsByResource: map[string]api.AdminRows{
			"users": {Rows: []map[string]any{userRow}, Total: 1},
		},
		userOptions: api.UserAdminOptions{
			Departments: []api.DepartmentOption{{ID: 6, Name: "急诊科", Status: "0"}},
			Roles:       []api.RoleOption{{ID: 9, Name: "护士", Key: "nurse", Status: "0"}},
			Permissions: permissions,
		},
	}
	a := newApp(service, &memorySecrets{}, &memoryPrefs{})
	a.async = func(fn func()) { fn() }
	a.showWorkbench("token", api.User{EmployeeNo: "A001"}, nil, nil)
	a.openPlatformMenu(api.PortalMenu{ID: 12, GroupName: "权限治理", Name: "用户与工号", Path: "/users"})
	tt := ui.NewTester(a.view, 1280, 900)
	tt.Frame()
	rect, ok := tt.Find("张护士")
	if !ok {
		t.Fatalf("找不到用户行: %q", tt.Texts())
	}
	before, at, ok := sampleTableRowFill(tt.Image(), rect)
	if !ok {
		t.Fatalf("未能在用户行附近采到表格背景色")
	}
	if !colorNear(before, portalBG, 2) {
		t.Fatalf("悬浮前行背景应为默认色: got=%#v want=%#v at=%v", before, portalBG, at)
	}
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	after, at, ok := sampleTableRowFill(tt.Image(), rect)
	if !ok {
		t.Fatalf("悬浮后未能采到表格背景色")
	}
	if !colorNear(after, portalHover, 2) {
		t.Fatalf("悬浮后行背景应为更浅的高亮色: got=%#v want=%#v before=%#v at=%v", after, portalHover, before, at)
	}
}

func colorNear(got, want ui.Color, slop int) bool {
	abs := func(a, b uint8) int {
		d := int(a) - int(b)
		if d < 0 {
			d = -d
		}
		return d
	}
	return abs(got.R, want.R) <= slop && abs(got.G, want.G) <= slop && abs(got.B, want.B) <= slop
}

func sampleTableRowFill(img *image.RGBA, rect ui.Rect) (ui.Color, [2]int, bool) {
	points := [][2]int{
		{int(rect.X) - 6, int(rect.Y + rect.H/2)},
		{int(rect.X + rect.W + 4), int(rect.Y + rect.H/2)},
		{int(rect.X + rect.W/2), int(rect.Y) - 3},
		{int(rect.X + rect.W/2), int(rect.Y+rect.H) + 2},
	}
	for _, p := range points {
		if p[0] < img.Bounds().Min.X || p[1] < img.Bounds().Min.Y || p[0] >= img.Bounds().Max.X || p[1] >= img.Bounds().Max.Y {
			continue
		}
		c := img.RGBAAt(p[0], p[1])
		got := ui.Color{R: c.R, G: c.G, B: c.B, A: c.A}
		if colorNear(got, portalBG, 2) || colorNear(got, portalHover, 2) || colorNear(got, portalSelected, 2) || colorNear(got, portalSelectedHover, 2) {
			return got, p, true
		}
	}
	return ui.Color{}, [2]int{}, false
}
