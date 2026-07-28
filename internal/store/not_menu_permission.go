// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：not_menu_permission.go
// 功能说明：负责非菜单权限相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import "emis-unified-go/internal/model"

const (
	NotMenuPermissionModuleCode   = "not_menu_permission"
	NotMenuPermissionSourcePrefix = "not-menu-permission"
	NotMenuPermissionTableName    = "emis_not_menu_permission"
	NotMenuPermissionLegacyRoute  = "/permission"
)

const notMenuPermissionUnavailableMessage = "旧版权限中转页只有客户端状态初始化、动态菜单加载和前端跳转，没有可验证的后端业务动作"

var notMenuPermissionLegacyClientBehavior = [...]string{
	"copy_query_values_to_client_state",
	"load_current_user_roles",
	"load_signature_option",
	"load_dynamic_routes",
	"redirect_to_client_root",
}

var notMenuPermissionMissingContracts = [...]string{
	"trusted_legacy_identity_handoff",
	"server_owned_dynamic_menu_mapping",
	"authorized_redirect_target",
	"server_business_action",
}

// NotMenuPermissionModuleAvailability 执行非菜单权限模块，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func NotMenuPermissionModuleAvailability() model.NotMenuPermissionAvailability {
	return unavailableNotMenuPermission(0, "module", false)
}

// NotMenuPermissionProjectAvailability 执行非菜单权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func NotMenuPermissionProjectAvailability(projectID int64) model.NotMenuPermissionAvailability {
	return unavailableNotMenuPermission(projectID, "project", true)
}

// unavailableNotMenuPermission 执行不可用状态非菜单权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func unavailableNotMenuPermission(projectID int64, scope string, projectAccessRequired bool) model.NotMenuPermissionAvailability {
	legacyBehavior := make([]string, len(notMenuPermissionLegacyClientBehavior))
	copy(legacyBehavior, notMenuPermissionLegacyClientBehavior[:])
	missingContracts := make([]string, len(notMenuPermissionMissingContracts))
	copy(missingContracts, notMenuPermissionMissingContracts[:])

	return model.NotMenuPermissionAvailability{
		ProjectID:                        projectID,
		ModuleCode:                       NotMenuPermissionModuleCode,
		SourcePrefix:                     NotMenuPermissionSourcePrefix,
		TableName:                        NotMenuPermissionTableName,
		LegacyRoute:                      NotMenuPermissionLegacyRoute,
		CapabilityScope:                  scope,
		Status:                           "unavailable",
		ErrorCode:                        "MODULE_UNAVAILABLE",
		AuthenticationRequired:           true,
		ProjectAccessRequired:            projectAccessRequired,
		BusinessAuthorizationEstablished: false,
		RedirectSupported:                false,
		LegacyQueryContextTrusted:        false,
		LegacyClientBehavior:             legacyBehavior,
		MissingContracts:                 missingContracts,
		Message:                          notMenuPermissionUnavailableMessage,
	}
}
