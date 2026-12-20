package main

import (
	"strings"

	"emis-desktop/internal/loading"
	"emis-desktop/internal/overlay"

	"github.com/egoist/mygo/ui"
)

const (
	themeDark  = "dark"
	themeLight = "light"
)

var (
	portalLine          = ui.Hex("#355273")
	portalSidebar       = ui.Hex("#10223b")
	portalHeader        = ui.Hex("#0c1b32")
	portalSelected      = ui.Hex("#16324f")
	portalHover         = ui.Hex("#142a45")
	portalSelectedHover = ui.Hex("#1c3d5e")
	portalDanger        = ui.Hex("#f87171")
	portalHexInner      = ui.Hex("#152844f5")
	portalActiveBG      = ui.Hex("#16324f")
	portalActiveInk     = ui.Hex("#55d7f0")
	emisDarkTheme       = newEmisDarkTheme()
	emisLightTheme      = newEmisLightTheme()
	emisLoginTheme      = newEmisLoginTheme()
)

func normalizeTheme(mode string) string {
	if strings.TrimSpace(strings.ToLower(mode)) == themeLight {
		return themeLight
	}
	return themeDark
}

func (a *app) currentTheme() string {
	if a == nil {
		return themeDark
	}
	return normalizeTheme(a.themeMode)
}

func (a *app) setThemeMode(mode string) {
	mode = normalizeTheme(mode)
	a.themeMode = mode
	applyPalette(mode)
	if a.prefs != nil {
		_ = a.prefs.SetThemeMode(mode)
	}
}

func (a *app) applyAppearance(c *ui.Context) {
	mode := a.currentTheme()
	applyPalette(mode)
	if a.screen == screenLogin {
		// 登录页固定浅色分栏。系统深色外观不能套到输入框和复选框上，
		// 否则白底表单会出现深色控件。
		c.SetTheme(emisLoginTheme)
		return
	}
	if mode == themeLight {
		c.SetTheme(emisLightTheme)
		return
	}
	c.SetTheme(emisDarkTheme)
}

func applyPalette(mode string) {
	if mode == themeLight {
		portalBG = ui.Hex("#f5f7fb")
		portalInk = ui.Hex("#1f2937")
		portalMuted = ui.Hex("#6b7280")
		portalCyan = ui.Hex("#3068e8")
		portalLine = ui.Hex("#e2e8f0")
		portalSidebar = ui.Hex("#ffffff")
		portalHeader = ui.Hex("#ffffff")
		portalSelected = ui.Hex("#e8eefc")
		portalHover = ui.Hex("#e7eef9")
		portalSelectedHover = ui.Hex("#d7e3f8")
		portalDanger = ui.Hex("#dc2626")
		portalHexInner = ui.Hex("#fffffff0")
		portalActiveBG = ui.Hex("#f0f4fd")
		portalActiveInk = ui.Hex("#3068e8")
		loading.UsePalette(false)
		overlay.UsePalette(false)
		return
	}
	portalBG = ui.Hex("#0c1b32")
	portalInk = ui.Hex("#e8f5ff")
	portalMuted = ui.Hex("#a1b7d0")
	portalCyan = ui.Hex("#55d7f0")
	portalLine = ui.Hex("#355273")
	portalSidebar = ui.Hex("#10223b")
	portalHeader = ui.Hex("#0c1b32")
	portalSelected = ui.Hex("#16324f")
	portalHover = ui.Hex("#142a45")
	portalSelectedHover = ui.Hex("#1c3d5e")
	portalDanger = ui.Hex("#f87171")
	portalHexInner = ui.Hex("#152844f5")
	portalActiveBG = ui.Hex("#16324f")
	portalActiveInk = ui.Hex("#55d7f0")
	loading.UsePalette(true)
	overlay.UsePalette(true)
}

func newEmisDarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = ui.Hex("#0c1b32")
	t.Surface = ui.Hex("#12243c")
	t.SurfaceHover = ui.Hex("#16324f")
	t.SurfacePressed = ui.Hex("#1a3a5a")
	t.Border = ui.Hex("#355273")
	t.Text = ui.Hex("#e8f5ff")
	t.TextMuted = ui.Hex("#a1b7d0")
	t.Accent = ui.Hex("#55d7f0")
	t.AccentHover = ui.Hex("#7ae0f4")
	t.AccentPressed = ui.Hex("#3bc4de")
	t.AccentText = ui.Hex("#0c1b32")
	t.Danger = ui.Hex("#f87171")
	t.Selection = ui.RGBA(85, 215, 240, 0.28)
	t.Focus = ui.RGBA(85, 215, 240, 0.55)
	t.InactiveAccent = t.Accent
	return t
}

func newEmisLightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = ui.Hex("#f5f7fb")
	t.Surface = ui.Hex("#ffffff")
	t.SurfaceHover = ui.Hex("#eef2f7")
	t.SurfacePressed = ui.Hex("#e5eaf1")
	t.Border = ui.Hex("#e2e8f0")
	t.Text = ui.Hex("#1f2937")
	t.TextMuted = ui.Hex("#6b7280")
	t.Accent = ui.Hex("#3068e8")
	t.AccentHover = ui.Hex("#2557d6")
	t.AccentPressed = ui.Hex("#1e4cc0")
	t.AccentText = ui.Hex("#ffffff")
	t.Danger = ui.Hex("#dc2626")
	t.Selection = ui.RGBA(48, 104, 232, 0.22)
	t.Focus = ui.RGBA(48, 104, 232, 0.45)
	t.InactiveAccent = t.Accent
	return t
}

func newEmisLoginTheme() *ui.Theme {
	t := newEmisLightTheme()
	t.Background = ui.Hex("#ffffff")
	t.Surface = ui.Hex("#f3f7f9")
	t.SurfaceHover = ui.Hex("#e8eef2")
	t.SurfacePressed = ui.Hex("#dde6eb")
	t.Border = ui.Hex("#cbd5dc")
	t.Text = ui.Hex("#263746")
	t.TextMuted = ui.Hex("#71808d")
	t.Accent = ui.Hex("#3068e8")
	t.AccentHover = ui.Hex("#2557d6")
	t.AccentPressed = ui.Hex("#1e4cc0")
	t.AccentText = ui.Hex("#ffffff")
	t.Danger = ui.Hex("#c0392b")
	t.Selection = ui.RGBA(48, 104, 232, 0.22)
	t.Focus = ui.RGBA(48, 104, 232, 0.45)
	t.InactiveAccent = t.Accent
	t.Radius = 6
	return t
}

func (a *app) themeToggle(c *ui.Context) {
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		a.themeModeButton(c, "浅色", themeLight, iconSun)
		a.themeModeButton(c, "深色", themeDark, iconMoon)
	})
}

func (a *app) themeModeButton(c *ui.Context, label, mode string, icon *ui.SVG) {
	active := a.currentTheme() == mode
	bg, ink, border := ui.Color{}, portalInk, portalLine
	if active {
		bg, ink, border = portalActiveBG, portalActiveInk, portalActiveBG
	}
	button := ui.Button(c.Key("theme-mode-"+mode), "").Label(label).Height(32).Padding(0, 10).Radius(8).Background(bg).TextColor(ink).Border(1, border)
	button.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(14, 14)
			ui.Text(c, label).FontSize(12)
		})
	})
	if button.Clicked() {
		a.setThemeMode(mode)
	}
}

func tableRowFill(selected, hovered bool) ui.Color {
	switch {
	case selected && hovered:
		return portalSelectedHover
	case selected:
		return portalSelected
	case hovered:
		return portalHover
	default:
		return portalBG
	}
}

func styledTableRow(row ui.Element, selected bool) ui.Element {
	return row.Background(tableRowFill(selected, row.Hovered()))
}
