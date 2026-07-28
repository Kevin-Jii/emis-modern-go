// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：not_menu_iframe.go
// 功能说明：负责非菜单内嵌页面相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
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

// NotMenuIframeAvailability 执行非菜单内嵌页面，并保持调用方约定的输入、输出和错误边界。
func (s *Store) NotMenuIframeAvailability(_ context.Context, projectID int64) (model.NotMenuIframeContractStatus, error) {
	return UnavailableNotMenuIframeContract(projectID), nil
}

// UnavailableNotMenuIframeContract 执行不可用状态非菜单内嵌页面契约，并保持调用方约定的输入、输出和错误边界。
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
