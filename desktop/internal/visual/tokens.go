// Package visual 固化桌面原生界面与现有 Web 界面共享的视觉契约。
package visual

const (
	LoginIntroMinWidth = 420
	LoginPanelMinWidth = 440
	LoginPanelPadding  = 48
	LoginFormWidth     = 390
	ControlHeight      = 44
	ControlRadius      = 6

	PortalHeaderHeight = 76
	HexWidth           = 144
	HexHeight          = 154
	HexGap             = 8
	HexRowOverlap      = 32
)

// Color 是不依赖渲染引擎的 RGBA 视觉令牌。
type Color struct{ R, G, B, A uint8 }

var (
	PortalBackground = Color{0x0c, 0x1b, 0x32, 0xff}
	PortalSurface    = Color{0x15, 0x28, 0x44, 0xeb}
	PortalInk        = Color{0xe8, 0xf5, 0xff, 0xff}
	PortalMuted      = Color{0xa1, 0xb7, 0xd0, 0xff}
	PortalCyan       = Color{0x55, 0xd7, 0xf0, 0xff}
	PortalViolet     = Color{0xa7, 0x8b, 0xfa, 0xff}
)
