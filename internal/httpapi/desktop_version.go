package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

// 桌面端版本发布（platform/unified 全局路由，无需登录：桌面启动未登录
// 也要查更新）。配置驱动，见 config.DesktopUpdateConfig。
//
//   - GET /api/v1/desktop/version?platform=darwin-arm64&current=0.1.0
//     返回统一信封 data:{enabled,latestVersion,minSupportedVersion,
//     downloadUrl,releaseNotes,mandatory,publishedAt,updateAvailable,
//     forceUpdate}。updateAvailable=latest>current；forceUpdate=
//     mandatory 且有新版，或 current<minSupportedVersion。
//     enabled=false 或 latestVersion 为空时两标志恒 false。
//     current 缺省按 0.0.0 处理（过旧客户端未上报版本也提示更新），
//     current 非法版本串则两标志 false（不误报）。
//   - GET/HEAD /api/v1/desktop/updates/{file}
//     托管 MyGo updater 清单目录（desktop_update.manifest_dir）中的
//     update-<platform>.json、*.tar.gz、*.delta、SHA256SUMS、
//     install.sh 等白名单文件。桌面 mygo.json 的 updates.url 指向
//     https://<域名>/api/v1/desktop/updates 即可自动更新
//     （updater 要求 HTTPS，环回地址除外）。
//     enabled=false、文件不存在或不在白名单内一律 404。

type desktopVersionData struct {
	Enabled             bool   `json:"enabled"`
	LatestVersion       string `json:"latestVersion"`
	MinSupportedVersion string `json:"minSupportedVersion"`
	DownloadURL         string `json:"downloadUrl"`
	ReleaseNotes        string `json:"releaseNotes"`
	Mandatory           bool   `json:"mandatory"`
	PublishedAt         string `json:"publishedAt"`
	UpdateAvailable     bool   `json:"updateAvailable"`
	ForceUpdate         bool   `json:"forceUpdate"`
}

// apiDesktopVersion 返回桌面端最新版本信息与是否需要（强制）更新。
func (s *Server) apiDesktopVersion(w http.ResponseWriter, r *http.Request) {
	update := s.config.DesktopUpdate
	platform := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("platform")))
	current := strings.TrimSpace(r.URL.Query().Get("current"))
	if current == "" {
		current = "0.0.0"
	}
	data := desktopVersionData{
		Enabled:             update.Enabled,
		LatestVersion:       update.LatestVersion,
		MinSupportedVersion: update.MinSupportedVersion,
		DownloadURL:         desktopDownloadURL(update.DownloadURL, update.DownloadURLs, platform),
		ReleaseNotes:        update.ReleaseNotes,
		Mandatory:           update.Mandatory,
		PublishedAt:         update.PublishedAt,
	}
	if update.Enabled && update.LatestVersion != "" {
		if cmp, ok := compareVersions(update.LatestVersion, current); ok && cmp > 0 {
			data.UpdateAvailable = true
		}
		if data.UpdateAvailable && update.Mandatory {
			data.ForceUpdate = true
		}
		if update.MinSupportedVersion != "" {
			if cmp, ok := compareVersions(current, update.MinSupportedVersion); ok && cmp < 0 {
				data.ForceUpdate = true
			}
		}
	}
	s.writeJSON(w, http.StatusOK, map[string]any{
		"code": http.StatusOK, "message": "ok", "data": data,
	})
}

// desktopDownloadURL 按平台选下载地址：命中 download_urls 用对应
// 地址，否则回退通用 download_url。
func desktopDownloadURL(generic string, byPlatform map[string]string, platform string) string {
	if platform != "" {
		if url := strings.TrimSpace(byPlatform[platform]); url != "" {
			return url
		}
	}
	return generic
}

// apiDesktopUpdateFile 托管 MyGo updater 清单文件。只允许清单目录
// 直属的白名单文件名，防目录穿越与符号链接逃逸；其余一律 404，
// 不泄露目录结构。
func (s *Server) apiDesktopUpdateFile(w http.ResponseWriter, r *http.Request) {
	update := s.config.DesktopUpdate
	name := chi.URLParam(r, "file")
	if !update.Enabled || !validDesktopUpdateFileName(name) {
		s.writeAPIError(w, http.StatusNotFound, "DESKTOP_UPDATE_FILE_NOT_FOUND", "更新文件不存在")
		return
	}
	dir, err := filepath.EvalSymlinks(update.ManifestDir)
	if err != nil {
		s.writeAPIError(w, http.StatusNotFound, "DESKTOP_UPDATE_FILE_NOT_FOUND", "更新文件不存在")
		return
	}
	path, err := filepath.EvalSymlinks(filepath.Join(dir, name))
	if err != nil || filepath.Dir(path) != dir {
		s.writeAPIError(w, http.StatusNotFound, "DESKTOP_UPDATE_FILE_NOT_FOUND", "更新文件不存在")
		return
	}
	file, err := os.Open(path)
	if err != nil {
		s.writeAPIError(w, http.StatusNotFound, "DESKTOP_UPDATE_FILE_NOT_FOUND", "更新文件不存在")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		s.writeAPIError(w, http.StatusNotFound, "DESKTOP_UPDATE_FILE_NOT_FOUND", "更新文件不存在")
		return
	}
	w.Header().Set("Content-Type", desktopUpdateContentType(name))
	// 清单与归档同名覆盖发布时客户端必须重新校验（ServeContent
	// 支持 If-Modified-Since 返回 304，不重复下载大归档）。
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, name, info.ModTime(), file)
}

// validDesktopUpdateFileName 校验清单文件名：单段、无穿越字符，
// 且为 SHA256SUMS/install.sh 或白名单扩展名。
func validDesktopUpdateFileName(name string) bool {
	if name == "" || len(name) > 255 || name != filepath.Base(name) ||
		strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return false
	}
	for _, char := range name {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || char == '.' || char == '-' || char == '_' || char == '+' {
			continue
		}
		return false
	}
	if name == "SHA256SUMS" || name == "install.sh" {
		return true
	}
	lower := strings.ToLower(name)
	for _, suffix := range []string{".json", ".tar.gz", ".tgz", ".zip", ".delta"} {
		if strings.HasSuffix(lower, suffix) && len(name) > len(suffix) {
			return true
		}
	}
	return false
}

func desktopUpdateContentType(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".json"):
		return "application/json; charset=utf-8"
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return "application/gzip"
	case strings.HasSuffix(lower, ".zip"):
		return "application/zip"
	case name == "install.sh":
		return "text/x-shellscript; charset=utf-8"
	case name == "SHA256SUMS":
		return "text/plain; charset=utf-8"
	default: // .delta 等二进制增量包
		return "application/octet-stream"
	}
}

// compareVersions 比较两个 semver 版本串（支持可选 v 前缀、
// x.y.z 核心、-beta.1 预发布与 +build 元数据忽略）。
// 返回 -1/0/1；任一版本串非法时 ok=false。
// 预发布排序按 semver：正式版 > 预发布；预发布标识逐段比较，
// 纯数字按数值且小于字母标识，段数少者更小（前缀相同时）。
func compareVersions(a, b string) (int, bool) {
	parsedA, okA := parseVersion(a)
	parsedB, okB := parseVersion(b)
	if !okA || !okB {
		return 0, false
	}
	for i := range parsedA.core {
		if parsedA.core[i] != parsedB.core[i] {
			if parsedA.core[i] < parsedB.core[i] {
				return -1, true
			}
			return 1, true
		}
	}
	switch {
	case len(parsedA.prerelease) == 0 && len(parsedB.prerelease) == 0:
		return 0, true
	case len(parsedA.prerelease) == 0:
		return 1, true
	case len(parsedB.prerelease) == 0:
		return -1, true
	}
	for i := 0; i < len(parsedA.prerelease) && i < len(parsedB.prerelease); i++ {
		left, right := parsedA.prerelease[i], parsedB.prerelease[i]
		if left == right {
			continue
		}
		leftNum, leftErr := strconv.ParseUint(left, 10, 64)
		rightNum, rightErr := strconv.ParseUint(right, 10, 64)
		switch {
		case leftErr == nil && rightErr == nil:
			if leftNum < rightNum {
				return -1, true
			}
			return 1, true
		case leftErr == nil: // 数字标识 < 字母标识
			return -1, true
		case rightErr == nil:
			return 1, true
		case left < right:
			return -1, true
		default:
			return 1, true
		}
	}
	switch {
	case len(parsedA.prerelease) < len(parsedB.prerelease):
		return -1, true
	case len(parsedA.prerelease) > len(parsedB.prerelease):
		return 1, true
	default:
		return 0, true
	}
}

type parsedVersion struct {
	core       [3]uint64
	prerelease []string
}

func parseVersion(value string) (parsedVersion, bool) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "v")
	value = strings.TrimPrefix(value, "V")
	if value == "" {
		return parsedVersion{}, false
	}
	if index := strings.Index(value, "+"); index >= 0 {
		value = value[:index] // 构建元数据不参与排序
	}
	var parsed parsedVersion
	core := value
	if index := strings.Index(value, "-"); index >= 0 {
		core = value[:index]
		prerelease := value[index+1:]
		if prerelease == "" {
			return parsedVersion{}, false
		}
		parsed.prerelease = strings.Split(prerelease, ".")
		for _, identifier := range parsed.prerelease {
			if identifier == "" {
				return parsedVersion{}, false
			}
		}
	}
	parts := strings.Split(core, ".")
	if len(parts) > 3 {
		return parsedVersion{}, false
	}
	for i, part := range parts {
		number, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return parsedVersion{}, false
		}
		parsed.core[i] = number
	}
	return parsed, true
}
