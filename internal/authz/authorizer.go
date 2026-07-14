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

// Authorize builds a small request-scoped enforcer from the roles and permissions
// already loaded for the authenticated user. Persistence remains in MySQL while
// Casbin owns the policy evaluation semantics.
func Authorize(user appmodel.User, resource, action string) (bool, error) {
	return authorize(user, resource, action)
}

// AuthorizeForProject evaluates platform permissions plus the permissions that
// belong to one project. Project permissions are never combined with another
// project's permissions.
func AuthorizeForProject(user appmodel.User, projectID int64, resource, action string) (bool, error) {
	if projectID <= 0 {
		return Authorize(user, resource, action)
	}
	// Keep the legacy shape usable for callers/tests that have not populated
	// the project maps yet. Enriched users always have the maps initialized.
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

func Permission(resource, action string) string {
	return fmt.Sprintf("admin:%s:%s", resource, action)
}

func ScopedPermission(scope, resource, action string) string {
	return fmt.Sprintf("%s:%s:%s", scope, resource, action)
}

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
