package model

import (
	"slices"
	"testing"
)

// TestPrincipalRoleGrantsRoundTrip 验证二期逐角色授权明细（含角色院区
// 限定与数据范围院区限定）经 Principal 边界转换往返不丢失，
// introspection 透传后 session 过滤与数据范围校验仍可收窄。
func TestPrincipalRoleGrantsRoundTrip(t *testing.T) {
	user := User{
		ID: 9, CampusIDs: []int64{1, 2}, DefaultCampusID: 1,
		ProjectRoleGrants: map[int64][]ProjectRoleGrant{
			101: {
				{RoleID: 51, Key: "generic", MenuGrants: map[int64]uint64{10: 1}},
				{RoleID: 53, Key: "admin-b", IsAdmin: true, CampusIDs: []int64{2}, MenuGrants: map[int64]uint64{12: 7}},
			},
		},
		ProjectDataScopes: map[int64][]DataScopeGrant{
			101: {{Scope: "ALL", CampusIDs: []int64{2}}},
		},
	}
	roundTrip := UserFromPrincipal(PrincipalFromUser(user))
	grants := roundTrip.ProjectRoleGrants[101]
	if len(grants) != 2 || grants[1].Key != "admin-b" || !grants[1].IsAdmin ||
		!slices.Equal(grants[1].CampusIDs, []int64{2}) || grants[1].MenuGrants[12] != 7 {
		t.Fatalf("role grants round trip=%#v", grants)
	}
	if scopes := roundTrip.ProjectDataScopes[101]; len(scopes) != 1 || !slices.Equal(scopes[0].CampusIDs, []int64{2}) {
		t.Fatalf("data scopes round trip=%#v", scopes)
	}
	if PrincipalFromUser(User{}).ProjectRoleGrants != nil || UserFromPrincipal(PrincipalFromUser(User{})).ProjectRoleGrants != nil {
		t.Fatal("empty role grants must stay nil for legacy compatibility")
	}
}
