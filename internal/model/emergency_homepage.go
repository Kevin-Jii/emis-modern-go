// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：emergency_homepage.go
// 功能说明：定义急诊首页相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

const EmergencyHomepageModule = "emergency_homepage"

// EmergencyChartRow 定义急诊使用的数据结构。
type EmergencyChartRow struct {
	Name  string `json:"name,omitempty"`
	Code  string `json:"code,omitempty"`
	Count int64  `json:"jzsl"`
}

// EmergencyStatisticUnavailable 定义急诊不可用状态使用的数据结构。
type EmergencyStatisticUnavailable struct {
	Statistic         string   `json:"statistic"`
	RequiredContracts []string `json:"requiredContracts"`
	AvailableSources  []string `json:"availableSources"`
}
