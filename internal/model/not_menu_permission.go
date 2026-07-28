// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：not_menu_permission.go
// 功能说明：定义非菜单权限相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

// NotMenuPermissionAvailability 定义相关菜单权限使用的数据结构。
type NotMenuPermissionAvailability struct {
	ProjectID                        int64    `json:"projectId,omitempty"`
	ModuleCode                       string   `json:"moduleCode"`
	SourcePrefix                     string   `json:"sourcePrefix"`
	TableName                        string   `json:"tableName"`
	LegacyRoute                      string   `json:"legacyRoute"`
	CapabilityScope                  string   `json:"capabilityScope"`
	Status                           string   `json:"status"`
	ErrorCode                        string   `json:"errorCode"`
	AuthenticationRequired           bool     `json:"authenticationRequired"`
	ProjectAccessRequired            bool     `json:"projectAccessRequired"`
	BusinessAuthorizationEstablished bool     `json:"businessAuthorizationEstablished"`
	RedirectSupported                bool     `json:"redirectSupported"`
	LegacyQueryContextTrusted        bool     `json:"legacyQueryContextTrusted"`
	LegacyClientBehavior             []string `json:"legacyClientBehavior"`
	MissingContracts                 []string `json:"missingContracts"`
	Message                          string   `json:"message"`
}
