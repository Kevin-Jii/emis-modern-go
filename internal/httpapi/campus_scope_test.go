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
