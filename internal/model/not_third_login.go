// Package model（业务模块）提供的能力包括：业务数据模型、请求对象与响应对象定义。
//
// 文件名称：not_third_login.go
// 功能说明：定义第三方登录相关的领域模型、输入结构和输出结构。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"errors"
	"fmt"
)

const (
	NotThirdLoginOutcomeAuthenticationDenied = "authentication_denied"
	NotThirdLoginOutcomePermissionDenied     = "permission_denied"
	NotThirdLoginOutcomeValidationRejected   = "validation_rejected"
	NotThirdLoginOutcomeContractUnavailable  = "contract_unavailable"
	NotThirdLoginOutcomeRuntimeUnavailable   = "runtime_unavailable"
)

// NotThirdLoginContractStatus 定义相关第三方登录状态使用的数据结构。
type NotThirdLoginContractStatus struct {
	ProjectID                         int64    `json:"projectId"`
	ModuleCode                        string   `json:"moduleCode"`
	SourcePrefix                      string   `json:"sourcePrefix"`
	TableName                         string   `json:"tableName"`
	LegacyRoute                       string   `json:"legacyRoute"`
	Status                            string   `json:"status"`
	ErrorCode                         string   `json:"errorCode"`
	IdentitySource                    string   `json:"identitySource"`
	TargetSource                      string   `json:"targetSource"`
	ExternalIdentityAdapterConfigured bool     `json:"externalIdentityAdapterConfigured"`
	TargetAllowlistConfigured         bool     `json:"targetAllowlistConfigured"`
	EntryReturned                     bool     `json:"entryReturned"`
	MissingContracts                  []string `json:"missingContracts"`
	Reason                            string   `json:"reason"`
}

// ValidateNotThirdLoginClientFields 校验第三方登录字段，并保持调用方约定的输入、输出和错误边界。
func ValidateNotThirdLoginClientFields(fields []string) error {
	if len(fields) == 0 {
		return nil
	}
	return errors.New("请求不得包含客户端身份、凭据、患者或跳转目标")
}

// NotThirdLoginAuditEvent 定义相关第三方登录审计事件使用的数据结构。
type NotThirdLoginAuditEvent struct {
	ProjectID              int64  `json:"projectId"`
	Outcome                string `json:"outcome"`
	IdentitySource         string `json:"identitySource"`
	ClientIdentityAccepted bool   `json:"clientIdentityAccepted"`
	TargetReturned         bool   `json:"targetReturned"`
}

// Validate 校验非第三方登录审计事件的项目、结果枚举及证据字段组合是否合法。
func (event NotThirdLoginAuditEvent) Validate() error {
	if event.ProjectID <= 0 {
		return errors.New("project is required")
	}
	switch event.Outcome {
	case NotThirdLoginOutcomeAuthenticationDenied,
		NotThirdLoginOutcomePermissionDenied,
		NotThirdLoginOutcomeValidationRejected,
		NotThirdLoginOutcomeContractUnavailable,
		NotThirdLoginOutcomeRuntimeUnavailable:
	default:
		return fmt.Errorf("unsupported not-third-login audit outcome %q", event.Outcome)
	}
	if event.IdentitySource != "authenticated_session" && event.IdentitySource != "none" {
		return errors.New("invalid identity source")
	}
	if event.ClientIdentityAccepted || event.TargetReturned {
		return errors.New("blocked not-third-login audit cannot accept client identity or return a target")
	}
	return nil
}
