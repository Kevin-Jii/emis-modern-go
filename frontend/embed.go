// Package frontend（前端资源）提供静态资源嵌入和统一文件系统访问能力。
//
// 文件名称：embed.go
// 功能说明：嵌入前端静态资源并向 HTTP 服务提供统一资源文件系统。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package frontend

import "embed"

// Assets 嵌入前端静态资源，使页面与接口可以由同一 Go 进程统一部署。
//
//go:embed static/*
var Assets embed.FS
