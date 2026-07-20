package store

import (
	"context"

	"emis-unified-go/internal/model"
)

const iframePrintModuleCode = "NOT_MENU_IFRAME_PRINT"

// IframePrintCapability is metadata only. The legacy module has no persisted
// print-document resource or server query contract, so this boundary returns
// an explicit unavailable result rather than fabricated data.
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
