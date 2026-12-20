package authz

import (
	"context"
	"testing"

	"emis-unified-go/internal/campusctx"
	appmodel "emis-unified-go/internal/model"
)

// TestHasCampusSummaryPermission 验证显式权限、通配、admin/平台
// 管理员兼容，以及项目管理员不自动获得跨院区汇总。
func TestHasCampusSummaryPermission(t *testing.T) {
	cases := []struct {
		name string
		user appmodel.User
		want bool
	}{
		{"explicit global", appmodel.User{Permissions: []string{CampusSummaryPermission}}, true},
		{"explicit platform", appmodel.User{ProjectPermissions: map[int64][]string{0: {CampusSummaryPermission}}}, true},
		{"explicit project", appmodel.User{ProjectPermissions: map[int64][]string{101: {CampusSummaryPermission}}}, true},
		{"other project only", appmodel.User{ProjectPermissions: map[int64][]string{102: {CampusSummaryPermission}}}, false},
		{"wildcard action", appmodel.User{Permissions: []string{"campus:summary:*"}}, true},
		{"wildcard resource", appmodel.User{Permissions: []string{"campus:*:read"}}, true},
		{"wildcard all", appmodel.User{Permissions: []string{"*:*:*"}}, true},
		{"admin role", appmodel.User{Roles: []string{"admin"}}, true},
		{"platform admin", appmodel.User{ProjectAdmins: map[int64]bool{0: true}}, true},
		{"project admin only", appmodel.User{ProjectAdmins: map[int64]bool{101: true}}, false},
		{"unrelated permission", appmodel.User{Permissions: []string{"campus:summary:write", "system:campuses:read"}}, false},
		{"none", appmodel.User{}, false},
	}
	for _, tc := range cases {
		if got := HasCampusSummaryPermission(tc.user, 101); got != tc.want {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestCampusFilter 验证汇总放行三条件：有权限 + 显式声明才不收窄；
// 无上下文/不限不收窄；其余按当前院区过滤。
func TestCampusFilter(t *testing.T) {
	summaryUser := appmodel.User{Permissions: []string{CampusSummaryPermission}}
	plainUser := appmodel.User{}
	withScope := func(scope campusctx.Scope) context.Context {
		return campusctx.WithScope(context.Background(), scope)
	}

	if id, narrowing := CampusFilter(context.Background(), summaryUser, 101); id != 0 || narrowing {
		t.Fatalf("no context=%d,%v want 0,false（旧行为不收窄）", id, narrowing)
	}
	if id, narrowing := CampusFilter(withScope(campusctx.Scope{}), summaryUser, 101); id != 0 || narrowing {
		t.Fatalf("unlimited=%d,%v want 0,false", id, narrowing)
	}
	if id, narrowing := CampusFilter(withScope(campusctx.Scope{CampusID: 2, Declared: true}), summaryUser, 101); id != 2 || !narrowing {
		t.Fatalf("no summary declaration=%d,%v want 2,true", id, narrowing)
	}
	if id, narrowing := CampusFilter(withScope(campusctx.Scope{CampusID: 2, Declared: true, SummaryRequested: true}), summaryUser, 101); id != 0 || narrowing {
		t.Fatalf("summary with permission=%d,%v want 0,false", id, narrowing)
	}
	if id, narrowing := CampusFilter(withScope(campusctx.Scope{CampusID: 2, Declared: true, SummaryRequested: true}), plainUser, 101); id != 2 || !narrowing {
		t.Fatalf("summary without permission=%d,%v want 2,true（不放宽）", id, narrowing)
	}
	admin := appmodel.User{ProjectAdmins: map[int64]bool{0: true}}
	if got := EffectiveCampusID(withScope(campusctx.Scope{CampusID: 2, SummaryRequested: true}), admin, 101); got != 0 {
		t.Fatalf("platform admin summary EffectiveCampusID=%d, want 0", got)
	}
	if got := EffectiveCampusID(withScope(campusctx.Scope{CampusID: 2}), admin, 101); got != 2 {
		t.Fatalf("platform admin without declaration EffectiveCampusID=%d, want 2", got)
	}
}
