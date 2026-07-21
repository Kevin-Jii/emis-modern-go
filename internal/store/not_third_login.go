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

// NotThirdLoginAvailability reports the verified migration boundary. The
// catalog table name is metadata and is not evidence of an allowlisted target.
func (s *Store) NotThirdLoginAvailability(_ context.Context, projectID int64) (model.NotThirdLoginContractStatus, error) {
	return UnavailableNotThirdLoginContract(projectID), nil
}

// UnavailableNotThirdLoginContract returns fresh evidence for each caller.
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

// WriteNotThirdLoginAudit persists only bounded security evidence. It never
// accepts legacy parameters, external assertions, credentials, or target URLs.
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
