// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：application_center.go
// 功能说明：负责应用中心相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package applicationstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/model"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrBusinessApplicationAlreadyAdded  = errors.New("business application is already added to target project")
	ErrBusinessApplicationSourceChanged = errors.New("source business application no longer matches copy input")
	ErrApplicationMenuButtonImmutable   = errors.New("application menu button permission is immutable")
	ErrApplicationMenuDirectoryNotEmpty = errors.New("application menu directory is not empty")
	ErrApplicationMenuNodeTypeImmutable = errors.New("application menu node type is immutable")
)

// ListBusinessApplicationCatalog returns reusable application configuration from projects other than targetProjectID.
// The query reads only application, menu, button-permission, project, and campus metadata. It intentionally does not
// apply source-project membership because target application configurators are allowed to use this cross-campus catalog.
func (s *Store) ListBusinessApplicationCatalog(ctx context.Context, targetProjectID int64, query string, limit int) ([]model.BusinessApplicationCatalogItem, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("application center database is unavailable")
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	query = strings.TrimSpace(query)
	pattern := "%" + query + "%"
	rows, err := s.db.QueryContext(ctx, `SELECT
		application.application_id, application.project_id, application.application_key,
		application.name, application.short_name, application.description, application.icon_key,
		application.color, application.soft_color, application.order_num, application.enabled,
		application.default_path, application.version,
		DATE_FORMAT(application.create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(application.update_time, '%Y-%m-%d %H:%i:%s'),
		project.code, project.name,
		COALESCE((SELECT campus.campus_id FROM campus_projects relation
			JOIN campuses campus ON campus.campus_id=relation.campus_id AND campus.enabled=1
			WHERE relation.project_id=project.project_id ORDER BY campus.campus_id LIMIT 1), 0),
		COALESCE((SELECT campus.code FROM campus_projects relation
			JOIN campuses campus ON campus.campus_id=relation.campus_id AND campus.enabled=1
			WHERE relation.project_id=project.project_id ORDER BY campus.campus_id LIMIT 1), ''),
		COALESCE((SELECT campus.name FROM campus_projects relation
			JOIN campuses campus ON campus.campus_id=relation.campus_id AND campus.enabled=1
			WHERE relation.project_id=project.project_id ORDER BY campus.campus_id LIMIT 1), ''),
		EXISTS(SELECT 1 FROM project_business_applications target
			WHERE target.project_id=? AND target.application_key=application.application_key)
	FROM project_business_applications application
	JOIN projects project ON project.project_id=application.project_id AND project.enabled=1
	WHERE application.project_id<>? AND application.enabled=1
		AND (?='' OR CONCAT_WS(' ', application.application_key, application.name,
			application.short_name, application.description, project.code, project.name) LIKE ?
			OR EXISTS(SELECT 1 FROM campus_projects relation
				JOIN campuses campus ON campus.campus_id=relation.campus_id AND campus.enabled=1
				WHERE relation.project_id=project.project_id
				  AND CONCAT_WS(' ', campus.code, campus.name) LIKE ?))
	ORDER BY application.name, project.name, application.order_num, application.application_id
	LIMIT ?`, targetProjectID, targetProjectID, query, pattern, pattern, limit)
	if err != nil {
		return nil, fmt.Errorf("list business application catalog: %w", err)
	}
	defer rows.Close()

	items := make([]model.BusinessApplicationCatalogItem, 0)
	for rows.Next() {
		var item model.BusinessApplicationCatalogItem
		var enabled, alreadyAdded int
		if err := rows.Scan(
			&item.Application.ID, &item.Application.ProjectID, &item.Application.Key,
			&item.Application.Name, &item.Application.ShortName, &item.Application.Description,
			&item.Application.IconKey, &item.Application.Color, &item.Application.SoftColor,
			&item.Application.OrderNum, &enabled, &item.Application.DefaultPath,
			&item.Application.Version, &item.Application.CreatedAt, &item.Application.UpdatedAt,
			&item.SourceProjectCode, &item.SourceProjectName, &item.SourceCampusID,
			&item.SourceCampusCode, &item.SourceCampusName, &alreadyAdded,
		); err != nil {
			return nil, fmt.Errorf("scan business application catalog: %w", err)
		}
		item.SourceProjectID = item.Application.ProjectID
		item.Application.Enabled = enabled == 1
		item.Application.Menus = make([]model.BusinessApplicationMenu, 0)
		item.AlreadyAdded = alreadyAdded == 1
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate business application catalog: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close business application catalog: %w", err)
	}
	if err := s.loadBusinessApplicationCatalogMenus(ctx, items); err != nil {
		return nil, err
	}
	return items, nil
}

// CopyBusinessApplication copies one enabled source application into targetProjectID. The target application,
// optional menu tree, and custom button permissions are inserted in one transaction with newly generated IDs.
// The caller must enforce target-project Create permission before invoking this method.
func (s *Store) CopyBusinessApplication(ctx context.Context, targetProjectID int64, input model.BusinessApplicationCopyInput) (model.BusinessApplication, error) {
	if s == nil || s.db == nil {
		return model.BusinessApplication{}, errors.New("application center database is unavailable")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.BusinessApplication{}, fmt.Errorf("begin business application copy: %w", err)
	}
	defer tx.Rollback()

	var sourceKey string
	var sourceVersion int64
	err = tx.QueryRowContext(ctx, `SELECT application.application_key, application.version
		FROM project_business_applications application
		JOIN projects project ON project.project_id=application.project_id AND project.enabled=1
		WHERE application.project_id=? AND application.application_id=? AND application.enabled=1`,
		input.SourceProjectID, input.SourceApplicationID).Scan(&sourceKey, &sourceVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return model.BusinessApplication{}, ErrNotFound
	}
	if err != nil {
		return model.BusinessApplication{}, fmt.Errorf("read source business application: %w", err)
	}
	if sourceKey != input.Application.Key || sourceVersion != input.SourceVersion {
		return model.BusinessApplication{}, ErrBusinessApplicationSourceChanged
	}

	var existingID int64
	err = tx.QueryRowContext(ctx, `SELECT application_id FROM project_business_applications
		WHERE project_id=? AND application_key=? FOR UPDATE`, targetProjectID, sourceKey).Scan(&existingID)
	if err == nil {
		return model.BusinessApplication{}, ErrBusinessApplicationAlreadyAdded
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return model.BusinessApplication{}, fmt.Errorf("check target business application: %w", err)
	}

	target := input.Application
	target.ID = 0
	target.ProjectID = targetProjectID
	target.Key = sourceKey
	target.Version = 1
	target.CreatedAt = ""
	target.UpdatedAt = ""
	target.Menus = make([]model.BusinessApplicationMenu, 0)
	if !input.CopyMenus {
		target.DefaultPath = ""
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO project_business_applications(
		project_id, application_key, name, short_name, description, icon_key, color,
		soft_color, order_num, enabled, default_path
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		target.ProjectID, target.Key, target.Name, target.ShortName, target.Description,
		target.IconKey, target.Color, target.SoftColor, target.OrderNum, target.Enabled,
		target.DefaultPath)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "uk_project_business_app_key") || strings.Contains(strings.ToLower(err.Error()), "duplicate entry") {
			return model.BusinessApplication{}, ErrBusinessApplicationAlreadyAdded
		}
		return model.BusinessApplication{}, fmt.Errorf("create copied business application: %w", err)
	}
	target.ID, err = result.LastInsertId()
	if err != nil {
		return model.BusinessApplication{}, fmt.Errorf("read copied business application id: %w", err)
	}

	if input.CopyMenus {
		sourceMenus, err := businessApplicationMenusForCopy(ctx, tx, input.SourceProjectID, input.SourceApplicationID)
		if err != nil {
			return model.BusinessApplication{}, err
		}
		orderedMenus, err := orderedBusinessApplicationMenusForCopy(sourceMenus)
		if err != nil {
			return model.BusinessApplication{}, err
		}
		newMenuIDs := make(map[int64]int64, len(orderedMenus))
		for _, sourceMenu := range orderedMenus {
			copiedMenu, err := insertCopiedBusinessApplicationMenu(ctx, tx, targetProjectID, target.ID, sourceMenu, newMenuIDs)
			if err != nil {
				return model.BusinessApplication{}, err
			}
			newMenuIDs[sourceMenu.ID] = copiedMenu.ID
			target.Menus = append(target.Menus, copiedMenu)
		}
	}
	if err := tx.Commit(); err != nil {
		return model.BusinessApplication{}, fmt.Errorf("commit business application copy: %w", err)
	}
	return target, nil
}

// loadBusinessApplicationCatalogMenus attaches complete menu trees and button permissions to catalog items.
// Application IDs are globally generated, so the batched lookups cannot mix menus from another application.
func (s *Store) loadBusinessApplicationCatalogMenus(ctx context.Context, items []model.BusinessApplicationCatalogItem) error {
	if len(items) == 0 {
		return nil
	}
	applicationIndexes := make(map[int64]int, len(items))
	applicationIDs := make([]any, 0, len(items))
	for index := range items {
		applicationIndexes[items[index].Application.ID] = index
		applicationIDs = append(applicationIDs, items[index].Application.ID)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(applicationIDs)), ",")
	menuRows, err := s.db.QueryContext(ctx, `SELECT menu_id, project_id, application_id, parent_menu_id,
		node_type, menu_key, title, COALESCE(path, ''), component_key, icon_key, group_name,
		permission_module, permission_mask, order_num, enabled, navigation_visible,
		patient_context_required, `+applicationMenuLayoutExpr(ctx, s.db)+`, version, DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_application_menus
		WHERE application_id IN (`+placeholders+`)
		ORDER BY application_id, order_num, menu_id`, applicationIDs...)
	if err != nil {
		return fmt.Errorf("list business application catalog menus: %w", err)
	}
	type menuLocation struct{ applicationIndex, menuIndex int }
	menuLocations := make(map[int64]menuLocation)
	for menuRows.Next() {
		var menu model.BusinessApplicationMenu
		var parentMenuID sql.NullInt64
		var enabled, navigationVisible, patientContextRequired int
		if err := menuRows.Scan(
			&menu.ID, &menu.ProjectID, &menu.ApplicationID, &parentMenuID, &menu.NodeType,
			&menu.Key, &menu.Title, &menu.Path, &menu.ComponentKey, &menu.IconKey, &menu.GroupName,
			&menu.PermissionModule, &menu.PermissionMask, &menu.OrderNum, &enabled,
			&navigationVisible, &patientContextRequired, &menu.Layout, &menu.Version, &menu.CreatedAt, &menu.UpdatedAt,
		); err != nil {
			menuRows.Close()
			return fmt.Errorf("scan business application catalog menu: %w", err)
		}
		menu.Enabled = enabled == 1
		menu.NavigationVisible = navigationVisible == 1
		menu.PatientContextRequired = patientContextRequired == 1
		menu.ParentMenuID = nullableInt64Pointer(parentMenuID)
		menu.ButtonPermissions = make([]model.BusinessApplicationMenuButtonPermission, 0)
		if applicationIndex, exists := applicationIndexes[menu.ApplicationID]; exists {
			items[applicationIndex].Application.Menus = append(items[applicationIndex].Application.Menus, menu)
			menuLocations[menu.ID] = menuLocation{
				applicationIndex: applicationIndex,
				menuIndex:        len(items[applicationIndex].Application.Menus) - 1,
			}
		}
	}
	if err := menuRows.Err(); err != nil {
		menuRows.Close()
		return fmt.Errorf("iterate business application catalog menus: %w", err)
	}
	if err := menuRows.Close(); err != nil {
		return fmt.Errorf("close business application catalog menus: %w", err)
	}

	buttonRows, err := s.db.QueryContext(ctx, `SELECT button.button_id, button.menu_id,
		button.button_code, button.button_name, DATE_FORMAT(button.create_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_application_menu_buttons button
		JOIN project_business_application_menus menu
		  ON menu.menu_id=button.menu_id AND menu.project_id=button.project_id
		WHERE menu.application_id IN (`+placeholders+`)
		ORDER BY button.menu_id, button.button_id`, applicationIDs...)
	if err != nil {
		return fmt.Errorf("list business application catalog buttons: %w", err)
	}
	defer buttonRows.Close()
	for buttonRows.Next() {
		var button model.BusinessApplicationMenuButtonPermission
		var menuID int64
		if err := buttonRows.Scan(&button.ID, &menuID, &button.Code, &button.Name, &button.CreatedAt); err != nil {
			return fmt.Errorf("scan business application catalog button: %w", err)
		}
		if location, exists := menuLocations[menuID]; exists {
			menu := &items[location.applicationIndex].Application.Menus[location.menuIndex]
			menu.ButtonPermissions = append(menu.ButtonPermissions, button)
		}
	}
	if err := buttonRows.Err(); err != nil {
		return fmt.Errorf("iterate business application catalog buttons: %w", err)
	}
	for index := range items {
		items[index].MenuCount = len(items[index].Application.Menus)
		for _, menu := range items[index].Application.Menus {
			items[index].ButtonPermissionCount += len(menu.ButtonPermissions)
		}
	}
	return nil
}

// businessApplicationMenusForCopy reads the complete source menu tree inside the caller's transaction.
func businessApplicationMenusForCopy(ctx context.Context, tx *sql.Tx, sourceProjectID, sourceApplicationID int64) ([]model.BusinessApplicationMenu, error) {
	rows, err := tx.QueryContext(ctx, `SELECT menu_id, project_id, application_id, parent_menu_id,
		node_type, menu_key, title, COALESCE(path, ''), component_key, icon_key, group_name,
		permission_module, permission_mask, order_num, enabled, navigation_visible,
		patient_context_required, `+applicationMenuLayoutExpr(ctx, tx)+`, version, DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_application_menus
		WHERE project_id=? AND application_id=? ORDER BY order_num, menu_id`, sourceProjectID, sourceApplicationID)
	if err != nil {
		return nil, fmt.Errorf("list source business application menus: %w", err)
	}
	menus := make([]model.BusinessApplicationMenu, 0)
	menuIndexes := make(map[int64]int)
	for rows.Next() {
		var menu model.BusinessApplicationMenu
		var parentMenuID sql.NullInt64
		var enabled, navigationVisible, patientContextRequired int
		if err := rows.Scan(
			&menu.ID, &menu.ProjectID, &menu.ApplicationID, &parentMenuID, &menu.NodeType,
			&menu.Key, &menu.Title, &menu.Path, &menu.ComponentKey, &menu.IconKey, &menu.GroupName,
			&menu.PermissionModule, &menu.PermissionMask, &menu.OrderNum, &enabled,
			&navigationVisible, &patientContextRequired, &menu.Layout, &menu.Version, &menu.CreatedAt, &menu.UpdatedAt,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan source business application menu: %w", err)
		}
		menu.Enabled = enabled == 1
		menu.NavigationVisible = navigationVisible == 1
		menu.PatientContextRequired = patientContextRequired == 1
		menu.ParentMenuID = nullableInt64Pointer(parentMenuID)
		menu.ButtonPermissions = make([]model.BusinessApplicationMenuButtonPermission, 0)
		menuIndexes[menu.ID] = len(menus)
		menus = append(menus, menu)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate source business application menus: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close source business application menus: %w", err)
	}
	if len(menus) == 0 {
		return menus, nil
	}
	buttonRows, err := tx.QueryContext(ctx, `SELECT button.button_id, button.menu_id,
		button.button_code, button.button_name, DATE_FORMAT(button.create_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_application_menu_buttons button
		JOIN project_business_application_menus menu
		  ON menu.menu_id=button.menu_id AND menu.project_id=button.project_id
		WHERE menu.project_id=? AND menu.application_id=?
		ORDER BY button.menu_id, button.button_id`, sourceProjectID, sourceApplicationID)
	if err != nil {
		return nil, fmt.Errorf("list source business application buttons: %w", err)
	}
	defer buttonRows.Close()
	for buttonRows.Next() {
		var button model.BusinessApplicationMenuButtonPermission
		var menuID int64
		if err := buttonRows.Scan(&button.ID, &menuID, &button.Code, &button.Name, &button.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan source business application button: %w", err)
		}
		if menuIndex, exists := menuIndexes[menuID]; exists {
			menus[menuIndex].ButtonPermissions = append(menus[menuIndex].ButtonPermissions, button)
		}
	}
	if err := buttonRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate source business application buttons: %w", err)
	}
	return menus, nil
}

// orderedBusinessApplicationMenusForCopy returns parents before children while preserving source display order.
// It rejects duplicate IDs and orphaned/cyclic parent references before any target menu is inserted.
func orderedBusinessApplicationMenusForCopy(menus []model.BusinessApplicationMenu) ([]model.BusinessApplicationMenu, error) {
	remaining := append([]model.BusinessApplicationMenu(nil), menus...)
	ordered := make([]model.BusinessApplicationMenu, 0, len(menus))
	known := make(map[int64]bool, len(menus))
	for _, menu := range menus {
		if menu.ID <= 0 || known[menu.ID] {
			return nil, errors.New("source application menu IDs are invalid or duplicated")
		}
		known[menu.ID] = true
	}
	emitted := make(map[int64]bool, len(menus))
	for len(remaining) > 0 {
		next := make([]model.BusinessApplicationMenu, 0, len(remaining))
		progress := false
		for _, menu := range remaining {
			if menu.ParentMenuID != nil && !emitted[*menu.ParentMenuID] {
				next = append(next, menu)
				continue
			}
			ordered = append(ordered, menu)
			emitted[menu.ID] = true
			progress = true
		}
		if !progress {
			return nil, errors.New("source application menu tree contains an orphan or cycle")
		}
		remaining = next
	}
	return ordered, nil
}

// insertCopiedBusinessApplicationMenu inserts one target menu and its button permissions using remapped parent IDs.
func insertCopiedBusinessApplicationMenu(ctx context.Context, tx *sql.Tx, targetProjectID, targetApplicationID int64, source model.BusinessApplicationMenu, newMenuIDs map[int64]int64) (model.BusinessApplicationMenu, error) {
	copied := source
	copied.ID = 0
	copied.ProjectID = targetProjectID
	copied.ApplicationID = targetApplicationID
	copied.Version = 1
	copied.CreatedAt = ""
	copied.UpdatedAt = ""
	var parentValue any
	if source.ParentMenuID != nil {
		parentID, exists := newMenuIDs[*source.ParentMenuID]
		if !exists {
			return model.BusinessApplicationMenu{}, errors.New("source application menu parent was not copied")
		}
		copied.ParentMenuID = &parentID
		parentValue = parentID
	} else {
		copied.ParentMenuID = nil
	}
	layoutColumn, err := prepareApplicationMenuLayout(ctx, tx, &copied)
	if err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	insertSQL := `INSERT INTO project_business_application_menus(
		project_id, application_id, parent_menu_id, node_type, menu_key, title, path,
		component_key, icon_key, group_name, permission_module, permission_mask, order_num,
		enabled, navigation_visible, patient_context_required
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	insertArgs := []any{copied.ProjectID, copied.ApplicationID, parentValue, copied.NodeType, copied.Key,
		copied.Title, applicationMenuPathValue(copied), copied.ComponentKey, copied.IconKey,
		copied.GroupName, copied.PermissionModule, copied.PermissionMask, copied.OrderNum,
		copied.Enabled, copied.NavigationVisible, copied.PatientContextRequired}
	if layoutColumn {
		insertSQL = `INSERT INTO project_business_application_menus(
			project_id, application_id, parent_menu_id, node_type, menu_key, title, path,
			component_key, icon_key, group_name, permission_module, permission_mask, order_num,
			enabled, navigation_visible, patient_context_required, layout
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		insertArgs = append(insertArgs, copied.Layout)
	}
	result, err := tx.ExecContext(ctx, insertSQL, insertArgs...)
	if err != nil {
		return model.BusinessApplicationMenu{}, fmt.Errorf("create copied business application menu: %w", err)
	}
	copied.ID, err = result.LastInsertId()
	if err != nil {
		return model.BusinessApplicationMenu{}, fmt.Errorf("read copied business application menu id: %w", err)
	}
	for index := range copied.ButtonPermissions {
		button := &copied.ButtonPermissions[index]
		result, err := tx.ExecContext(ctx, `INSERT INTO project_business_application_menu_buttons(
			project_id, menu_id, button_code, button_name
		) VALUES (?, ?, ?, ?)`, targetProjectID, copied.ID, button.Code, button.Name)
		if err != nil {
			return model.BusinessApplicationMenu{}, fmt.Errorf("create copied business application button: %w", err)
		}
		button.ID, err = result.LastInsertId()
		if err != nil {
			return model.BusinessApplicationMenu{}, fmt.Errorf("read copied business application button id: %w", err)
		}
		button.CreatedAt = ""
	}
	return copied, nil
}
