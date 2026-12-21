// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：store.go
// 功能说明：负责存储相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"errors"
	"strings"
)

// CreateMenu 创建菜单，并在同一事务内校验项目、父级和写入，避免并发产生孤儿节点。
func (s *Store) CreateMenu(ctx context.Context, menu model.Menu) (model.Menu, error) {
	if err := prepareMenuPermission(&menu); err != nil {
		return model.Menu{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Menu{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := validateMenuProjectTx(ctx, tx, menu.ProjectID); err != nil {
		return model.Menu{}, err
	}
	if err := validateMenuParentTx(ctx, tx, menu.ProjectID, menu.ParentID); err != nil {
		return model.Menu{}, err
	}
	// 迁移 101 未跑（无 layout 列）时 standard 菜单照常写入；显式
	// fullscreen/bigscreen 无处落库，报错提示先跑迁移，不静默丢弃。
	layoutColumn := campusctx.ColumnExistsNamed(ctx, tx, "project_menus", "layout")
	if !layoutColumn && menu.Layout != model.MenuLayoutStandard {
		return model.Menu{}, errors.New("layout requires migration 101 (project_menus.layout)")
	}
	insertSQL := `INSERT INTO project_menus(project_id, parent_id, menu_name, path, component, menu_type, module_code, custom_action, permission_code, icon, order_num, visible, status) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	insertArgs := []any{menu.ProjectID, menu.ParentID, menu.Name, menu.Path, menu.Component, menu.MenuType, menu.ModuleCode, storehelper.NullableString(menu.CustomAction), menu.Permission, menu.Icon, menu.OrderNum, menu.Visible, menu.Status}
	if layoutColumn {
		insertSQL = `INSERT INTO project_menus(project_id, parent_id, menu_name, path, component, menu_type, module_code, custom_action, permission_code, icon, order_num, visible, status, layout) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		insertArgs = append(insertArgs, menu.Layout)
	}
	result, err := tx.ExecContext(ctx, insertSQL, insertArgs...)
	if err != nil {
		return model.Menu{}, err
	}
	menu.ID, err = result.LastInsertId()
	if err != nil {
		return model.Menu{}, err
	}
	if menu.CampusIDs != nil {
		if err := syncMenuCampuses(ctx, tx, menu.ID, menu.CampusIDs); err != nil {
			return model.Menu{}, err
		}
		menu.CampusIDs = normalizeCampusIDs(menu.CampusIDs)
	}
	if err := tx.Commit(); err != nil {
		return model.Menu{}, err
	}
	return menu, nil
}

// UpdateMenu 更新菜单，并在同一事务内校验层级不变量。
func (s *Store) UpdateMenu(ctx context.Context, menu model.Menu) error {
	if err := prepareMenuPermission(&menu); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := validateMenuProjectTx(ctx, tx, menu.ProjectID); err != nil {
		return err
	}
	var currentParent int64
	if err := tx.QueryRowContext(ctx, `SELECT parent_id FROM project_menus WHERE menu_id=? AND project_id=? FOR UPDATE`, menu.ID, menu.ProjectID).Scan(&currentParent); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if menu.ParentID == menu.ID {
		return ErrConflict
	}
	if err := validateMenuParentTx(ctx, tx, menu.ProjectID, menu.ParentID); err != nil {
		return err
	}
	if menu.MenuType == "F" {
		var children int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_menus WHERE project_id=? AND parent_id=?`, menu.ProjectID, menu.ID).Scan(&children); err != nil {
			return err
		}
		if children > 0 {
			return ErrConflict
		}
	}
	if menu.ParentID > 0 {
		contains, err := menuParentContainsTx(ctx, tx, menu.ProjectID, menu.ParentID, menu.ID)
		if err != nil {
			return err
		}
		if contains {
			return ErrConflict
		}
	}
	layoutColumn := campusctx.ColumnExistsNamed(ctx, tx, "project_menus", "layout")
	if !layoutColumn && menu.Layout != model.MenuLayoutStandard {
		return errors.New("layout requires migration 101 (project_menus.layout)")
	}
	updateSQL := `UPDATE project_menus SET parent_id=?, menu_name=?, path=?, component=?, menu_type=?, module_code=?, custom_action=?, permission_code=?, icon=?, order_num=?, visible=?, status=? WHERE menu_id=? AND project_id=?`
	updateArgs := []any{menu.ParentID, menu.Name, menu.Path, menu.Component, menu.MenuType, menu.ModuleCode, storehelper.NullableString(menu.CustomAction), menu.Permission, menu.Icon, menu.OrderNum, menu.Visible, menu.Status, menu.ID, menu.ProjectID}
	if layoutColumn {
		updateSQL = `UPDATE project_menus SET parent_id=?, menu_name=?, path=?, component=?, menu_type=?, module_code=?, custom_action=?, permission_code=?, icon=?, order_num=?, visible=?, status=?, layout=? WHERE menu_id=? AND project_id=?`
		updateArgs = []any{menu.ParentID, menu.Name, menu.Path, menu.Component, menu.MenuType, menu.ModuleCode, storehelper.NullableString(menu.CustomAction), menu.Permission, menu.Icon, menu.OrderNum, menu.Visible, menu.Status, menu.Layout, menu.ID, menu.ProjectID}
	}
	_, err = tx.ExecContext(ctx, updateSQL, updateArgs...)
	if err != nil {
		return err
	}
	// CampusIDs 为 nil 表示 payload 未携带适用院区，保持现有配置不变；
	// 非 nil（含空集合）全量同步，空集合 = 全部院区适用。
	if menu.CampusIDs != nil {
		if err := syncMenuCampuses(ctx, tx, menu.ID, menu.CampusIDs); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteMenu 仅允许删除叶子菜单，并在事务内保持授权与菜单的一致性。
func (s *Store) DeleteMenu(ctx context.Context, projectID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM project_menus WHERE menu_id=? AND project_id=? FOR UPDATE`, id, projectID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var children int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_menus WHERE project_id=? AND parent_id=?`, projectID, id).Scan(&children); err != nil {
		return err
	}
	if children > 0 {
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `DELETE rmp FROM role_menu_permissions rmp JOIN project_menus pm ON pm.menu_id=rmp.menu_id WHERE pm.menu_id=? AND pm.project_id=?`, id, projectID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_menu_campuses WHERE menu_id=?`, id); err != nil && !isMissingTableError(err) {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_menus WHERE menu_id=? AND project_id=?`, id, projectID); err != nil {
		return err
	}
	return tx.Commit()
}

// prepareMenuPermission 校验菜单输入并生成服务端权限编码。
func prepareMenuPermission(menu *model.Menu) error {
	menu.MenuType = strings.ToUpper(defaultValue(menu.MenuType, "C"))
	if menu.MenuType != "M" && menu.MenuType != "C" && menu.MenuType != "F" {
		return errors.New("invalid menu type")
	}
	menu.Name = strings.TrimSpace(menu.Name)
	if menu.Name == "" {
		return errors.New("menu name is required")
	}
	menu.ModuleCode = authz.NormalizeBusinessCode(menu.ModuleCode)
	if menu.ModuleCode == "" {
		return errors.New("module code is required")
	}
	if menu.OrderNum < 0 {
		return errors.New("order number must not be negative")
	}
	if menu.Visible != "" && menu.Visible != "0" && menu.Visible != "1" {
		return errors.New("invalid visible value")
	}
	if menu.Status != "" && menu.Status != "0" && menu.Status != "1" {
		return errors.New("invalid status value")
	}
	layout, layoutOK := model.NormalizeMenuLayout(menu.Layout)
	if !layoutOK {
		return errors.New("invalid layout value")
	}
	menu.Layout = layout
	menu.Visible = defaultValue(menu.Visible, "0")
	menu.Status = defaultValue(menu.Status, "0")
	menu.CustomAction = authz.NormalizeBusinessCode(menu.CustomAction)
	actionCode := authz.MenuOnlyMask
	if menu.MenuType == "F" {
		if menu.CustomAction == "" {
			return errors.New("custom action is required for button menus")
		}
		actionCode = menu.CustomAction
	} else {
		menu.CustomAction = ""
	}
	menu.Permission = authz.BusinessCode(menu.ProjectID, menu.ModuleCode, actionCode)
	return nil
}

// validateMenuProjectTx 锁定并验证启用项目。
func validateMenuProjectTx(ctx context.Context, tx *sql.Tx, projectID int64) error {
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM projects WHERE project_id=? AND enabled=1 FOR UPDATE`, projectID).Scan(&exists); err != nil {
		return ErrNotFound
	}
	return nil
}

// validateMenuParentTx 验证父级同项目且不是按钮节点。
func validateMenuParentTx(ctx context.Context, tx *sql.Tx, projectID, parentID int64) error {
	if parentID <= 0 {
		return nil
	}
	var menuType string
	if err := tx.QueryRowContext(ctx, `SELECT menu_type FROM project_menus WHERE menu_id=? AND project_id=? FOR UPDATE`, parentID, projectID).Scan(&menuType); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if strings.EqualFold(menuType, "F") {
		return ErrConflict
	}
	return nil
}

// menuParentContainsTx 判断候选父级是否位于目标节点的子树中。
func menuParentContainsTx(ctx context.Context, tx *sql.Tx, projectID, candidateParentID, targetID int64) (bool, error) {
	seen := map[int64]bool{}
	for current := candidateParentID; current > 0; {
		if current == targetID {
			return true, nil
		}
		if seen[current] {
			return false, ErrConflict
		}
		seen[current] = true
		var parentID int64
		if err := tx.QueryRowContext(ctx, `SELECT parent_id FROM project_menus WHERE menu_id=? AND project_id=?`, current, projectID).Scan(&parentID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, ErrNotFound
			}
			return false, err
		}
		current = parentID
	}
	return false, nil
}

// validateMenuScope 保留给其他调用方的项目/父级范围校验。
func (s *Store) validateMenuScope(ctx context.Context, projectID, parentID int64) error {
	if projectID <= 0 {
		return ErrNotFound
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM projects WHERE project_id=? AND enabled=1 LIMIT 1`, projectID).Scan(&exists); err != nil {
		return ErrNotFound
	}
	if parentID <= 0 {
		return nil
	}
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM project_menus WHERE menu_id=? AND project_id=? LIMIT 1`, parentID, projectID).Scan(&exists); err != nil {
		return ErrNotFound
	}
	return nil
}

// validateDepartmentScope 校验部门数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Store) validateDepartmentScope(ctx context.Context, projectID, departmentID, parentID int64) error {
	if projectID <= 0 {
		return errors.New("必须选择所属项目")
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM projects WHERE project_id=? AND enabled=1 LIMIT 1`, projectID).Scan(&exists); err != nil {
		return errors.New("所属项目不存在或已停用")
	}
	if parentID <= 0 {
		return nil
	}
	depth := 1
	currentID := parentID
	visited := make(map[int64]bool)
	for currentID > 0 {
		if currentID == departmentID {
			return errors.New("上级部门不能选择当前部门或其下级部门")
		}
		if visited[currentID] {
			return errors.New("部门层级存在循环，请重新选择上级部门")
		}
		visited[currentID] = true
		var nextParentID int64
		if err := s.db.QueryRowContext(ctx, `SELECT parent_id FROM departments WHERE dept_id=? AND project_id=? LIMIT 1`, currentID, projectID).Scan(&nextParentID); err != nil {
			return errors.New("上级部门不存在或不属于当前项目")
		}
		depth++
		if depth > 3 {
			return errors.New("部门最多维护三级，三级部门不能继续添加下级")
		}
		currentID = nextParentID
	}
	return nil
}

// ProjectMenus 执行菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ProjectMenus(ctx context.Context, projectID int64) ([]model.Menu, error) {
	return s.listProjectMenus(ctx, projectID, true)
}

// ListProjectMenus 查询菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListProjectMenus(ctx context.Context, projectID int64) ([]model.Menu, error) {
	return s.listProjectMenus(ctx, projectID, false)
}

// listProjectMenus 查询菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) listProjectMenus(ctx context.Context, projectID int64, activeOnly bool) ([]model.Menu, error) {
	// 迁移 101 未跑时 layout 降级为 standard，不阻断菜单查询（同一期 campus 口径）。
	layoutExpr := `'standard'`
	if campusctx.ColumnExistsNamed(ctx, s.db, "project_menus", "layout") {
		layoutExpr = `COALESCE(NULLIF(layout,''),'standard')`
	}
	query := `SELECT menu_id, project_id, parent_id, menu_name, path, COALESCE(component,''), menu_type, COALESCE(module_code,''), COALESCE(custom_action,''), COALESCE(permission_code,''), COALESCE(icon,''), order_num, visible, status, ` + layoutExpr + ` FROM project_menus WHERE project_id=?`
	if activeOnly {
		query += ` AND visible='0' AND status='0'`
	}
	query += ` ORDER BY order_num, menu_id`
	rows, err := s.db.QueryContext(ctx, query, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	menus := make([]model.Menu, 0)
	for rows.Next() {
		var menu model.Menu
		if err := rows.Scan(&menu.ID, &menu.ProjectID, &menu.ParentID, &menu.Name, &menu.Path, &menu.Component, &menu.MenuType, &menu.ModuleCode, &menu.CustomAction, &menu.Permission, &menu.Icon, &menu.OrderNum, &menu.Visible, &menu.Status, &menu.Layout); err != nil {
			return nil, err
		}
		menus = append(menus, menu)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	s.attachMenuCampuses(ctx, menus)
	return menus, nil
}

// PlatformMenus 执行菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) PlatformMenus(ctx context.Context) ([]model.PortalMenu, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT menu_id, group_key, group_name, menu_name, path, COALESCE(permission_code,''), COALESCE(icon,''), order_num, visible, status FROM platform_menus WHERE visible='0' AND status='0' ORDER BY group_order, order_num, menu_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	menus := make([]model.PortalMenu, 0)
	for rows.Next() {
		var menu model.PortalMenu
		if err := rows.Scan(&menu.ID, &menu.GroupKey, &menu.GroupName, &menu.Name, &menu.Path, &menu.Permission, &menu.Icon, &menu.OrderNum, &menu.Visible, &menu.Status); err != nil {
			return nil, err
		}
		menu.Layout = model.MenuLayoutStandard
		menus = append(menus, menu)
	}
	return menus, rows.Err()
}
