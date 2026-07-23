package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"emis-unified-go/internal/model"
)

func (s *Store) ListBusinessApplications(ctx context.Context, projectID int64, includeDisabled bool) ([]model.BusinessApplication, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("application center database is unavailable")
	}
	applicationWhere := "project_id=?"
	menuWhere := "project_id=?"
	if !includeDisabled {
		applicationWhere += " AND enabled=1"
		menuWhere += " AND enabled=1"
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

	menuRows, err := s.db.QueryContext(ctx, `SELECT menu_id, project_id, application_id, menu_key,
		title, path, component_key, icon_key, group_name, permission_module, order_num,
		enabled, navigation_visible, patient_context_required, version,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_application_menus WHERE `+menuWhere+`
		ORDER BY application_id, order_num, menu_id`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list business application menus: %w", err)
	}
	defer menuRows.Close()
	for menuRows.Next() {
		var menu model.BusinessApplicationMenu
		var enabled, navigationVisible, patientContextRequired int
		if err := menuRows.Scan(
			&menu.ID, &menu.ProjectID, &menu.ApplicationID, &menu.Key, &menu.Title,
			&menu.Path, &menu.ComponentKey, &menu.IconKey, &menu.GroupName,
			&menu.PermissionModule, &menu.OrderNum, &enabled, &navigationVisible,
			&patientContextRequired, &menu.Version,
			&menu.CreatedAt, &menu.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan business application menu: %w", err)
		}
		menu.Enabled = enabled == 1
		menu.NavigationVisible = navigationVisible == 1
		menu.PatientContextRequired = patientContextRequired == 1
		if index, exists := byID[menu.ApplicationID]; exists {
			applications[index].Menus = append(applications[index].Menus, menu)
		}
	}
	if err := menuRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate business application menus: %w", err)
	}
	return applications, nil
}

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

func (s *Store) DeleteBusinessApplication(ctx context.Context, projectID, applicationID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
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

func (s *Store) CreateBusinessApplicationMenu(ctx context.Context, menu model.BusinessApplicationMenu) (model.BusinessApplicationMenu, error) {
	if err := s.ensureBusinessApplicationProject(ctx, menu.ProjectID, menu.ApplicationID); err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO project_business_application_menus(
		project_id, application_id, menu_key, title, path, component_key, icon_key,
		group_name, permission_module, order_num, enabled, navigation_visible,
		patient_context_required
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, menu.ProjectID, menu.ApplicationID,
		menu.Key, menu.Title, menu.Path, menu.ComponentKey, menu.IconKey, menu.GroupName,
		menu.PermissionModule, menu.OrderNum, menu.Enabled, menu.NavigationVisible,
		menu.PatientContextRequired)
	if err != nil {
		return model.BusinessApplicationMenu{}, fmt.Errorf("create business application menu: %w", err)
	}
	menu.ID, err = result.LastInsertId()
	if err != nil {
		return model.BusinessApplicationMenu{}, err
	}
	return s.businessApplicationMenuByID(ctx, menu.ProjectID, menu.ApplicationID, menu.ID)
}

func (s *Store) UpdateBusinessApplicationMenu(ctx context.Context, menu model.BusinessApplicationMenu) (model.BusinessApplicationMenu, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE project_business_application_menus SET
		title=?, path=?, component_key=?, icon_key=?, group_name=?, permission_module=?,
		order_num=?, enabled=?, navigation_visible=?, patient_context_required=?, version=version+1
		WHERE menu_id=? AND application_id=? AND project_id=? AND version=?`,
		menu.Title, menu.Path, menu.ComponentKey, menu.IconKey, menu.GroupName,
		menu.PermissionModule, menu.OrderNum, menu.Enabled, menu.NavigationVisible,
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
	return s.businessApplicationMenuByID(ctx, menu.ProjectID, menu.ApplicationID, menu.ID)
}

func (s *Store) DeleteBusinessApplicationMenu(ctx context.Context, projectID, applicationID, menuID int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM project_business_application_menus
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
	return nil
}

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

func (s *Store) businessApplicationMenuByID(ctx context.Context, projectID, applicationID, menuID int64) (model.BusinessApplicationMenu, error) {
	row := s.db.QueryRowContext(ctx, `SELECT menu_id, project_id, application_id, menu_key,
		title, path, component_key, icon_key, group_name, permission_module, order_num,
		enabled, navigation_visible, patient_context_required, version,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM project_business_application_menus
		WHERE project_id=? AND application_id=? AND menu_id=?`, projectID, applicationID, menuID)
	var menu model.BusinessApplicationMenu
	var enabled, navigationVisible, patientContextRequired int
	err := row.Scan(&menu.ID, &menu.ProjectID, &menu.ApplicationID, &menu.Key, &menu.Title,
		&menu.Path, &menu.ComponentKey, &menu.IconKey, &menu.GroupName,
		&menu.PermissionModule, &menu.OrderNum, &enabled, &navigationVisible,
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
	return menu, nil
}

func (s *Store) ensureBusinessApplicationProject(ctx context.Context, projectID, applicationID int64) error {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM project_business_applications
		WHERE project_id=? AND application_id=?`, projectID, applicationID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
