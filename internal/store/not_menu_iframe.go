package store

import (
	"context"

	"emis-unified-go/internal/model"
)

const (
	NotMenuIframeModuleCode   = "NOT_MENU_IFRAME"
	NotMenuIframeSourcePrefix = "not-menu-iframe"
	NotMenuIframeTableName    = "emis_not_menu_iframe"

	notMenuIframeUnavailableReason = "缺少可验证契约：项目级持久化目标来源、目标与项目菜单的归属绑定、允许的 URL 协议和目标域名；旧版 componentPath 的 [?] 后缀只是客户端拆分约定"
)

var notMenuIframeMissingContracts = [...]string{
	"project_scoped_persisted_target",
	"verified_project_menu_ownership",
	"allowed_url_schemes",
	"allowed_target_hosts",
}

// NotMenuIframeAvailability deliberately returns a migration boundary rather
// than reading an invented target-url column. Legacy EMIS only stores the
// iframe target as part of a dynamic menu component string; that is not a
// stable backend data contract and must be mapped explicitly before serving.
func (s *Store) NotMenuIframeAvailability(_ context.Context, projectID int64) (model.NotMenuIframeContractStatus, error) {
	return UnavailableNotMenuIframeContract(projectID), nil
}

// UnavailableNotMenuIframeContract returns a fresh immutable-by-caller
// capability payload. The catalog table name is metadata, not evidence that a
// target URL table or a safe target configuration exists.
func UnavailableNotMenuIframeContract(projectID int64) model.NotMenuIframeContractStatus {
	missingContracts := make([]string, len(notMenuIframeMissingContracts))
	copy(missingContracts, notMenuIframeMissingContracts[:])
	return model.NotMenuIframeContractStatus{
		NotMenuIframeAvailability: model.NotMenuIframeAvailability{
			ProjectID:    projectID,
			ModuleCode:   NotMenuIframeModuleCode,
			SourcePrefix: NotMenuIframeSourcePrefix,
			TableName:    NotMenuIframeTableName,
			Status:       "UNAVAILABLE",
			Reason:       notMenuIframeUnavailableReason,
		},
		TargetConfigured: false,
		MissingContracts: missingContracts,
	}
}
