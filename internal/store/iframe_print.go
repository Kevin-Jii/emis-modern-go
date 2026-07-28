// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：iframe_print.go
// 功能说明：负责内嵌页面打印相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"

	"emis-unified-go/internal/model"
)

const iframePrintModuleCode = "NOT_MENU_IFRAME_PRINT"

// IframePrintCapability 执行内嵌页面打印能力状态，并保持调用方约定的输入、输出和错误边界。
func (s *Store) IframePrintCapability(_ context.Context, projectID int64) model.IframePrintCapability {
	return model.IframePrintCapability{
		ModuleCode:         iframePrintModuleCode,
		SourcePrefix:       "not-menu-iframe-print",
		TableName:          "emis_not_menu_iframe_print",
		Status:             "MODULE_UNAVAILABLE",
		PayloadSource:      "parent_window_dom",
		ServerDataContract: false,
		Message:            "旧版仅支持父页面注入 DOM 后的浏览器打印，服务端打印数据契约尚未验证",
	}
}
