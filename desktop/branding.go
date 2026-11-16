package main

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/emis-logo.png
var emisLogoPNG []byte

var emisLogo = func() *ui.Bitmap {
	bitmap, err := ui.DecodeBitmap(emisLogoPNG)
	if err != nil {
		panic("无法解码 EMIS 品牌图标: " + err.Error())
	}
	return bitmap
}()

func brandMark(c *ui.Context, size float32) {
	ui.Image(c, emisLogo).Size(size, size).Label("EMIS")
}
