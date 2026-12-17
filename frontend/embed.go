// Package frontend（前端资源）提供静态资源嵌入和统一文件系统访问能力。
//
// 文件名称：embed.go
// 功能说明：嵌入前端静态资源并向 HTTP 服务提供统一资源文件系统。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package frontend

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

// Assets 嵌入前端静态资源，使页面与接口可以由同一 Go 进程统一部署。
//
//go:embed static/*
var Assets embed.FS

// staticETags 启动时预计算每个静态文件的内容哈希，避免每次请求重复读文件算 ETag。
var staticETags = sync.OnceValue(func() map[string]string {
	etags := make(map[string]string)
	_ = fs.WalkDir(Assets, "static", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, readErr := Assets.ReadFile(name)
		if readErr != nil {
			return nil
		}
		sum := sha256.Sum256(content)
		etags[name] = `"` + hex.EncodeToString(sum[:8]) + `"`
		return nil
	})
	return etags
})

// staticGzip 启动时预压缩文本类静态资源：JS/CSS 原样传输是页面切换慢的主因
// （lucide/shoelace/app.css 合计近 1MB），gzip 后通常只剩 1/4~1/3。
// 图片已是压缩格式不重复压缩；小文件压缩收益低也跳过。
var staticGzip = sync.OnceValue(func() map[string][]byte {
	compressed := make(map[string][]byte)
	_ = fs.WalkDir(Assets, "static", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !gzipCompressible(name) {
			return err
		}
		content, readErr := Assets.ReadFile(name)
		if readErr != nil || len(content) < 1024 {
			return nil
		}
		var buffer bytes.Buffer
		writer, _ := gzip.NewWriterLevel(&buffer, gzip.BestCompression)
		if _, writeErr := writer.Write(content); writeErr != nil {
			return nil
		}
		if closeErr := writer.Close(); closeErr != nil {
			return nil
		}
		if buffer.Len() < len(content) {
			compressed[name] = buffer.Bytes()
		}
		return nil
	})
	return compressed
})

func gzipCompressible(name string) bool {
	switch path.Ext(name) {
	case ".js", ".css", ".html", ".svg", ".json", ".txt", ".xml":
		return true
	default:
		return false
	}
}

// acceptsGzip 解析 Accept-Encoding，尊重 q=0 显式拒绝。
func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "gzip" || strings.HasPrefix(part, "gzip;") {
			return !strings.Contains(part, "q=0")
		}
	}
	return false
}

// staticCacheControl 按文件类型分级缓存：第三方库与图片变更极少给一周，
// 自有 JS/CSS 无指纹文件名只给 5 分钟并允许后台再验证，避免部署后长时间跑旧代码。
func staticCacheControl(name string) string {
	switch {
	case strings.HasSuffix(name, ".min.js"), strings.HasSuffix(name, "shoelace.js"),
		strings.HasSuffix(name, "shoelace.css"), strings.HasSuffix(name, ".png"),
		strings.HasSuffix(name, ".ico"), strings.HasSuffix(name, ".svg"),
		strings.HasSuffix(name, ".woff"), strings.HasSuffix(name, ".woff2"):
		return "public, max-age=604800"
	default:
		return "public, max-age=300, stale-while-revalidate=86400"
	}
}

// StaticHandler 提供 /static/ 静态资源服务，带 ETag 条件请求支持：
// 缓存过期后浏览器带 If-None-Match 再验证，未变更只回 304 不传文件体，页面切换不再重复下载 JS/CSS。
func StaticHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		name := path.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if !strings.HasPrefix(name, "static/") {
			http.NotFound(w, r)
			return
		}
		content, err := Assets.ReadFile(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		etag := staticETags()[name]
		w.Header().Set("Cache-Control", staticCacheControl(name))
		if etag != "" {
			w.Header().Set("ETag", etag)
			if match := r.Header.Get("If-None-Match"); match == etag || match == "*" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		if contentType := mime.TypeByExtension(path.Ext(name)); contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		if compressed, ok := staticGzip()[name]; ok {
			w.Header().Add("Vary", "Accept-Encoding")
			if acceptsGzip(r.Header.Get("Accept-Encoding")) {
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Set("Content-Length", strconv.Itoa(len(compressed)))
				if r.Method == http.MethodHead {
					return
				}
				_, _ = w.Write(compressed)
				return
			}
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(content)
	})
}
