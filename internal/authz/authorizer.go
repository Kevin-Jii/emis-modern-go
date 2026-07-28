// Package authz（权限控制）提供的能力包括：项目级权限计算与数据访问边界控制能力。
//
// 文件名称：authorizer.go
// 功能说明：实现权限控制相关的核心逻辑与边界处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package authz

import (
	"fmt"
	"strings"

	"github.com/casbin/casbin/v2"
	casbinmodel "github.com/casbin/casbin/v2/model"

	appmodel "emis-unified-go/internal/model"
)

const rbacModel = `[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = (r.sub == "admin" || g(r.sub, "admin") || g(r.sub, p.sub)) && (p.obj == "*" || p.obj == r.obj || regexMatch(r.obj, p.obj)) && (p.act == "*" || regexMatch(r.act, p.act))`

// Authorize 使用用户已加载的全局角色和权限执行授权判断，不合并任何项目级授权数据。
func Authorize(user appmodel.User, resource, action string) (bool, error) {
	return authorize(user, resource, action)
}

// AuthorizeForProject 只合并平台级授权与指定项目授权；若调用方仍使用未分项目的旧用户结构，则回退到全局授权逻辑。
func AuthorizeForProject(user appmodel.User, projectID int64, resource, action string) (bool, error) {
	if projectID <= 0 {
		return Authorize(user, resource, action)
	}
	// 关键逻辑：保留旧版数据或调用契约，并严格维持项目隔离和用户数据权限。
	if len(user.ProjectRoles) == 0 && len(user.ProjectPermissions) == 0 {
		return Authorize(user, resource, action)
	}
	scoped := user
	scoped.Roles = append([]string{}, user.ProjectRoles[0]...)
	scoped.Roles = append(scoped.Roles, user.ProjectRoles[projectID]...)
	scoped.Permissions = append([]string{}, user.ProjectPermissions[0]...)
	scoped.Permissions = append(scoped.Permissions, user.ProjectPermissions[projectID]...)
	return authorize(scoped, resource, action)
}

// AuthorizeInAnyProject 先检查全局授权，再逐个检查用户实际拥有角色或权限的项目，任一项目允许即可返回。
func AuthorizeInAnyProject(user appmodel.User, resource, action string) (bool, error) {
	allowed, err := Authorize(user, resource, action)
	if err != nil || allowed {
		return allowed, err
	}
	projectIDs := make(map[int64]struct{}, len(user.ProjectRoles)+len(user.ProjectPermissions))
	for projectID := range user.ProjectRoles {
		projectIDs[projectID] = struct{}{}
	}
	for projectID := range user.ProjectPermissions {
		projectIDs[projectID] = struct{}{}
	}
	for projectID := range projectIDs {
		if projectID == 0 {
			continue
		}
		allowed, err = AuthorizeForProject(user, projectID, resource, action)
		if err != nil || allowed {
			return allowed, err
		}
	}
	return false, nil
}

// authorize 为单次判断构建请求级 Casbin 执行器，把角色关系和权限规则装载后统一计算资源与动作是否允许。
func authorize(user appmodel.User, resource, action string) (bool, error) {
	m, err := casbinmodel.NewModelFromString(rbacModel)
	if err != nil {
		return false, err
	}
	e, err := casbin.NewEnforcer(m)
	if err != nil {
		return false, err
	}
	for _, role := range user.Roles {
		if _, err := e.AddGroupingPolicy(user.Username, role); err != nil {
			return false, err
		}
	}
	for _, permission := range user.Permissions {
		obj, act := permissionRule(permission)
		if obj == "" {
			continue
		}
		if _, err := e.AddGroupingPolicy(user.Username, permission); err != nil {
			return false, err
		}
		if _, err := e.AddPolicy(permission, obj, act); err != nil {
			return false, err
		}
	}
	return e.Enforce(user.Username, resource, action)
}

// Permission 生成管理域标准权限字符串，格式固定为 admin:资源:动作。
func Permission(resource, action string) string {
	return fmt.Sprintf("admin:%s:%s", resource, action)
}

// ScopedPermission 按调用方指定的权限域生成标准三段式权限字符串。
func ScopedPermission(scope, resource, action string) string {
	return fmt.Sprintf("%s:%s:%s", scope, resource, action)
}

// permissionRule 把三段式权限解析为 Casbin 对象和动作规则，并将资源或动作通配符转换为匹配表达式。
func permissionRule(permission string) (string, string) {
	parts := strings.Split(permission, ":")
	if len(parts) != 3 || (parts[0] != "admin" && parts[0] != "system" && parts[0] != "project" && parts[0] != "*") {
		return "", ""
	}
	scope, resource, action := parts[0], parts[1], parts[2]
	if scope == "*" {
		return "*", "*"
	}
	if resource == "*" {
		return scope + ":.*", action
	}
	if action == "*" {
		return scope + ":" + resource, "*"
	}
	return scope + ":" + resource, action
}

// CanAccessRow 按项目管理员、本人、部门、部门树和自定义部门范围判断用户是否可访问指定数据行。
func CanAccessRow(user appmodel.User, projectID, departmentID, ownerUserID int64) bool {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	for _, grant := range user.ProjectDataScopes[projectID] {
		switch grant.Scope {
		case "ALL":
			return true
		case "SELF":
			if ownerUserID > 0 && ownerUserID == user.ID {
				return true
			}
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			for _, allowedDepartmentID := range grant.DepartmentIDs {
				if departmentID > 0 && departmentID == allowedDepartmentID {
					return true
				}
			}
		}
	}
	return false
}
