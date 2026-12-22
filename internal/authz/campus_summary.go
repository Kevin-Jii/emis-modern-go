package authz

import (
	"context"
	"slices"
	"strings"

	"emis-unified-go/internal/campusctx"
	appmodel "emis-unified-go/internal/model"
)

// CampusSummaryPermission 是跨院区汇总的显式权限码（三期）：
// 持有者显式声明 summary/allCampus 时查询不按当前院区收窄，
// 按院区分组聚合；未声明仍只看当前院区。
const CampusSummaryPermission = "campus:summary:read"

// HasCampusSummaryPermission 判断用户是否有跨院区汇总权限：
// 显式 campus:summary:read（含 campus:summary:*、campus:*:read、
// campus:*:*、*:*:* 通配，查平台级、目标项目与全局权限集合），
// 或 admin 角色 / 平台管理员（ProjectAdmins[0]，与
// apihelper.IsSuperAdmin 同口径）兼容放行。项目管理员本身不自动
// 获得跨院区汇总，需显式授 campus:summary:read。
// IsSuperAdmin 超级管理员判断（全量旁路口径）：平台管理员标记或
// admin 角色。超级管理员允许查看任何模块，菜单/权限/院区收窄
// 均不对其过滤（项目管理员不适用，仍按授权与院区限定）。
func IsSuperAdmin(user appmodel.User) bool {
	return user.ProjectAdmins[0] || slices.Contains(user.Roles, "admin") ||
		slices.Contains(user.ProjectRoles[0], "admin")
}

func HasCampusSummaryPermission(user appmodel.User, projectID int64) bool {
	if IsSuperAdmin(user) {
		return true
	}
	permissions := make([]string, 0, len(user.Permissions)+len(user.ProjectPermissions[0])+len(user.ProjectPermissions[projectID]))
	permissions = append(permissions, user.Permissions...)
	permissions = append(permissions, user.ProjectPermissions[0]...)
	if projectID > 0 {
		permissions = append(permissions, user.ProjectPermissions[projectID]...)
	}
	for _, permission := range permissions {
		if campusSummaryPermissionMatches(permission) {
			return true
		}
	}
	return false
}

func campusSummaryPermissionMatches(permission string) bool {
	parts := strings.Split(strings.TrimSpace(permission), ":")
	if len(parts) != 3 {
		return false
	}
	return (parts[0] == "campus" || parts[0] == "*") &&
		(parts[1] == "summary" || parts[1] == "*") &&
		(parts[2] == "read" || parts[2] == "*")
}

// CampusFilter 计算业务查询的院区过滤（三期 store 入口）：
//   - 无院区上下文（未走认证入口注入）或当前院区为 0（不限）：
//     返回 (0, false) 不收窄，保持旧行为；
//   - 有汇总权限且请求显式声明 summary/allCampus：不收窄；
//   - 其余按当前院区过滤，返回 (campusID, true)。
//
// 汇总声明但无汇总权限时仍按当前院区过滤（不报错、不放宽）。
func CampusFilter(ctx context.Context, user appmodel.User, projectID int64) (campusID int64, narrowing bool) {
	scope, ok := campusctx.FromContext(ctx)
	if !ok || scope.CampusID <= 0 {
		return 0, false
	}
	if scope.SummaryAuthorized || (scope.SummaryRequested && HasCampusSummaryPermission(user, projectID)) {
		return 0, false
	}
	return scope.CampusID, true
}

// EffectiveCampusID 是 CampusFilter 的单值形态：不收窄时为 0，
// 供 store 以「?=0 OR campus_id=?」形态拼过滤条件。
func EffectiveCampusID(ctx context.Context, user appmodel.User, projectID int64) int64 {
	campusID, _ := CampusFilter(ctx, user, projectID)
	return campusID
}
