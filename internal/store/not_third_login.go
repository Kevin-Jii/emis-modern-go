// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：not_third_login.go
// 功能说明：负责第三方登录相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"encoding/json"
	"errors"

	"emis-unified-go/internal/model"
)

const (
	NotThirdLoginModuleCode   = "NOT_THIRD_LOGIN"
	NotThirdLoginSourcePrefix = "not-third-login"
	NotThirdLoginTableName    = "emis_not_third_login"
	NotThirdLoginLegacyRoute  = "/thirdLogin"

	notThirdLoginContractErrorCode = "NOT_THIRD_LOGIN_CONTRACT_NOT_IMPLEMENTED"
	notThirdLoginUnavailableReason = "缺少可验证的外部身份适配器和项目级目标白名单；旧版客户端工号、系统编号、院区编号、CanShuZ、密码接口和动态菜单跳转不能作为可信服务端契约"
)

var (
	ErrNotThirdLoginAuditUnavailable = errors.New("not-third-login audit storage unavailable")
	notThirdLoginMissingContracts    = [...]string{
		"verified_external_identity_adapter",
		"project_scoped_target_allowlist",
	}
)

// NotThirdLoginAvailability 执行第三方登录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) NotThirdLoginAvailability(_ context.Context, projectID int64) (model.NotThirdLoginContractStatus, error) {
	return UnavailableNotThirdLoginContract(projectID), nil
}

// UnavailableNotThirdLoginContract 执行不可用状态第三方登录契约，并保持调用方约定的输入、输出和错误边界。
func UnavailableNotThirdLoginContract(projectID int64) model.NotThirdLoginContractStatus {
	missing := make([]string, len(notThirdLoginMissingContracts))
	copy(missing, notThirdLoginMissingContracts[:])
	return model.NotThirdLoginContractStatus{
		ProjectID:                         projectID,
		ModuleCode:                        NotThirdLoginModuleCode,
		SourcePrefix:                      NotThirdLoginSourcePrefix,
		TableName:                         NotThirdLoginTableName,
		LegacyRoute:                       NotThirdLoginLegacyRoute,
		Status:                            "UNAVAILABLE",
		ErrorCode:                         notThirdLoginContractErrorCode,
		IdentitySource:                    "authenticated_session",
		TargetSource:                      "server_allowlist",
		ExternalIdentityAdapterConfigured: false,
		TargetAllowlistConfigured:         false,
		EntryReturned:                     false,
		MissingContracts:                  missing,
		Reason:                            notThirdLoginUnavailableReason,
	}
}

// WriteNotThirdLoginAudit 写入第三方登录审计，并保持调用方约定的输入、输出和错误边界。
func (s *Store) WriteNotThirdLoginAudit(ctx context.Context, user model.User, event model.NotThirdLoginAuditEvent, method, path, ip string) error {
	if err := event.Validate(); err != nil {
		return err
	}
	if s == nil || s.db == nil {
		return ErrNotThirdLoginAuditUnavailable
	}
	detail, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, NotThirdLoginModuleCode, event.Outcome, method, path, ip, detail)
	return err
}
