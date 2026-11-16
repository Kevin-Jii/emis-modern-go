package httpapi

import (
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

type projectMenuPermissionBit struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Mask  uint64 `json:"mask"`
}

func projectMenuOptionsContract(user model.User, projectID int64, menus []model.Menu) map[string]any {
	return map[string]any{
		"menus":       menus,
		"permissions": resourcePermissionsForProject(user, "menus", projectID),
		"standardPermissionBits": []projectMenuPermissionBit{
			{Key: "query", Label: "查询", Mask: authz.PermQuery},
			{Key: "create", Label: "新增", Mask: authz.PermCreate},
			{Key: "update", Label: "修改", Mask: authz.PermUpdate},
			{Key: "delete", Label: "删除", Mask: authz.PermDelete},
			{Key: "export", Label: "导出", Mask: authz.PermExport},
			{Key: "import", Label: "导入", Mask: authz.PermImport},
			{Key: "approve", Label: "审核", Mask: authz.PermApprove},
		},
		"standardPermissionMask": authz.StandardPermissionMask,
	}
}
