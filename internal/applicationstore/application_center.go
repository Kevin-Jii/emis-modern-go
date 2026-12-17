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
	"errors"
	"fmt"
	"strings"

	"emis-unified-go/internal/model"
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
		patient_context_required, version, DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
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
			&navigationVisible, &patientContextRequired, &menu.Version, &menu.CreatedAt, &menu.UpdatedAt,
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
		patient_context_required, version, DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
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
			&navigationVisible, &patientContextRequired, &menu.Version, &menu.CreatedAt, &menu.UpdatedAt,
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
	result, err := tx.ExecContext(ctx, `INSERT INTO project_business_application_menus(
		project_id, application_id, parent_menu_id, node_type, menu_key, title, path,
		component_key, icon_key, group_name, permission_module, permission_mask, order_num,
		enabled, navigation_visible, patient_context_required
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		copied.ProjectID, copied.ApplicationID, parentValue, copied.NodeType, copied.Key,
		copied.Title, applicationMenuPathValue(copied), copied.ComponentKey, copied.IconKey,
		copied.GroupName, copied.PermissionModule, copied.PermissionMask, copied.OrderNum,
		copied.Enabled, copied.NavigationVisible, copied.PatientContextRequired)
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

// ListBusinessApplications 查询业务应用，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListBusinessApplications(ctx context.Context, projectID int64, includeDisabled bool) ([]model.BusinessApplication, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("application center database is unavailable")
	}
	applicationWhere := "project_id=?"
	menuWhere := "menu.project_id=?"
	if !includeDisabled {
		applicationWhere += " AND enabled=1"
		menuWhere += ` AND menu.enabled=1 AND (
			menu.parent_menu_id IS NULL OR EXISTS (
				SELECT 1 FROM project_business_application_menus parent
				WHERE parent.menu_id=menu.parent_menu_id
				  AND parent.project_id=menu.project_id
				  AND parent.application_id=menu.application_id
				  AND parent.enabled=1
			)
		)`
	}
	rows, err := s.db.QueryContext(ctx, `SELECT application_id, project_id, application_key, name,
		short_name, description, icon_key, color, soft_color, order_num, enabled,
		default_path, version, DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_applications WHERE `+applicationWhere+`
		ORDER BY order_num, application_id`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list business applications: %w", err)
	}
	defer rows.Close()
	applications := make([]model.BusinessApplication, 0)
	byID := make(map[int64]int)
	for rows.Next() {
		var application model.BusinessApplication
		var enabled int
		if err := rows.Scan(
			&application.ID, &application.ProjectID, &application.Key, &application.Name,
			&application.ShortName, &application.Description, &application.IconKey,
			&application.Color, &application.SoftColor, &application.OrderNum, &enabled,
			&application.DefaultPath, &application.Version, &application.CreatedAt, &application.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan business application: %w", err)
		}
		application.Enabled = enabled == 1
		application.Menus = make([]model.BusinessApplicationMenu, 0)
		applications = append(applications, application)
		byID[application.ID] = len(applications) - 1
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate business applications: %w", err)
	}
	if len(applications) == 0 {
		return applications, nil
	}

	menuRows, err := s.db.QueryContext(ctx, `SELECT menu_id, project_id, application_id, parent_menu_id,
		node_type, menu_key, title, COALESCE(path, ''), component_key, icon_key, group_name,
		permission_module, permission_mask, order_num,
		enabled, navigation_visible, patient_context_required, version,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_application_menus menu WHERE `+menuWhere+`
		ORDER BY application_id, order_num, menu_id`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list business application menus: %w", err)
	}
	defer menuRows.Close()
	type menuLocation struct{ applicationIndex, menuIndex int }
	menuLocations := make(map[int64]menuLocation)
	for menuRows.Next() {
		var menu model.BusinessApplicationMenu
		var enabled, navigationVisible, patientContextRequired int
		var parentMenuID sql.NullInt64
		if err := menuRows.Scan(
			&menu.ID, &menu.ProjectID, &menu.ApplicationID, &parentMenuID, &menu.NodeType,
			&menu.Key, &menu.Title,
			&menu.Path, &menu.ComponentKey, &menu.IconKey, &menu.GroupName,
			&menu.PermissionModule, &menu.PermissionMask, &menu.OrderNum, &enabled, &navigationVisible,
			&patientContextRequired, &menu.Version,
			&menu.CreatedAt, &menu.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan business application menu: %w", err)
		}
		menu.Enabled = enabled == 1
		menu.NavigationVisible = navigationVisible == 1
		menu.PatientContextRequired = patientContextRequired == 1
		menu.ParentMenuID = nullableInt64Pointer(parentMenuID)
		menu.ButtonPermissions = make([]model.BusinessApplicationMenuButtonPermission, 0)
		if index, exists := byID[menu.ApplicationID]; exists {
			applications[index].Menus = append(applications[index].Menus, menu)
			menuLocations[menu.ID] = menuLocation{applicationIndex: index, menuIndex: len(applications[index].Menus) - 1}
		}
	}
	if err := menuRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate business application menus: %w", err)
	}
	buttonRows, err := s.db.QueryContext(ctx, `SELECT button_id, menu_id, button_code, button_name,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_application_menu_buttons
		WHERE project_id=? ORDER BY menu_id, button_id`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list business application menu buttons: %w", err)
	}
	defer buttonRows.Close()
	for buttonRows.Next() {
		var button model.BusinessApplicationMenuButtonPermission
		var menuID int64
		if err := buttonRows.Scan(&button.ID, &menuID, &button.Code, &button.Name, &button.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan business application menu button: %w", err)
		}
		if location, exists := menuLocations[menuID]; exists {
			menu := &applications[location.applicationIndex].Menus[location.menuIndex]
			menu.ButtonPermissions = append(menu.ButtonPermissions, button)
		}
	}
	if err := buttonRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate business application menu buttons: %w", err)
	}
	return applications, nil
}

// CreateBusinessApplication 创建业务应用，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateBusinessApplication(ctx context.Context, application model.BusinessApplication) (model.BusinessApplication, error) {
	result, err := s.db.ExecContext(ctx, `INSERT INTO project_business_applications(
		project_id, application_key, name, short_name, description, icon_key, color,
		soft_color, order_num, enabled, default_path
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		application.ProjectID, application.Key, application.Name, application.ShortName,
		application.Description, application.IconKey, application.Color, application.SoftColor,
		application.OrderNum, application.Enabled, application.DefaultPath)
	if err != nil {
		return model.BusinessApplication{}, fmt.Errorf("create business application: %w", err)
	}
	application.ID, err = result.LastInsertId()
	if err != nil {
		return model.BusinessApplication{}, fmt.Errorf("read business application id: %w", err)
	}
	return s.businessApplicationByID(ctx, application.ProjectID, application.ID)
}

// UpdateBusinessApplication 更新业务应用，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateBusinessApplication(ctx context.Context, application model.BusinessApplication) (model.BusinessApplication, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE project_business_applications SET
		name=?, short_name=?, description=?, icon_key=?, color=?, soft_color=?, order_num=?,
		enabled=?, default_path=?, version=version+1
		WHERE application_id=? AND project_id=? AND version=?`,
		application.Name, application.ShortName, application.Description, application.IconKey,
		application.Color, application.SoftColor, application.OrderNum, application.Enabled,
		application.DefaultPath, application.ID, application.ProjectID, application.Version)
	if err != nil {
		return model.BusinessApplication{}, fmt.Errorf("update business application: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return model.BusinessApplication{}, err
	}
	if affected == 0 {
		return model.BusinessApplication{}, ErrConflict
	}
	return s.businessApplicationByID(ctx, application.ProjectID, application.ID)
}

// DeleteBusinessApplication 删除业务应用，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteBusinessApplication(ctx context.Context, projectID, applicationID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE button FROM project_business_application_menu_buttons button
		JOIN project_business_application_menus menu ON menu.menu_id=button.menu_id AND menu.project_id=button.project_id
		WHERE menu.project_id=? AND menu.application_id=?`, projectID, applicationID); err != nil {
		return fmt.Errorf("delete business application menu buttons: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_business_application_menus WHERE project_id=? AND application_id=?`, projectID, applicationID); err != nil {
		return fmt.Errorf("delete business application menus: %w", err)
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM project_business_applications WHERE project_id=? AND application_id=?`, projectID, applicationID)
	if err != nil {
		return fmt.Errorf("delete business application: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// CreateBusinessApplicationMenu 创建业务应用菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateBusinessApplicationMenu(ctx context.Context, menu model.BusinessApplicationMenu) (model.BusinessApplicationMenu, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	defer tx.Rollback()
	if err := ensureBusinessApplicationProjectTx(ctx, tx, menu.ProjectID, menu.ApplicationID); err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	if err := prepareBusinessApplicationMenuParent(ctx, tx, &menu); err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO project_business_application_menus(
		project_id, application_id, parent_menu_id, node_type, menu_key, title, path,
		component_key, icon_key, group_name, permission_module, permission_mask, order_num,
		enabled, navigation_visible, patient_context_required
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, menu.ProjectID, menu.ApplicationID,
		applicationMenuParentValue(menu), menu.NodeType, menu.Key, menu.Title, applicationMenuPathValue(menu),
		menu.ComponentKey, menu.IconKey, menu.GroupName, menu.PermissionModule, menu.PermissionMask,
		menu.OrderNum, menu.Enabled, menu.NavigationVisible,
		menu.PatientContextRequired)
	if err != nil {
		return model.BusinessApplicationMenu{}, fmt.Errorf("create business application menu: %w", err)
	}
	menu.ID, err = result.LastInsertId()
	if err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	if err := appendBusinessApplicationMenuButtons(ctx, tx, menu, true); err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	return s.businessApplicationMenuByID(ctx, menu.ProjectID, menu.ApplicationID, menu.ID)
}

// UpdateBusinessApplicationMenu 更新业务应用菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateBusinessApplicationMenu(ctx context.Context, menu model.BusinessApplicationMenu) (model.BusinessApplicationMenu, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	defer tx.Rollback()
	var currentNodeType string
	if err := tx.QueryRowContext(ctx, `SELECT node_type FROM project_business_application_menus
		WHERE menu_id=? AND application_id=? AND project_id=? FOR UPDATE`, menu.ID, menu.ApplicationID, menu.ProjectID).Scan(&currentNodeType); errors.Is(err, sql.ErrNoRows) {
		return model.BusinessApplicationMenu{}, ErrNotFound
	} else if err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	if currentNodeType != menu.NodeType {
		return model.BusinessApplicationMenu{}, ErrApplicationMenuNodeTypeImmutable
	}
	if err := prepareBusinessApplicationMenuParent(ctx, tx, &menu); err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE project_business_application_menus SET
		parent_menu_id=?, title=?, path=?, component_key=?, icon_key=?, group_name=?,
		permission_module=?, permission_mask=?, order_num=?, enabled=?, navigation_visible=?,
		patient_context_required=?, version=version+1
		WHERE menu_id=? AND application_id=? AND project_id=? AND version=?`,
		applicationMenuParentValue(menu), menu.Title, applicationMenuPathValue(menu), menu.ComponentKey,
		menu.IconKey, menu.GroupName, menu.PermissionModule, menu.PermissionMask,
		menu.OrderNum, menu.Enabled, menu.NavigationVisible,
		menu.PatientContextRequired, menu.ID, menu.ApplicationID, menu.ProjectID, menu.Version)
	if err != nil {
		return model.BusinessApplicationMenu{}, fmt.Errorf("update business application menu: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	if affected == 0 {
		return model.BusinessApplicationMenu{}, ErrConflict
	}
	if menu.NodeType == model.BusinessApplicationMenuNodeDirectory {
		if _, err := tx.ExecContext(ctx, `UPDATE project_business_application_menus
			SET group_name=? WHERE project_id=? AND application_id=? AND parent_menu_id=?`,
			menu.Title, menu.ProjectID, menu.ApplicationID, menu.ID); err != nil {
			return model.BusinessApplicationMenu{}, fmt.Errorf("rename business application menu directory: %w", err)
		}
	}
	if err := appendBusinessApplicationMenuButtons(ctx, tx, menu, false); err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	return s.businessApplicationMenuByID(ctx, menu.ProjectID, menu.ApplicationID, menu.ID)
}

// ReorderBusinessApplicationMenus 调整顺序业务应用菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ReorderBusinessApplicationMenus(ctx context.Context, projectID, applicationID int64, items []model.BusinessApplicationMenuReorderItem) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ensureBusinessApplicationProjectTx(ctx, tx, projectID, applicationID); err != nil {
		return err
	}
	type storedMenu struct {
		nodeType string
		title    string
		version  int64
	}
	rows, err := tx.QueryContext(ctx, `SELECT menu_id, node_type, title, version
		FROM project_business_application_menus
		WHERE project_id=? AND application_id=? FOR UPDATE`, projectID, applicationID)
	if err != nil {
		return fmt.Errorf("lock business application menus: %w", err)
	}
	menus := make(map[int64]storedMenu)
	for rows.Next() {
		var id int64
		var menu storedMenu
		if err := rows.Scan(&id, &menu.nodeType, &menu.title, &menu.version); err != nil {
			rows.Close()
			return err
		}
		menus[id] = menu
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	seen := make(map[int64]bool, len(items))
	for _, item := range items {
		if seen[item.MenuID] {
			return fmt.Errorf("duplicate menu id %d", item.MenuID)
		}
		seen[item.MenuID] = true
		current, exists := menus[item.MenuID]
		if !exists {
			return ErrNotFound
		}
		if current.version != item.Version {
			return ErrConflict
		}
		if current.nodeType == model.BusinessApplicationMenuNodeDirectory && item.ParentMenuID != nil {
			return ErrApplicationMenuNodeTypeImmutable
		}
		if item.ParentMenuID != nil {
			parent, exists := menus[*item.ParentMenuID]
			if !exists || parent.nodeType != model.BusinessApplicationMenuNodeDirectory || *item.ParentMenuID == item.MenuID {
				return ErrNotFound
			}
		}
	}
	for _, item := range items {
		groupName := ""
		if item.ParentMenuID != nil {
			groupName = menus[*item.ParentMenuID].title
		}
		result, err := tx.ExecContext(ctx, `UPDATE project_business_application_menus SET
			parent_menu_id=?, group_name=?, order_num=?, version=version+1
			WHERE project_id=? AND application_id=? AND menu_id=? AND version=?`,
			nullableInt64Value(item.ParentMenuID), groupName, item.OrderNum,
			projectID, applicationID, item.MenuID, item.Version)
		if err != nil {
			return fmt.Errorf("reorder business application menu: %w", err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return ErrConflict
		}
	}
	return tx.Commit()
}

// DeleteBusinessApplicationMenu 删除业务应用菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteBusinessApplicationMenu(ctx context.Context, projectID, applicationID, menuID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var childCount int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_business_application_menus
		WHERE project_id=? AND application_id=? AND parent_menu_id=?`, projectID, applicationID, menuID).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return ErrApplicationMenuDirectoryNotEmpty
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_business_application_menu_buttons
		WHERE project_id=? AND menu_id=?`, projectID, menuID); err != nil {
		return fmt.Errorf("delete business application menu buttons: %w", err)
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM project_business_application_menus
		WHERE project_id=? AND application_id=? AND menu_id=?`, projectID, applicationID, menuID)
	if err != nil {
		return fmt.Errorf("delete business application menu: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// businessApplicationByID 执行业务应用标识，并保持调用方约定的输入、输出和错误边界。
func (s *Store) businessApplicationByID(ctx context.Context, projectID, applicationID int64) (model.BusinessApplication, error) {
	row := s.db.QueryRowContext(ctx, `SELECT application_id, project_id, application_key, name,
		short_name, description, icon_key, color, soft_color, order_num, enabled,
		default_path, version, DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_applications WHERE project_id=? AND application_id=?`, projectID, applicationID)
	var application model.BusinessApplication
	var enabled int
	err := row.Scan(&application.ID, &application.ProjectID, &application.Key, &application.Name,
		&application.ShortName, &application.Description, &application.IconKey, &application.Color,
		&application.SoftColor, &application.OrderNum, &enabled, &application.DefaultPath,
		&application.Version, &application.CreatedAt, &application.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.BusinessApplication{}, ErrNotFound
	}
	if err != nil {
		return model.BusinessApplication{}, err
	}
	application.Enabled = enabled == 1
	application.Menus = make([]model.BusinessApplicationMenu, 0)
	return application, nil
}

// businessApplicationMenuByID 执行业务应用菜单标识，并保持调用方约定的输入、输出和错误边界。
func (s *Store) businessApplicationMenuByID(ctx context.Context, projectID, applicationID, menuID int64) (model.BusinessApplicationMenu, error) {
	row := s.db.QueryRowContext(ctx, `SELECT menu_id, project_id, application_id, parent_menu_id,
		node_type, menu_key, title, COALESCE(path, ''), component_key, icon_key, group_name,
		permission_module, permission_mask, order_num,
		enabled, navigation_visible, patient_context_required, version,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_application_menus
		WHERE project_id=? AND application_id=? AND menu_id=?`, projectID, applicationID, menuID)
	var menu model.BusinessApplicationMenu
	var enabled, navigationVisible, patientContextRequired int
	var parentMenuID sql.NullInt64
	err := row.Scan(&menu.ID, &menu.ProjectID, &menu.ApplicationID, &parentMenuID,
		&menu.NodeType, &menu.Key, &menu.Title,
		&menu.Path, &menu.ComponentKey, &menu.IconKey, &menu.GroupName,
		&menu.PermissionModule, &menu.PermissionMask, &menu.OrderNum, &enabled, &navigationVisible,
		&patientContextRequired, &menu.Version,
		&menu.CreatedAt, &menu.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.BusinessApplicationMenu{}, ErrNotFound
	}
	if err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	menu.Enabled = enabled == 1
	menu.NavigationVisible = navigationVisible == 1
	menu.PatientContextRequired = patientContextRequired == 1
	menu.ParentMenuID = nullableInt64Pointer(parentMenuID)
	menu.ButtonPermissions, err = s.businessApplicationMenuButtons(ctx, projectID, menuID)
	if err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	return menu, nil
}

// ensureBusinessApplicationProject 确保业务应用，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ensureBusinessApplicationProject(ctx context.Context, projectID, applicationID int64) error {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM project_business_applications
		WHERE project_id=? AND application_id=?`, projectID, applicationID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ensureBusinessApplicationProjectTx 确保业务应用；该函数在调用方提供的事务中运行，由调用方统一决定提交或回滚。
func ensureBusinessApplicationProjectTx(ctx context.Context, tx *sql.Tx, projectID, applicationID int64) error {
	var exists int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM project_business_applications
		WHERE project_id=? AND application_id=?`, projectID, applicationID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// prepareBusinessApplicationMenuParent 准备业务应用菜单，并保持调用方约定的输入、输出和错误边界。
func prepareBusinessApplicationMenuParent(ctx context.Context, tx *sql.Tx, menu *model.BusinessApplicationMenu) error {
	if menu.NodeType == model.BusinessApplicationMenuNodeDirectory {
		menu.ParentMenuID = nil
		menu.GroupName = ""
		return nil
	}
	if menu.ParentMenuID == nil {
		return nil
	}
	var title string
	err := tx.QueryRowContext(ctx, `SELECT title FROM project_business_application_menus
		WHERE project_id=? AND application_id=? AND menu_id=? AND node_type=?`,
		menu.ProjectID, menu.ApplicationID, *menu.ParentMenuID, model.BusinessApplicationMenuNodeDirectory).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	menu.GroupName = title
	return nil
}

// appendBusinessApplicationMenuButtons 追加业务应用菜单，并保持调用方约定的输入、输出和错误边界。
func appendBusinessApplicationMenuButtons(ctx context.Context, tx *sql.Tx, menu model.BusinessApplicationMenu, creating bool) error {
	type storedButton struct {
		id   int64
		code string
		name string
	}
	byID := make(map[int64]storedButton)
	byCode := make(map[string]storedButton)
	if !creating {
		rows, err := tx.QueryContext(ctx, `SELECT button_id, button_code, button_name
			FROM project_business_application_menu_buttons
			WHERE project_id=? AND menu_id=? FOR UPDATE`, menu.ProjectID, menu.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var button storedButton
			if err := rows.Scan(&button.id, &button.code, &button.name); err != nil {
				return err
			}
			byID[button.id] = button
			byCode[button.code] = button
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	for _, input := range menu.ButtonPermissions {
		code := strings.TrimSpace(input.Code)
		name := strings.TrimSpace(input.Name)
		if input.ID > 0 {
			stored, exists := byID[input.ID]
			if !exists || stored.code != code || stored.name != name {
				return ErrApplicationMenuButtonImmutable
			}
			continue
		}
		if stored, exists := byCode[code]; exists {
			if stored.name != name {
				return ErrApplicationMenuButtonImmutable
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO project_business_application_menu_buttons(
			project_id, menu_id, button_code, button_name
		) VALUES (?, ?, ?, ?)`, menu.ProjectID, menu.ID, code, name); err != nil {
			return fmt.Errorf("create business application menu button: %w", err)
		}
		byCode[code] = storedButton{code: code, name: name}
	}
	return nil
}

// businessApplicationMenuButtons 执行业务应用菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) businessApplicationMenuButtons(ctx context.Context, projectID, menuID int64) ([]model.BusinessApplicationMenuButtonPermission, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT button_id, button_code, button_name,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_application_menu_buttons
		WHERE project_id=? AND menu_id=? ORDER BY button_id`, projectID, menuID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	buttons := make([]model.BusinessApplicationMenuButtonPermission, 0)
	for rows.Next() {
		var button model.BusinessApplicationMenuButtonPermission
		if err := rows.Scan(&button.ID, &button.Code, &button.Name, &button.CreatedAt); err != nil {
			return nil, err
		}
		buttons = append(buttons, button)
	}
	return buttons, rows.Err()
}

// nullableInt64Pointer 把有效的 SQL 可空整数复制为独立指针，无效值返回 nil。
func nullableInt64Pointer(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	result := value.Int64
	return &result
}

// applicationMenuPathValue 执行应用菜单，并保持调用方约定的输入、输出和错误边界。
func applicationMenuPathValue(menu model.BusinessApplicationMenu) any {
	if menu.NodeType == model.BusinessApplicationMenuNodeDirectory {
		return nil
	}
	return menu.Path
}

// applicationMenuParentValue 执行应用菜单，并保持调用方约定的输入、输出和错误边界。
func applicationMenuParentValue(menu model.BusinessApplicationMenu) any {
	return nullableInt64Value(menu.ParentMenuID)
}

// nullableInt64Value 把可选整数指针转换为数据库参数，空指针对应 NULL。
func nullableInt64Value(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}
