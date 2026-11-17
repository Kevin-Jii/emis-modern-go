package overlay

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// Package overlay 提供桌面端可复用的 Dialog 和 Drawer，带进入和退出过渡动画。
// 每帧都要调用 Dialog / Drawer，并传入同一个 *open：关闭后仍会继续绘制，直到退出动画结束。
// 点击遮罩或按下 Escape 会将 *open 置为 false。

const (
	defaultDialogWidth float32 = 640
	defaultDrawerWidth float32 = 520
)

// Side 是抽屉滑出的方向。
type Side int

const (
	// SideRight 从右侧滑入，是默认方向。
	SideRight Side = iota
	// SideLeft 从左侧滑入。
	SideLeft
)

// Options 可覆盖弹层的尺寸和外观；零值使用默认样式。
type Options struct {
	Width      float32
	MaxHeight  float32
	Side       Side
	Background ui.Color
	Backdrop   ui.Color
}

type kind int

const (
	kindDialog kind = iota
	kindDrawer
)

type host struct {
	visible bool
	primed  bool
}

var hosts = map[string]*host{}

var defaultAnim = ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut}

var (
	defaultPanelBG = ui.Hex("#12243c")
	defaultBorder  = ui.Hex("#355273")
	defaultScrim   = ui.RGBA(0, 0, 0, 0.45)
)

// UsePalette 切换弹层的深色或浅色配色。
func UsePalette(dark bool) {
	if dark {
		defaultPanelBG = ui.Hex("#12243c")
		defaultBorder = ui.Hex("#355273")
		defaultScrim = ui.RGBA(0, 0, 0, 0.45)
		return
	}
	defaultPanelBG = ui.Hex("#ffffff")
	defaultBorder = ui.Hex("#e2e8f0")
	defaultScrim = ui.RGBA(15, 23, 42, 0.35)
}

func hostFor(open *bool) (string, *host) {
	key := fmt.Sprintf("%p", open)
	st := hosts[key]
	if st == nil {
		st = &host{}
		hosts[key] = st
	}
	return key, st
}

func release(key string) {
	delete(hosts, key)
}

func (o Options) width(k kind) float32 {
	if o.Width > 0 {
		return o.Width
	}
	if k == kindDrawer {
		return defaultDrawerWidth
	}
	return defaultDialogWidth
}

func (o Options) panelBackground() ui.Color {
	if o.Background == (ui.Color{}) {
		return defaultPanelBG
	}
	return o.Background
}

func (o Options) backdropColor(progress float32) ui.Color {
	base := o.Backdrop
	if base == (ui.Color{}) {
		base = defaultScrim
	}
	return ui.RGBA(base.R, base.G, base.B, (float32(base.A)/255)*progress)
}

// Dialog 在窗口中央显示带动画的模态对话框。
func Dialog(c *ui.Context, open *bool, body func()) {
	DialogWith(c, open, Options{}, body)
}

// DialogWith 与 Dialog 相同，但可以指定宽度和外观。
func DialogWith(c *ui.Context, open *bool, opt Options, body func()) {
	show(c, open, kindDialog, opt, body)
}

// Drawer 从窗口右侧滑入带动画的抽屉。
func Drawer(c *ui.Context, open *bool, body func()) {
	DrawerWith(c, open, Options{}, body)
}

// DrawerWith 与 Drawer 相同，但可以指定宽度、方向和外观。
func DrawerWith(c *ui.Context, open *bool, opt Options, body func()) {
	show(c, open, kindDrawer, opt, body)
}

func show(c *ui.Context, open *bool, k kind, opt Options, body func()) {
	if open == nil {
		return
	}
	key, st := hostFor(open)
	if *open {
		st.visible = true
	}
	if !st.visible {
		release(key)
		return
	}

	target := float32(0)
	if *open {
		target = 1
	}
	width := opt.width(k)

	ui.Overlay(c, func() {
		back := ui.Box(c.Key(key + "-back")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Modal()
		if k == kindDialog {
			back = back.Center()
		}
		if !st.primed {
			back.Jump("open", 0)
			st.primed = true
		}
		progress := back.AnimateTo("open", target, defaultAnim)
		back.Background(opt.backdropColor(progress))
		if *open && (back.Clicked() || back.OverlayShortcut(0, ui.KeyEscape)) {
			*open = false
		}
		back.Children(func() {
			if !*open && progress <= 0.01 {
				st.visible = false
				st.primed = false
				release(key)
				return
			}
			role := ui.RoleDialog
			if k == kindDrawer {
				role = ui.RoleComplementary
			}
			panel := ui.Box(c.Key(key+"-panel")).Role(role).Width(width).Padding(20).Radius(12).Background(opt.panelBackground()).Border(1, defaultBorder)
			if k == kindDialog {
				if opt.MaxHeight > 0 {
					panel = panel.MaxHeight(opt.MaxHeight)
				}
				panel = panel.Scale(0.96+0.04*progress, 0.96+0.04*progress).Opacity(progress).Translate(0, 10*(1-progress))
			} else {
				panel = panel.FillHeight().Absolute().Top(0).Bottom(0).Radius(0).Opacity(progress)
				if opt.Side == SideLeft {
					panel = panel.Left(0).Translate(-width*(1-progress), 0)
				} else {
					panel = panel.Right(0).Translate(width*(1-progress), 0)
				}
			}
			panel.Children(func() {
				if body != nil {
					body()
				}
			})
			_ = panel.Clicked()
		})
	})
}
