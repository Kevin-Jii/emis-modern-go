package applicationstore

import (
	"context"
	"errors"

	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
)

// 菜单布局（迁移 101）：project_business_application_menus.layout 与
// project_menus.layout 同口径。迁移未跑时读取降级 standard、standard
// 写入照常，显式 fullscreen/bigscreen 报错提示先跑迁移，不静默丢弃。

// applicationMenuLayoutExpr 返回 SELECT 中的 layout 表达式（带别名列位置
// 固定在 patient_context_required 与 version 之间，scan 顺序一致）。
func applicationMenuLayoutExpr(ctx context.Context, queryer campusctx.Queryer) string {
	if campusctx.ColumnExistsNamed(ctx, queryer, "project_business_application_menus", "layout") {
		return `COALESCE(NULLIF(layout,''),'standard')`
	}
	return `'standard'`
}

// prepareApplicationMenuLayout 归一并校验布局，返回 layout 列是否已存在。
func prepareApplicationMenuLayout(ctx context.Context, queryer campusctx.Queryer, menu *model.BusinessApplicationMenu) (bool, error) {
	layout, ok := model.NormalizeMenuLayout(menu.Layout)
	if !ok {
		return false, errors.New("invalid layout value")
	}
	menu.Layout = layout
	exists := campusctx.ColumnExistsNamed(ctx, queryer, "project_business_application_menus", "layout")
	if !exists && layout != model.MenuLayoutStandard {
		return false, errors.New("layout requires migration 101 (project_business_application_menus.layout)")
	}
	return exists, nil
}
