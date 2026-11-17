package loading

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// Package loading 提供桌面端可复用的加载动画：Overlay 是全窗口遮罩，Inline 用于表格等占满剩余区域的位置，Status 是紧凑的一行提示。

var (
	defaultMessage = "加载中…"
	panelBG        = ui.Hex("#12243c")
	panelBorder    = ui.Hex("#355273")
	spinnerColor   = ui.Hex("#55d7f0")
	messageColor   = ui.Hex("#e8f5ff")
	mutedColor     = ui.Hex("#a1b7d0")
	scrim          = ui.RGBA(0, 0, 0, 0.45)
)

// UsePalette 切换加载动画的深色或浅色配色。
func UsePalette(dark bool) {
	if dark {
		panelBG, panelBorder = ui.Hex("#12243c"), ui.Hex("#355273")
		spinnerColor, messageColor, mutedColor = ui.Hex("#55d7f0"), ui.Hex("#e8f5ff"), ui.Hex("#a1b7d0")
		scrim = ui.RGBA(0, 0, 0, 0.45)
		return
	}
	panelBG, panelBorder = ui.Hex("#ffffff"), ui.Hex("#e2e8f0")
	spinnerColor, messageColor, mutedColor = ui.Hex("#3068e8"), ui.Hex("#1f2937"), ui.Hex("#6b7280")
	scrim = ui.RGBA(15, 23, 42, 0.35)
}

func loadingMessage(message string) string {
	if text := strings.TrimSpace(message); text != "" {
		return text
	}
	return defaultMessage
}

// Overlay 在整个窗口上显示不可关闭的加载遮罩。open 为 false 时不绘制。点击遮罩或按 Escape 都不会关闭。
func Overlay(c *ui.Context, open bool, message string) {
	if !open {
		return
	}
	text := loadingMessage(message)
	ui.Overlay(c, func() {
		back := ui.Box(c.Key("global-loading-back")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Background(scrim).Center().Modal()
		_ = back.Clicked()
		back.Children(func() {
			ui.Column(c.Key("global-loading-panel")).Gap(12).Padding(22, 28).Radius(12).Background(panelBG).Border(1, panelBorder).Center().Children(func() {
				ui.Spinner(c).Label(text).FontSize(24).TextColor(spinnerColor)
				ui.Text(c, text).FontSize(14).TextColor(messageColor)
			})
		})
	})
}

// Inline 在当前布局中居中显示加载动画，并占满剩余高度，适合表格和列表区域。
func Inline(c *ui.Context, message string) {
	text := loadingMessage(message)
	ui.Column(c).Grow(1).FillWidth().Center().Gap(10).Children(func() {
		ui.Spinner(c).Label(text).FontSize(22).TextColor(spinnerColor)
		ui.Text(c, text).TextColor(mutedColor)
	})
}

// Status 用紧凑的一行显示加载动画，适合工具栏、表单或对话框内部。
func Status(c *ui.Context, message string) {
	text := loadingMessage(message)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Spinner(c).Label(text).FontSize(14).TextColor(spinnerColor)
		ui.Text(c, text).TextColor(mutedColor)
	})
}
