// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：application_center_copy_test.go
// 功能说明：验证跨院区应用复制前的菜单树排序与完整性约束。
package applicationstore

import (
	"testing"

	"emis-unified-go/internal/model"
)

// TestOrderedBusinessApplicationMenusForCopyPlacesParentsBeforeChildren verifies that target parent IDs
// can always be remapped before child menu rows and that source display order remains stable within a level.
func TestOrderedBusinessApplicationMenusForCopyPlacesParentsBeforeChildren(t *testing.T) {
	parentID := int64(7)
	menus := []model.BusinessApplicationMenu{
		{ID: 9, ParentMenuID: &parentID, Key: "orders", OrderNum: 20},
		{ID: 8, Key: "overview", OrderNum: 10},
		{ID: 7, NodeType: model.BusinessApplicationMenuNodeDirectory, Key: "clinical", OrderNum: 5},
	}
	ordered, err := orderedBusinessApplicationMenusForCopy(menus)
	if err != nil {
		t.Fatal(err)
	}
	if len(ordered) != 3 || ordered[0].ID != 8 || ordered[1].ID != 7 || ordered[2].ID != 9 {
		t.Fatalf("parent-first copy order was not preserved: %+v", ordered)
	}
}

// TestOrderedBusinessApplicationMenusForCopyRejectsBrokenTrees ensures orphan and cyclic source trees
// fail before the transaction inserts any target menu rows.
func TestOrderedBusinessApplicationMenusForCopyRejectsBrokenTrees(t *testing.T) {
	missingParentID := int64(404)
	if _, err := orderedBusinessApplicationMenusForCopy([]model.BusinessApplicationMenu{{
		ID: 9, ParentMenuID: &missingParentID, Key: "orphan",
	}}); err == nil {
		t.Fatal("orphaned source menu must be rejected")
	}
	duplicate := []model.BusinessApplicationMenu{{ID: 9}, {ID: 9}}
	if _, err := orderedBusinessApplicationMenusForCopy(duplicate); err == nil {
		t.Fatal("duplicate source menu IDs must be rejected")
	}
}
