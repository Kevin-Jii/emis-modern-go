// Package docs（接口文档）提供 OpenAPI 文档嵌入和运行时读取能力。
//
// 文件名称：embed.go
// 功能说明：实现业务模块相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package docs

import _ "embed"

// OpenAPI 嵌入服务运行时对外提供的 OpenAPI 接口契约文档。
//
//go:embed openapi.yaml
var OpenAPI []byte
