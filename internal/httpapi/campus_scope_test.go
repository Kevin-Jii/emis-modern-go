package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

func campusMenuIDs(menus []model.Menu) []int64 {
	ids := make([]int64, 0, len(menus))
	for _, menu := range menus {
		ids = append(ids, menu.ID)
	}
	return ids
}

// TestFilterMenusByCampus 验证菜单适用院区过滤：空集合全院可见、
// 专属菜单只在对应院区可见、父目录因下级可见而保留。
func TestFilterMenusByCampus(t *testing.T) {
	menus := []model.Menu{
		{ID: 1, ParentID: 0, Name: "急诊目录", MenuType: "M", CampusIDs: []int64{2}}, // 目录只标 B 院区
		{ID: 2, ParentID: 1, Name: "A院区登记", MenuType: "C", CampusIDs: []int64{1}},
		{ID: 3, ParentID: 1, Name: "B院区登记", MenuType: "C", CampusIDs: []int64{2}},
		{ID: 4, ParentID: 1, Name: "通用分诊", MenuType: "C"}, // 未打标签 = 全部适用
		{ID: 5, ParentID: 0, Name: "C院区目录", MenuType: "M", CampusIDs: []int64{3}},
		{ID: 6, ParentID: 5, Name: "C院区页面", MenuType: "C", CampusIDs: []int64{3}},
	}
	if got := campusMenuIDs(filterMenusByCampus(menus, 1)); !slices.Equal(got, []int64{1, 2, 4}) {
		t.Fatalf("campus 1 menus=%v, want [1 2 4]（父目录 1 因下级可见保留）", got)
	}
	if got := campusMenuIDs(filterMenusByCampus(menus, 2)); !slices.Equal(got, []int64{1, 3, 4}) {
		t.Fatalf("campus 2 menus=%v, want [1 3 4]", got)
	}
	if got := campusMenuIDs(filterMenusByCampus(menus, 3)); !slices.Equal(got, []int64{1, 4, 5, 6}) {
		t.Fatalf("campus 3 menus=%v, want [1 4 5 6]（通用菜单与祖先保留）", got)
	}
	if got := campusMenuIDs(filterMenusByCampus(menus, 0)); !slices.Equal(got, []int64{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("campus 0 menus=%v, want all", got)
	}
}

// TestResolveCurrentCampus 验证当前院区解析：未传用默认、无归属不收窄、
// 归属外院区 403 语义、非法值报错。
func TestResolveCurrentCampus(t *testing.T) {
	scoped := model.User{CampusIDs: []int64{1, 2}, DefaultCampusID: 2}
	unscoped := model.User{}
	noDefault := model.User{CampusIDs: []int64{3, 4}}
	cases := []struct {
		user      model.User
		requested string
		want      int64
		wantErr   error
	}{
		{scoped, "", 2, nil},
		{scoped, "1", 1, nil},
		{scoped, "3", 0, errCampusForbidden},
		{scoped, "abc", 0, errInvalidCampusID},
		{scoped, "0", 0, errInvalidCampusID},
		{scoped, "-1", 0, errInvalidCampusID},
		{unscoped, "", 0, nil},
		{unscoped, "9", 9, nil},
		{noDefault, "", 3, nil},
	}
	for _, tc := range cases {
		got, err := resolveCurrentCampus(tc.user, tc.requested)
		if tc.wantErr != nil {
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("resolve(%v,%q) err=%v, want %v", tc.user.CampusIDs, tc.requested, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("resolve(%v,%q)=%d,%v want %d", tc.user.CampusIDs, tc.requested, got, err, tc.want)
		}
	}
}

// TestBoundProjectsByCampus 验证 bound 项目按院区收窄：有归属只看归属院区、
// 带 campusId 只看该院区、无归属不收窄。
func TestBoundProjectsByCampus(t *testing.T) {
	projects := []model.Project{{ID: 10}, {ID: 11}, {ID: 12}}
	bindings := map[int64][]int64{10: {1}, 11: {2}, 12: {1, 2}}
	scoped := model.User{CampusIDs: []int64{1}, DefaultCampusID: 1}
	unscoped := model.User{}

	allowed, current, err := boundCampusScope(scoped, "")
	if err != nil || current != 1 {
		t.Fatalf("boundCampusScope scoped=%v,%d,%v", allowed, current, err)
	}
	if got := filterProjectsByCampuses(projects, bindings, allowed); len(got) != 2 || got[0].ID != 10 || got[1].ID != 12 {
		t.Fatalf("scoped bound projects=%v, want [10 12]", got)
	}

	allowed, current, err = boundCampusScope(model.User{CampusIDs: []int64{1, 2}, DefaultCampusID: 1}, "2")
	if err != nil || current != 2 {
		t.Fatalf("boundCampusScope campusId=2: %v,%d,%v", allowed, current, err)
	}
	if got := filterProjectsByCampuses(projects, bindings, allowed); len(got) != 2 || got[0].ID != 11 || got[1].ID != 12 {
		t.Fatalf("campus 2 bound projects=%v, want [11 12]", got)
	}

	allowed, current, err = boundCampusScope(unscoped, "")
	if err != nil || current != 0 || allowed != nil {
		t.Fatalf("boundCampusScope unscoped=%v,%d,%v", allowed, current, err)
	}
	if got := filterProjectsByCampuses(projects, bindings, allowed); len(got) != 3 {
		t.Fatalf("unscoped bound projects=%v, want all", got)
	}

	if _, _, err := boundCampusScope(scoped, "2"); !errors.Is(err, errCampusForbidden) {
		t.Fatalf("boundCampusScope foreign campus err=%v, want forbidden", err)
	}
	if !projectBoundToCampus(bindings, 12, 2) || projectBoundToCampus(bindings, 10, 2) || !projectBoundToCampus(bindings, 10, 0) {
		t.Fatal("projectBoundToCampus mismatch")
	}
}

// TestMenuCampusIDsPayloadPresence 验证菜单 payload 院区字段存在性语义：
// 未携带 nil（保持配置）、空数组为空集合（清空=全部适用）、数组/逗号串解析。
func TestMenuCampusIDsPayloadPresence(t *testing.T) {
	parse := func(body string) model.Menu {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/projects/1/menus", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		payload, err := parsePayload(request)
		if err != nil {
			t.Fatal(err)
		}
		return menuFromPayload(payload)
	}
	if menu := parse(`{"menuName":"登记"}`); menu.CampusIDs != nil {
		t.Fatalf("absent campusIds=%v, want nil", menu.CampusIDs)
	}
	if menu := parse(`{"menuName":"登记","campusIds":[]}`); menu.CampusIDs == nil || len(menu.CampusIDs) != 0 {
		t.Fatalf("empty campusIds=%v, want non-nil empty", menu.CampusIDs)
	}
	if menu := parse(`{"menuName":"登记","campusIds":[1,2,2]}`); !slices.Equal(menu.CampusIDs, []int64{1, 2}) {
		t.Fatalf("campusIds=%v, want [1 2]", menu.CampusIDs)
	}
	if menu := parse(`{"menuName":"登记","campusIds":"3,4"}`); !slices.Equal(menu.CampusIDs, []int64{3, 4}) {
		t.Fatalf("campusIds=%v, want [3 4]", menu.CampusIDs)
	}
}

// TestPublicUserCampusFields 验证 publicUser 带 campusIds/defaultCampusId，
// 无归属时 campusIds 输出空数组而非 null。
func TestPublicUserCampusFields(t *testing.T) {
	public := publicUser(model.User{ID: 7, CampusIDs: []int64{1, 2}, DefaultCampusID: 2})
	if ids, ok := public["campusIds"].([]int64); !ok || !slices.Equal(ids, []int64{1, 2}) {
		t.Fatalf("campusIds=%#v", public["campusIds"])
	}
	if public["defaultCampusId"] != int64(2) {
		t.Fatalf("defaultCampusId=%#v", public["defaultCampusId"])
	}
	public = publicUser(model.User{ID: 8})
	if ids, ok := public["campusIds"].([]int64); !ok || ids == nil || len(ids) != 0 {
		t.Fatalf("empty campusIds=%#v, want []", public["campusIds"])
	}
}

// campusScopedUser 构造二期 session 过滤测试用户：项目 101 有通用角色、
// A 院区角色、B 院区管理员角色，平台级有 B 院区角色。
func campusScopedUser() model.User {
	return model.User{
		ID: 9, CampusIDs: []int64{1, 2}, DefaultCampusID: 1,
		Roles:       []string{"platform-b"},
		Permissions: []string{"admin:configs:read"},
		ProjectRoles: map[int64][]string{
			0:   {"platform-b"},
			101: {"generic", "nurse-a", "admin-b"},
		},
		ProjectPermissions: map[int64][]string{
			0:   {"admin:configs:read"},
			101: {"project:*:*", "project:roles:*"},
		},
		ProjectAdmins: map[int64]bool{101: true},
		ProjectMenuGrants: map[int64]map[int64]uint64{
			101: {10: 1, 11: 3, 12: 7},
		},
		ProjectRoleIDs: map[int64][]int64{0: {50}, 101: {51, 52, 53}},
		ProjectDataScopes: map[int64][]model.DataScopeGrant{
			101: {{Scope: "ALL", CampusIDs: []int64{2}}},
		},
		ProjectRoleGrants: map[int64][]model.ProjectRoleGrant{
			0: {{RoleID: 50, Key: "platform-b", CampusIDs: []int64{2}, Permissions: []string{"admin:configs:read"}}},
			101: {
				{RoleID: 51, Key: "generic", MenuGrants: map[int64]uint64{10: 1}},
				{RoleID: 52, Key: "nurse-a", CampusIDs: []int64{1}, CanDelegate: true, MenuGrants: map[int64]uint64{11: 3}},
				{RoleID: 53, Key: "admin-b", CampusIDs: []int64{2}, IsAdmin: true, MenuGrants: map[int64]uint64{12: 7}},
			},
		},
	}
}

// TestScopedUserForCampus 验证 session 按当前院区过滤角色：只生效
// 本院区+通用角色，菜单授权/管理员/数据范围/权限随之收窄。
func TestScopedUserForCampus(t *testing.T) {
	user := campusScopedUser()
	scoped := scopedUserForCampus(user, 101, 1, "1")
	if !slices.Equal(scoped.ProjectRoles[101], []string{"generic", "nurse-a"}) {
		t.Fatalf("campus 1 roles=%v, want [generic nurse-a]", scoped.ProjectRoles[101])
	}
	if scoped.ProjectAdmins[101] {
		t.Fatal("campus 2 admin role must not apply in campus 1")
	}
	if len(scoped.ProjectMenuGrants[101]) != 2 || scoped.ProjectMenuGrants[101][10] != 1 || scoped.ProjectMenuGrants[101][11] != 3 {
		t.Fatalf("campus 1 menu grants=%v, want {10:1 11:3}", scoped.ProjectMenuGrants[101])
	}
	if len(scoped.ProjectDataScopes[101]) != 0 {
		t.Fatalf("campus 1 data scopes=%v, want empty (admin ALL was campus 2)", scoped.ProjectDataScopes[101])
	}
	if slices.Contains(scoped.ProjectPermissions[101], "project:*:*") || !slices.Contains(scoped.ProjectPermissions[101], "project:roles:*") {
		t.Fatalf("campus 1 permissions=%v", scoped.ProjectPermissions[101])
	}
	if len(scoped.Roles) != 0 || len(scoped.Permissions) != 0 {
		t.Fatalf("platform campus 2 role must not apply in campus 1: roles=%v permissions=%v", scoped.Roles, scoped.Permissions)
	}
	// 原用户不被修改（副本收窄）。
	if !user.ProjectAdmins[101] || len(user.ProjectRoles[101]) != 3 {
		t.Fatal("scopedUserForCampus must not mutate the original user")
	}

	scoped = scopedUserForCampus(user, 101, 2, "2")
	if !slices.Equal(scoped.ProjectRoles[101], []string{"generic", "admin-b"}) || !scoped.ProjectAdmins[101] {
		t.Fatalf("campus 2 roles=%v admins=%v", scoped.ProjectRoles[101], scoped.ProjectAdmins)
	}
	if len(scoped.ProjectDataScopes[101]) != 1 || scoped.ProjectDataScopes[101][0].Scope != "ALL" {
		t.Fatalf("campus 2 data scopes=%v, want ALL", scoped.ProjectDataScopes[101])
	}
	if !slices.Equal(scoped.Roles, []string{"platform-b"}) {
		t.Fatalf("campus 2 platform roles=%v", scoped.Roles)
	}
}

// TestScopedUserForCampusNoNarrowing 验证无当前院区/无归属未声明不收窄，
// 无逐角色明细（旧 Principal）降级不收窄。
func TestScopedUserForCampusNoNarrowing(t *testing.T) {
	user := campusScopedUser()
	if scoped := scopedUserForCampus(user, 101, 0, ""); !scoped.ProjectAdmins[101] || len(scoped.ProjectRoles[101]) != 3 {
		t.Fatal("no current campus must not narrow")
	}
	unscoped := campusScopedUser()
	unscoped.CampusIDs = nil
	unscoped.DefaultCampusID = 0
	if campusNarrowingApplies(unscoped, 0, "") {
		t.Fatal("unscoped user without declaration must not narrow")
	}
	// 无归属但显式声明当前院区：按声明上下文收窄（同一期菜单口径）。
	if scoped := scopedUserForCampus(unscoped, 101, 1, "1"); scoped.ProjectAdmins[101] {
		t.Fatal("explicit campus declaration should narrow roles")
	}
	legacy := campusScopedUser()
	legacy.ProjectRoleGrants = nil
	if scoped := scopedUserForCampus(legacy, 101, 1, "1"); !scoped.ProjectAdmins[101] {
		t.Fatal("legacy principal without role grants must degrade without narrowing")
	}
}

// TestAdminCampusIDsPayloadPresence 验证角色/部门 CRUD payload 院区字段
// 存在性语义经 formValuesFromPayload 保留：未携带无键、显式 [] 空串、
// 数组多值逗号连接、逗号串原样。
func TestAdminCampusIDsPayloadPresence(t *testing.T) {
	parse := func(body string) map[string]string {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/admin/roles?projectId=101", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		payload, err := parsePayload(request)
		if err != nil {
			t.Fatal(err)
		}
		return formValuesFromPayload(payload)
	}
	if values := parse(`{"roleName":"护士"}`); values["campusIds"] != "" {
		if _, present := values["campusIds"]; present {
			t.Fatalf("absent campusIds present in %v", values)
		}
	}
	if values := parse(`{"roleName":"护士","campusIds":[]}`); values["campusIds"] != "" {
		t.Fatalf("empty campusIds=%q, want empty string marker", values["campusIds"])
	} else if _, present := values["campusIds"]; !present {
		t.Fatal("explicit empty campusIds must keep presence marker")
	}
	if values := parse(`{"deptName":"急诊科","campusIds":[1,2]}`); values["campusIds"] != "1,2" {
		t.Fatalf("array campusIds=%q, want 1,2", values["campusIds"])
	}
	if values := parse(`{"deptName":"急诊科","campusIds":"3,4"}`); values["campusIds"] != "3,4" {
		t.Fatalf("string campusIds=%q, want 3,4", values["campusIds"])
	}
}

// TestExplicitCampusScope 验证管理端显式 campusId 解析：未声明不收窄、
// 声明校验归属。
func TestExplicitCampusScope(t *testing.T) {
	scoped := model.User{CampusIDs: []int64{1, 2}, DefaultCampusID: 1}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/admin/departments?projectId=101", nil)
	if campusID, narrowing, err := explicitCampusScope(scoped, request); err != nil || narrowing || campusID != 0 {
		t.Fatalf("undeclared=%d,%v,%v want 0,false,nil", campusID, narrowing, err)
	}
	request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/departments?projectId=101&campusId=2", nil)
	if campusID, narrowing, err := explicitCampusScope(scoped, request); err != nil || !narrowing || campusID != 2 {
		t.Fatalf("declared=%d,%v,%v want 2,true,nil", campusID, narrowing, err)
	}
	request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/departments?projectId=101&campusId=3", nil)
	if _, _, err := explicitCampusScope(scoped, request); !errors.Is(err, errCampusForbidden) {
		t.Fatalf("foreign campus err=%v, want forbidden", err)
	}
}
