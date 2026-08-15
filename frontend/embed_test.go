// Package frontend（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：embed_test.go
// 功能说明：验证业务模块的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package frontend

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

// TestBrandAssetsAreEmbeddedWithExpectedDimensions 验证页面 Logo 和浏览器图标均随 Go 服务嵌入，并保持预期尺寸。
func TestBrandAssetsAreEmbeddedWithExpectedDimensions(t *testing.T) {
	for path, size := range map[string]int{
		"static/emis-logo.png":        512,
		"static/favicon-32.png":       32,
		"static/favicon-192.png":      192,
		"static/apple-touch-icon.png": 180,
	} {
		content, err := Assets.ReadFile(path)
		if err != nil {
			t.Fatalf("read embedded brand asset %s: %v", path, err)
		}
		config, err := png.DecodeConfig(bytes.NewReader(content))
		if err != nil {
			t.Fatalf("decode embedded brand asset %s: %v", path, err)
		}
		if config.Width != size || config.Height != size {
			t.Fatalf("brand asset %s dimensions=%dx%d, want %dx%d", path, config.Width, config.Height, size, size)
		}
	}
}

// TestMenuDialogIgnoresBubbledChildHideEvents 验证菜单事件的预期行为、异常边界和回归约束。
func TestMenuDialogIgnoresBubbledChildHideEvents(t *testing.T) {
	script, err := Assets.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "if (event.target !== dialog) return;") {
		t.Fatal("menu dialog must ignore sl-after-hide events emitted by child Shoelace components")
	}
}

// TestLoginCredentialsUseNativeBrowserPasswordManager 验证登录页保留原生表单提交供 Chrome 识别，且不自行存储密码。
func TestLoginCredentialsUseNativeBrowserPasswordManager(t *testing.T) {
	script, err := Assets.ReadFile("static/login.js")
	if err != nil {
		t.Fatal(err)
	}
	content := string(script)
	for _, expected := range []string{
		"window.localStorage.setItem(rememberedUsernameKey", "data-login-password-toggle",
		"sliderIsVerified", "请先完成滑动验证", "pointerup", "resetSlider", "setPasswordVisible(false)",
		"form.addEventListener(\"submit\", submitLogin)", "window.addEventListener(\"pageshow\"",
	} {
		if !strings.Contains(content, expected) {
			t.Fatalf("login credential script is missing %q", expected)
		}
	}
	for _, forbidden := range []string{
		"localStorage.setItem(password", "sessionStorage", "new window.PasswordCredential",
		"navigator.credentials.store", "navigator.credentials.get", "fetch(form.action",
	} {
		if strings.Contains(content, forbidden) {
			t.Fatalf("login script must not use incompatible or unsafe credential path %q", forbidden)
		}
	}
}
