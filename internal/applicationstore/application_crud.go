package applicationstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/model"
	"errors"
	"fmt"
)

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
		enabled, navigation_visible, patient_context_required, `+applicationMenuLayoutExpr(ctx, s.db)+`, version,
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
			&patientContextRequired, &menu.Layout, &menu.Version,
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
