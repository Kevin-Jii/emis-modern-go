package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"emis-unified-go/internal/config"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"0.2.0", "0.1.0", 1, true},
		{"0.1.0", "0.1.0", 0, true},
		{"v1.0.0", "1.0.0", 0, true},
		{"1.0", "1.0.0", 0, true},
		{"1.10.0", "1.9.9", 1, true},
		{"2.0.0", "10.0.0", -1, true},
		{"1.0.0-beta", "1.0.0", -1, true},
		{"1.0.0", "1.0.0-beta", 1, true},
		{"1.0.0-beta.2", "1.0.0-beta.10", -1, true},
		{"1.0.0-alpha", "1.0.0-beta", -1, true},
		{"1.0.0-beta", "1.0.0-beta.1", -1, true},
		{"1.0.0-1", "1.0.0-alpha", -1, true},
		{"1.0.0+build5", "1.0.0", 0, true},
		{"", "1.0.0", 0, false},
		{"abc", "1.0.0", 0, false},
		{"1.0.0.0", "1.0.0", 0, false},
		{"1..0", "1.0.0", 0, false},
		{"1.0.0-", "1.0.0", 0, false},
	}
	for _, tc := range cases {
		got, ok := compareVersions(tc.a, tc.b)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("compareVersions(%q,%q)=(%d,%v) want (%d,%v)", tc.a, tc.b, got, ok, tc.want, tc.ok)
		}
	}
}

func desktopTestServer(update config.DesktopUpdateConfig) http.Handler {
	server := &Server{profile: ProfilePlatform}
	server.config.DesktopUpdate = update
	return server.routes()
}

func getDesktopVersion(t *testing.T, handler http.Handler, query string) desktopVersionData {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/desktop/version"+query, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var envelope struct {
		Code int                `json:"code"`
		Data desktopVersionData `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Code != http.StatusOK {
		t.Fatalf("envelope code=%d", envelope.Code)
	}
	return envelope.Data
}

func TestDesktopVersionUpdateAvailableAndPlatformURL(t *testing.T) {
	handler := desktopTestServer(config.DesktopUpdateConfig{
		Enabled:       true,
		LatestVersion: "0.2.0",
		DownloadURL:   "https://example.com/generic.tar.gz",
		DownloadURLs: map[string]string{
			"darwin-arm64":  "https://example.com/mac.tar.gz",
			"windows-amd64": "https://example.com/win.zip",
		},
		ReleaseNotes: "修复若干问题",
		PublishedAt:  "2026-12-21T00:00:00+08:00",
	})

	data := getDesktopVersion(t, handler, "?platform=darwin-arm64&current=0.1.0")
	if !data.UpdateAvailable || data.ForceUpdate {
		t.Fatalf("expected optional update: %+v", data)
	}
	if data.DownloadURL != "https://example.com/mac.tar.gz" {
		t.Fatalf("platform url not selected: %+v", data)
	}
	if data.LatestVersion != "0.2.0" || data.ReleaseNotes == "" || data.PublishedAt == "" {
		t.Fatalf("fields missing: %+v", data)
	}

	// 未知平台回退通用地址；已是最新版无更新。
	data = getDesktopVersion(t, handler, "?platform=linux-amd64&current=0.2.0")
	if data.UpdateAvailable || data.DownloadURL != "https://example.com/generic.tar.gz" {
		t.Fatalf("expected no update with generic url: %+v", data)
	}
	// current 缺省按 0.0.0，提示更新；非法 current 不误报。
	if data = getDesktopVersion(t, handler, ""); !data.UpdateAvailable {
		t.Fatalf("missing current should prompt update: %+v", data)
	}
	if data = getDesktopVersion(t, handler, "?current=not-a-version"); data.UpdateAvailable || data.ForceUpdate {
		t.Fatalf("invalid current must not prompt: %+v", data)
	}
}

func TestDesktopVersionForceUpdate(t *testing.T) {
	base := config.DesktopUpdateConfig{Enabled: true, LatestVersion: "0.3.0"}

	mandatory := base
	mandatory.Mandatory = true
	data := getDesktopVersion(t, desktopTestServer(mandatory), "?current=0.2.0")
	if !data.UpdateAvailable || !data.ForceUpdate {
		t.Fatalf("mandatory update must force: %+v", data)
	}
	// 已最新时 mandatory 不强制。
	data = getDesktopVersion(t, desktopTestServer(mandatory), "?current=0.3.0")
	if data.UpdateAvailable || data.ForceUpdate {
		t.Fatalf("up-to-date must not force: %+v", data)
	}

	minSupported := base
	minSupported.MinSupportedVersion = "0.2.0"
	data = getDesktopVersion(t, desktopTestServer(minSupported), "?current=0.1.9")
	if !data.ForceUpdate {
		t.Fatalf("below min supported must force: %+v", data)
	}
	data = getDesktopVersion(t, desktopTestServer(minSupported), "?current=0.2.0")
	if data.ForceUpdate || !data.UpdateAvailable {
		t.Fatalf("at min supported is optional update: %+v", data)
	}
}

func TestDesktopVersionDisabledOrNoVersion(t *testing.T) {
	for _, update := range []config.DesktopUpdateConfig{
		{Enabled: false, LatestVersion: "9.9.9", Mandatory: true, MinSupportedVersion: "9.0.0"},
		{Enabled: true, LatestVersion: "", Mandatory: true},
		{},
	} {
		data := getDesktopVersion(t, desktopTestServer(update), "?current=0.1.0")
		if data.UpdateAvailable || data.ForceUpdate {
			t.Fatalf("disabled/no-version must not prompt: %+v -> %+v", update, data)
		}
	}
}

func TestDesktopUpdateFileServingAndTraversal(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"update-darwin-arm64.json": `{"version":"0.2.0"}`,
		"emis-0.2.0.tar.gz":        "archive-bytes",
		"emis-0.1.0-0.2.0.delta":   "delta-bytes",
		"SHA256SUMS":               "abc  emis-0.2.0.tar.gz\n",
		"install.sh":               "#!/bin/sh\n",
		"secret.yaml":              "should-not-serve",
		".env":                     "should-not-serve",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// 清单目录外的文件与指向它的符号链接（白名单名）都不得被读到。
	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.WriteFile(outside, []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "linked.json")); err != nil {
		t.Fatal(err)
	}

	handler := desktopTestServer(config.DesktopUpdateConfig{Enabled: true, ManifestDir: dir})
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	if rec := get("/api/v1/desktop/updates/update-darwin-arm64.json"); rec.Code != http.StatusOK ||
		rec.Body.String() != `{"version":"0.2.0"}` {
		t.Fatalf("manifest: status=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, name := range []string{"emis-0.2.0.tar.gz", "emis-0.1.0-0.2.0.delta", "SHA256SUMS", "install.sh"} {
		if rec := get("/api/v1/desktop/updates/" + name); rec.Code != http.StatusOK {
			t.Errorf("%s: status=%d", name, rec.Code)
		}
	}
	for _, path := range []string{
		"/api/v1/desktop/updates/missing.json",      // 不存在
		"/api/v1/desktop/updates/secret.yaml",       // 非白名单扩展名
		"/api/v1/desktop/updates/.env",              // 隐藏文件
		"/api/v1/desktop/updates/linked.json",       // 符号链接逃逸
		"/api/v1/desktop/updates/..%2Foutside.json", // 编码穿越
		"/api/v1/desktop/updates/%2e%2e%2fsecret.yaml",
		"/api/v1/desktop/updates/sub/update.json", // 子目录
	} {
		if rec := get(path); rec.Code == http.StatusOK {
			t.Errorf("%s must not be served, body=%s", path, rec.Body.String())
		}
	}
	// 直接校验文件名函数（路由层已挡多段路径，这里覆盖穿越串本身）。
	for _, name := range []string{"../outside.json", "..\\outside.json", "/etc/passwd", "a/b.json", "..json", ""} {
		if validDesktopUpdateFileName(name) {
			t.Errorf("validDesktopUpdateFileName(%q) must be false", name)
		}
	}

	// enabled=false 时清单一律 404（与版本接口同开关）。
	disabled := desktopTestServer(config.DesktopUpdateConfig{Enabled: false, ManifestDir: dir})
	rec := httptest.NewRecorder()
	disabled.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/desktop/updates/update-darwin-arm64.json", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled manifest status=%d", rec.Code)
	}
}

// TestDesktopRoutesOnlyOnPlatform 校验桌面发布路由只在 platform/unified
// 注册，业务服务 profile 不暴露（route ownership 的全局路由补充）。
func TestDesktopRoutesOnlyOnPlatform(t *testing.T) {
	for _, profile := range []Profile{ProfileEmergency, ProfileFirstAid, ProfileAesthetic} {
		server := &Server{profile: profile}
		server.config.DesktopUpdate = config.DesktopUpdateConfig{Enabled: true, LatestVersion: "9.9.9"}
		rec := httptest.NewRecorder()
		server.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/desktop/version?current=0.1.0", nil))
		if rec.Code == http.StatusOK {
			t.Errorf("%s must not serve desktop version route", profile)
		}
	}
}
