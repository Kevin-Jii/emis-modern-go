package store

import (
	"context"
	"testing"

	"emis-unified-go/internal/campusctx"
)

// TestPlatformRowVisible 验证三期平台隔离可见性：0=通用各项目各院区可见，
// 专属行只对所属项目/院区可见，药品严格本项目，无收窄不隐藏。
func TestPlatformRowVisible(t *testing.T) {
	cases := []struct {
		name                              string
		rowProject, rowCampus             int64
		projectID, campusID               int64
		narrowing, strictProject, visible bool
	}{
		{"通用行", 0, 0, 1, 2, true, false, true},
		{"本项目本院区", 1, 2, 1, 2, true, false, true},
		{"他院区", 1, 3, 1, 2, true, false, false},
		{"他项目", 9, 2, 1, 2, true, false, false},
		{"项目通用行他院区不可见", 1, 3, 1, 2, true, false, false},
		{"无院区收窄", 1, 3, 1, 0, false, false, true},
		{"无项目参数", 9, 2, 0, 2, true, false, true},
		{"药品通用项目行不可见", 0, 0, 1, 2, true, true, false},
		{"药品本项目通用院区", 1, 0, 1, 2, true, true, true},
	}
	for _, tc := range cases {
		if got := platformRowVisible(tc.rowProject, tc.rowCampus, tc.projectID, tc.campusID, tc.narrowing, tc.strictProject); got != tc.visible {
			t.Errorf("%s: visible=%v, want %v", tc.name, got, tc.visible)
		}
	}
}

// TestFilterPlatformRowsSummaryAuthorized 验证汇总授权后不按院区收窄，
// 仅声明汇总未授权仍收窄，无上下文不收窄。
func TestFilterPlatformRowsSummaryAuthorized(t *testing.T) {
	rows := []map[string]any{
		{"project_id": int64(1), "campus_id": int64(2)},
		{"project_id": int64(1), "campus_id": int64(3)},
		{"project_id": int64(0), "campus_id": int64(0)},
	}
	narrowed := campusctx.WithScope(context.Background(), campusctx.Scope{CampusID: 2, Declared: true, SummaryRequested: true})
	if got := filterPlatformRows(narrowed, "configs", rows, 1); len(got) != 2 {
		t.Fatalf("未授权汇总应收窄到本院区+通用，got %d rows", len(got))
	}
	authorized := campusctx.WithScope(context.Background(), campusctx.Scope{CampusID: 2, Declared: true, SummaryRequested: true, SummaryAuthorized: true})
	if got := filterPlatformRows(authorized, "configs", rows, 1); len(got) != 3 {
		t.Fatalf("汇总授权应放行全部院区，got %d rows", len(got))
	}
	if got := filterPlatformRows(context.Background(), "configs", rows, 0); len(got) != 3 {
		t.Fatalf("无上下文不应收窄，got %d rows", len(got))
	}
}
