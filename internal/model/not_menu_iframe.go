// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：not_menu_iframe.go
// 功能说明：定义非菜单内嵌页面相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

// NotMenuIframeContractStatus 定义相关菜单内嵌页面状态使用的数据结构。
type NotMenuIframeContractStatus struct {
	NotMenuIframeAvailability
	TargetConfigured bool     `json:"targetConfigured"`
	MissingContracts []string `json:"missingContracts"`
}
