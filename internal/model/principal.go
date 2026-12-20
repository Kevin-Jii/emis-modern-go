package model

import "emis-unified-go/internal/identity"

// PrincipalFromUser 在平台边界把 model.User 转为认证契约 Principal。
func PrincipalFromUser(user User) identity.Principal {
	return identity.Principal{
		ID: user.ID, Username: user.Username, EmployeeNo: user.EmployeeNo,
		RealName: user.RealName, DeptID: user.DeptID, DeptName: user.DeptName,
		CampusIDs: user.CampusIDs, DefaultCampusID: user.DefaultCampusID,
		Roles: user.Roles, Permissions: user.Permissions,
		ProjectRoles: user.ProjectRoles, ProjectPermissions: user.ProjectPermissions,
		ProjectAdmins: user.ProjectAdmins, ProjectMenuGrants: user.ProjectMenuGrants,
		ProjectRoleIDs: user.ProjectRoleIDs, ProjectDataScopes: dataScopesToIdentity(user.ProjectDataScopes),
		ProjectRoleGrants: roleGrantsToIdentity(user.ProjectRoleGrants),
	}
}

// UserFromPrincipal 在业务边界把 Principal 转回 model.User（仅授权字段）。
func UserFromPrincipal(p identity.Principal) User {
	return User{
		ID: p.ID, Username: p.Username, EmployeeNo: p.EmployeeNo,
		RealName: p.RealName, DeptID: p.DeptID, DeptName: p.DeptName,
		CampusIDs: p.CampusIDs, DefaultCampusID: p.DefaultCampusID,
		Roles: p.Roles, Permissions: p.Permissions,
		ProjectRoles: p.ProjectRoles, ProjectPermissions: p.ProjectPermissions,
		ProjectAdmins: p.ProjectAdmins, ProjectMenuGrants: p.ProjectMenuGrants,
		ProjectRoleIDs: p.ProjectRoleIDs, ProjectDataScopes: dataScopesFromIdentity(p.ProjectDataScopes),
		ProjectRoleGrants: roleGrantsFromIdentity(p.ProjectRoleGrants),
	}
}

func dataScopesToIdentity(in map[int64][]DataScopeGrant) map[int64][]identity.DataScopeGrant {
	if in == nil {
		return nil
	}
	out := make(map[int64][]identity.DataScopeGrant, len(in))
	for k, grants := range in {
		converted := make([]identity.DataScopeGrant, len(grants))
		for i, g := range grants {
			converted[i] = identity.DataScopeGrant(g)
		}
		out[k] = converted
	}
	return out
}

func dataScopesFromIdentity(in map[int64][]identity.DataScopeGrant) map[int64][]DataScopeGrant {
	if in == nil {
		return nil
	}
	out := make(map[int64][]DataScopeGrant, len(in))
	for k, grants := range in {
		converted := make([]DataScopeGrant, len(grants))
		for i, g := range grants {
			converted[i] = DataScopeGrant(g)
		}
		out[k] = converted
	}
	return out
}

func roleGrantsToIdentity(in map[int64][]ProjectRoleGrant) map[int64][]identity.RoleGrant {
	if in == nil {
		return nil
	}
	out := make(map[int64][]identity.RoleGrant, len(in))
	for k, grants := range in {
		converted := make([]identity.RoleGrant, len(grants))
		for i, g := range grants {
			converted[i] = identity.RoleGrant(g)
		}
		out[k] = converted
	}
	return out
}

func roleGrantsFromIdentity(in map[int64][]identity.RoleGrant) map[int64][]ProjectRoleGrant {
	if in == nil {
		return nil
	}
	out := make(map[int64][]ProjectRoleGrant, len(in))
	for k, grants := range in {
		converted := make([]ProjectRoleGrant, len(grants))
		for i, g := range grants {
			converted[i] = ProjectRoleGrant(g)
		}
		out[k] = converted
	}
	return out
}
