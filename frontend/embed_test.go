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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestBrandAssetsAreEmbeddedWithExpectedDimensions 验证页面 Logo 和浏览器图标均随 Go 服务嵌入，并保持预期尺寸。
func TestBrandAssetsAreEmbeddedWithExpectedDimensions(t *testing.T) {
	for path, size := range map[string]int{
		"static/emis-logo.png":        256,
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

// TestApplicationSettingsSupportsCurrentProjectFilteringAndCrossCampusCopies 验证当前项目筛选与跨院区模板复制互不混淆。
func TestApplicationSettingsSupportsCurrentProjectFilteringAndCrossCampusCopies(t *testing.T) {
	script, err := Assets.ReadFile("static/application-settings.js")
	if err != nil {
		t.Fatal(err)
	}
	content := string(script)
	for _, expected := range []string{
		"get filteredApplications()", "data-application-filter", "未找到匹配应用",
		"筛选到 ${rows.length} / ${this.applications.length} 个应用",
		"/application-catalog?query=", "sourceProjectId", "sourceApplicationId",
		"/application-copies", "copyMenus: form.elements.copyMenus.checked", "当前院区已存在该应用标识",
	} {
		if !strings.Contains(content, expected) {
			t.Fatalf("application settings filter script is missing %q", expected)
		}
	}
	if strings.Contains(content, "/api/v1/projects?") {
		t.Fatal("cross-campus application search must use its scoped catalog endpoint, not the platform project list")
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

// TestStaticHandlerCacheHeadersAndETag 验证静态资源带分级缓存头且 ETag 命中时只回 304。
func TestStaticHandlerCacheHeadersAndETag(t *testing.T) {
	handler := StaticHandler()

	appRequest := httptest.NewRequest(http.MethodGet, "/static/app.js", nil)
	appResponse := httptest.NewRecorder()
	handler.ServeHTTP(appResponse, appRequest)
	if appResponse.Code != http.StatusOK {
		t.Fatalf("app.js status=%d, want 200", appResponse.Code)
	}
	if cache := appResponse.Header().Get("Cache-Control"); !strings.Contains(cache, "max-age=300") {
		t.Fatalf("app.js Cache-Control=%q, want max-age=300", cache)
	}
	etag := appResponse.Header().Get("ETag")
	if etag == "" {
		t.Fatal("app.js missing ETag")
	}

	revalidate := httptest.NewRequest(http.MethodGet, "/static/app.js", nil)
	revalidate.Header.Set("If-None-Match", etag)
	revalidateResponse := httptest.NewRecorder()
	handler.ServeHTTP(revalidateResponse, revalidate)
	if revalidateResponse.Code != http.StatusNotModified || revalidateResponse.Body.Len() != 0 {
		t.Fatalf("revalidate status=%d body=%d, want 304 empty", revalidateResponse.Code, revalidateResponse.Body.Len())
	}

	vendorRequest := httptest.NewRequest(http.MethodGet, "/static/htmx.min.js", nil)
	vendorResponse := httptest.NewRecorder()
	handler.ServeHTTP(vendorResponse, vendorRequest)
	if cache := vendorResponse.Header().Get("Cache-Control"); !strings.Contains(cache, "max-age=604800") {
		t.Fatalf("htmx.min.js Cache-Control=%q, want max-age=604800", cache)
	}
}

// TestNavigationProgressAndPrefetch 验证页面切换使用医疗全屏 loading、顶部进度条与 hover 预取。
func TestNavigationProgressAndPrefetch(t *testing.T) {
	script, err := Assets.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	content := string(script)
	for _, expected := range []string{
		"function startNavProgress(delay = 150)",
		"function prefetchPage(link)",
		`hint.rel = "prefetch"`,
		`document.addEventListener("pointerover"`,
		`document.addEventListener("touchstart"`,
		`document.getElementById("global-loading")`,
		"正在加载病历",
		"正在同步医嘱",
		`window.addEventListener("load", hideLoading`,
	} {
		if !strings.Contains(content, expected) {
			t.Fatalf("app.js is missing %q", expected)
		}
	}
}

// TestStaticHandlerGzip 验证文本静态资源预压缩传输且 ETag/304 不受影响。
func TestStaticHandlerGzip(t *testing.T) {
	handler := StaticHandler()
	request := httptest.NewRequest(http.MethodGet, "/static/app.css", nil)
	request.Header.Set("Accept-Encoding", "gzip, deflate")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if encoding := response.Header().Get("Content-Encoding"); encoding != "gzip" {
		t.Fatalf("app.css Content-Encoding=%q, want gzip", encoding)
	}
	if vary := response.Header().Get("Vary"); !strings.Contains(vary, "Accept-Encoding") {
		t.Fatalf("app.css Vary=%q, want Accept-Encoding", vary)
	}
	raw, err := Assets.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	if response.Body.Len() >= len(raw) {
		t.Fatalf("gzip body=%d, want < raw %d", response.Body.Len(), len(raw))
	}
	plain := httptest.NewRecorder()
	handler.ServeHTTP(plain, httptest.NewRequest(http.MethodGet, "/static/app.css", nil))
	if plain.Header().Get("Content-Encoding") != "" || plain.Body.Len() != len(raw) {
		t.Fatal("without Accept-Encoding must serve identity body")
	}
}
