package main

import (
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

func TestThemePreferenceRestoredOnNewApp(t *testing.T) {
	prefs := &memoryPrefs{theme: themeLight}
	a := newApp(&fakeAPI{}, &memorySecrets{}, prefs)
	if a.currentTheme() != themeLight {
		t.Fatalf("未恢复已保存的浅色主题: %s", a.currentTheme())
	}
}
