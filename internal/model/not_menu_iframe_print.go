// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：not_menu_iframe_print.go
// 功能说明：定义非菜单内嵌页面打印相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import "encoding/json"

var notMenuIframePrintMissingContracts = [...]string{
	"trusted_server_print_data_source",
	"versioned_server_print_template_contract",
	"trusted_server_print_execution_adapter",
}

// MarshalJSON 执行JSON，并保持调用方约定的输入、输出和错误边界。
func (capability IframePrintCapability) MarshalJSON() ([]byte, error) {
	type capabilityJSON struct {
		ModuleCode         string   `json:"moduleCode"`
		SourcePrefix       string   `json:"sourcePrefix"`
		TableName          string   `json:"tableName"`
		Status             string   `json:"status"`
		PayloadSource      string   `json:"payloadSource"`
		ServerDataContract bool     `json:"serverDataContract"`
		Message            string   `json:"message"`
		MissingContracts   []string `json:"missingContracts"`
		AcceptsRemoteURL   bool     `json:"acceptsRemoteUrl"`
		AcceptsHTML        bool     `json:"acceptsHtml"`
		PersistsHTML       bool     `json:"persistsHtml"`
	}

	return json.Marshal(capabilityJSON{
		ModuleCode:         capability.ModuleCode,
		SourcePrefix:       capability.SourcePrefix,
		TableName:          capability.TableName,
		Status:             capability.Status,
		PayloadSource:      capability.PayloadSource,
		ServerDataContract: capability.ServerDataContract,
		Message:            capability.Message,
		MissingContracts:   append([]string(nil), notMenuIframePrintMissingContracts[:]...),
	})
}
