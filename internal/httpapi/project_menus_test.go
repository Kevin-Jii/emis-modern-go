package httpapi

import (
	"testing"

	"emis-unified-go/frontend/views"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

func TestProjectMenuOptionsContractIncludesHiddenDisabledMenusAndCapabilities(t *testing.T) {
	const projectID int64 = 101
	user := model.User{ProjectPermissions: map[int64][]string{projectID: {
		"system:project-menus:read",
		"system:project-menus:create",
		"system:project-menus:update",
	}}}
	menus := []model.Menu{{ID: 8, ProjectID: projectID, Name: "停用菜单", Visible: "1", Status: "1"}}
	contract := projectMenuOptionsContract(user, projectID, menus)
	gotMenus := contract["menus"].([]model.Menu)
	if len(gotMenus) != 1 || gotMenus[0].Visible != "1" || gotMenus[0].Status != "1" {
		t.Fatalf("管理选项丢失隐藏或停用菜单: %#v", gotMenus)
	}
	permissions := contract["permissions"].(views.ResourcePermissions)
	if !permissions.Read || !permissions.Create || !permissions.Update || permissions.Delete {
		t.Fatalf("项目菜单能力错误: %#v", permissions)
	}
	bits := contract["standardPermissionBits"].([]projectMenuPermissionBit)
	if len(bits) != 7 || bits[0].Mask != authz.PermQuery || bits[6].Mask != authz.PermApprove || contract["standardPermissionMask"].(uint64) != authz.StandardPermissionMask {
		t.Fatalf("标准权限位契约错误: %#v", contract)
	}
}
