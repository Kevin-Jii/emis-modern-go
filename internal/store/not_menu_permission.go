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

// NotMenuPermissionModuleAvailability returns metadata that is safe to expose
// to any authenticated user. It does not make a project authorization claim.
func NotMenuPermissionModuleAvailability() model.NotMenuPermissionAvailability {
	return unavailableNotMenuPermission(0, "module", false)
}

// NotMenuPermissionProjectAvailability describes the same unavailable module
// after the HTTP layer has verified access to the path's project ID. Project
// access permits capability inspection only; no business action is authorized.
func NotMenuPermissionProjectAvailability(projectID int64) model.NotMenuPermissionAvailability {
	return unavailableNotMenuPermission(projectID, "project", true)
}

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
