package store

import (
	"context"

	"emis-unified-go/internal/model"
)

const (
	NotMenuIframeModuleCode   = "NOT_MENU_IFRAME"
	NotMenuIframeSourcePrefix = "not-menu-iframe"
	NotMenuIframeTableName    = "emis_not_menu_iframe"
)

// NotMenuIframeAvailability deliberately returns a migration boundary rather
// than reading an invented target-url column. Legacy EMIS only stores the
// iframe target as part of a dynamic menu component string; that is not a
// stable backend data contract and must be mapped explicitly before serving.
func (s *Store) NotMenuIframeAvailability(_ context.Context, projectID int64) (model.NotMenuIframeAvailability, error) {
	return model.NotMenuIframeAvailability{
		ProjectID:    projectID,
		ModuleCode:   NotMenuIframeModuleCode,
		SourcePrefix: NotMenuIframeSourcePrefix,
		TableName:    NotMenuIframeTableName,
		Status:       "UNAVAILABLE",
		Reason:       "旧版 iframe 目标地址只存在动态菜单 componentPath，当前没有可验证的后端资源契约",
	}, nil
}
