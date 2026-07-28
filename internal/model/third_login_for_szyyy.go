// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：third_login_for_szyyy.go
// 功能说明：定义第三方登录相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

// ThirdLoginForSzyyyEntry 定义第三方登录条目使用的数据结构。
type ThirdLoginForSzyyyEntry struct{}

// ThirdLoginForSzyyyAvailability 定义第三方登录使用的数据结构。
type ThirdLoginForSzyyyAvailability struct {
	ProjectID                         int64    `json:"projectId"`
	ModuleCode                        string   `json:"moduleCode"`
	SourcePrefix                      string   `json:"sourcePrefix"`
	LegacyRoute                       string   `json:"legacyRoute"`
	Status                            string   `json:"status"`
	ErrorCode                         string   `json:"errorCode"`
	Reason                            string   `json:"reason"`
	IdentitySource                    string   `json:"identitySource"`
	ClientIdentityAccepted            bool     `json:"clientIdentityAccepted"`
	ExternalIdentityAdapterConfigured bool     `json:"externalIdentityAdapterConfigured"`
	AllowedHospitalCodes              []string `json:"allowedHospitalCodes"`
	AllowedTargets                    []string `json:"allowedTargets"`
	MissingContracts                  []string `json:"missingContracts"`
}
