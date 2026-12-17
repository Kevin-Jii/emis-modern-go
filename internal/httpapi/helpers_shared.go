package httpapi

import (
	"emis-unified-go/internal/apihelper"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"strings"
)

var registrationModules = map[string]string{
	model.RegistrationVaccination: "DOG_VACCINATION",
	model.RegistrationDogInjury:   "DOG_INJURY",
	model.RegistrationGeneral:     "GENERAL_REGISTRATION",
	model.RegistrationFever:       "FEVER_REGISTRATION",
	model.RegistrationInfectious:  "INFECTIOUS_REGISTRATION",
}

// 以下两个应用中心权限判定与 internal/applicationapi 同名实现保持一致
// （域拆分过渡期各包一份）：application_settings_ui.go 与 ui.go 的
// 平台侧页面仍需判定项目应用设置入口可见性。

// platformCanConfigureProjectApplications 允许拥有平台项目维护权限的管理员完成新项目的应用中心初始化。
func platformCanConfigureProjectApplications(user model.User) bool {
	return strings.TrimSpace(user.Username) != "" && apihelper.ResourcePermissionAllowedForProject(user, "projects", "update", 0)
}

// userCanReadApplicationCenterConfiguration 判断用户是否能进入项目级应用设置。
func userCanReadApplicationCenterConfiguration(user model.User, projectID int64) bool {
	if platformCanConfigureProjectApplications(user) {
		return true
	}
	return apihelper.UserCanAccessProject(user, projectID) && authz.HasBusinessPermission(user, projectID, model.ApplicationCenterConfigModule, authz.PermQuery)
}
