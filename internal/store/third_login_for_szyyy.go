package store

import (
	"context"

	"emis-unified-go/internal/model"
)

const (
	ThirdLoginForSzyyyModuleCode   = "THIRD_LOGIN_FOR_SZYYY"
	ThirdLoginForSzyyySourcePrefix = "third-login-for-szyyy"
	ThirdLoginForSzyyyTableName    = "emis_third_login_for_szyyy"
	ThirdLoginForSzyyyLegacyRoute  = "/thirdLoginForSyzyy"
)

// ThirdLoginForSzyyyAvailability keeps the old login page visible to
// operators without inventing an upstream token, password or redirect URL.
func (s *Store) ThirdLoginForSzyyyAvailability(_ context.Context, projectID int64) (model.ThirdLoginForSzyyyAvailability, error) {
	return model.ThirdLoginForSzyyyAvailability{
		ProjectID:    projectID,
		ModuleCode:   ThirdLoginForSzyyyModuleCode,
		SourcePrefix: ThirdLoginForSzyyySourcePrefix,
		TableName:    ThirdLoginForSzyyyTableName,
		LegacyRoute:  ThirdLoginForSzyyyLegacyRoute,
		Status:       "unavailable",
		ErrorCode:    "MODULE_UNAVAILABLE",
		Reason:       "旧版仅暴露密码登录和固定客户端凭据，现有服务没有可验证的第三方 SSO、令牌签发或目标业务路由契约",
	}, nil
}
