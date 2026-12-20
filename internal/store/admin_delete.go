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
	"errors"
)

// DeleteAdminResource 删除资源，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteAdminResource(ctx context.Context, resource string, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if resource == "dictionaries" || resource == "dictionary-items" || resource == "files" || resource == "configs" {
		if err := ensurePlatformResourceVisible(ctx, tx, resource, id, nil); err != nil {
			return err
		}
	}
	if resource == "dictionaries" {
		var dictType string
		if err := tx.QueryRowContext(ctx, `SELECT dict_type FROM dict_types WHERE dict_id=? FOR UPDATE`, id).Scan(&dictType); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if err := deleteDictDataByTypeScoped(ctx, tx, id, dictType); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM dict_types WHERE dict_id=?`, id)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil {
			return err
		} else if affected == 0 {
			return ErrNotFound
		}
		if err := s.syncProjectDictionaryProjection(ctx, tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	if resource == "dictionary-items" {
		result, err := tx.ExecContext(ctx, `DELETE FROM dict_data WHERE dict_code=?`, id)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil {
			return err
		} else if affected == 0 {
			return ErrNotFound
		}
		if err := s.syncProjectDictionaryProjection(ctx, tx); err != nil {
			return err
		}
		return tx.Commit()
	}
	// 一期院区关联清理：删院区清用户归属与菜单适用院区，删用户清其归属；
	// 迁移 088 未跑时表不存在，忽略降级。
	if resource == "campuses" {
		if err := deleteCampusScopeLinks(ctx, tx, id); err != nil {
			return err
		}
	}
	if resource == "users" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM user_campuses WHERE user_id=?`, id); err != nil && !isMissingTableError(err) {
			return err
		}
	}
	// 二期院区关联清理：删角色/部门清其院区限定，迁移 089 未跑忽略降级。
	if resource == "roles" {
		if err := deleteCampusLinks(ctx, tx, roleCampusLinks, id); err != nil {
			return err
		}
	}
	if resource == "departments" {
		if err := deleteCampusLinks(ctx, tx, departmentCampusLinks, id); err != nil {
			return err
		}
	}
	queries := map[string][]string{
		"campuses":    {`DELETE FROM campus_projects WHERE campus_id=?`, `DELETE FROM campuses WHERE campus_id=?`},
		"users":       {`DELETE FROM user_roles WHERE user_id=?`, `DELETE FROM users WHERE user_id=?`},
		"roles":       {`DELETE FROM role_menu_permissions WHERE role_id=?`, `DELETE FROM role_departments WHERE role_id=?`, `DELETE FROM role_permissions WHERE role_id=?`, `DELETE FROM user_roles WHERE role_id=?`, `DELETE FROM roles WHERE role_id=?`},
		"departments": {`DELETE FROM departments WHERE dept_id=?`},
		"files":       {`DELETE FROM files WHERE file_id=?`},
		"configs":     {`DELETE FROM configs WHERE config_id=?`},
	}
	statements, ok := queries[resource]
	if !ok {
		return errors.New("resource is read-only or unsupported")
	}
	for _, query := range statements {
		if _, err := tx.ExecContext(ctx, query, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteMedication 删除药品，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteMedication(ctx context.Context, projectID, medicationID int64) error {
	if err := ensurePlatformRowVisible(ctx, s.db, "medications", medicationID, projectID, true); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM medications WHERE project_id=? AND medication_id=?`, projectID, medicationID)
	if err != nil {
		return err
	}
	if affected, err := result.RowsAffected(); err != nil {
		return err
	} else if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteRole 删除角色，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteRole(ctx context.Context, projectID, id int64) error {
	var childCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM roles WHERE project_id=? AND parent_role_id=?`, projectID, id).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return errors.New("role still has delegated child roles")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := deleteCampusLinks(ctx, tx, roleCampusLinks, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM role_delegations WHERE (grantor_role_id=? OR grantee_role_id=?) AND project_id=?`, id, id, projectID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE rmp FROM role_menu_permissions rmp JOIN roles r ON r.role_id=rmp.role_id WHERE r.role_id=? AND r.project_id=?`, id, projectID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE rd FROM role_departments rd JOIN roles r ON r.role_id=rd.role_id WHERE r.role_id=? AND r.project_id=?`, id, projectID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE rp FROM role_permissions rp JOIN roles r ON r.role_id=rp.role_id WHERE r.role_id=? AND r.project_id=?`, id, projectID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE ur FROM user_roles ur JOIN roles r ON r.role_id=ur.role_id WHERE r.role_id=? AND r.project_id=?`, id, projectID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM roles WHERE role_id=? AND project_id=?`, id, projectID)
	if err != nil {
		return err
	}
	if affected, err := result.RowsAffected(); err != nil {
		return err
	} else if affected == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// DeleteDepartment 删除部门，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteDepartment(ctx context.Context, projectID, id int64) error {
	var childCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM departments WHERE project_id=? AND parent_id=?`, projectID, id).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return errors.New("当前部门仍有下级部门，请先调整或删除下级部门")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := deleteCampusLinks(ctx, tx, departmentCampusLinks, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE rd FROM role_departments rd JOIN departments d ON d.dept_id=rd.dept_id WHERE d.dept_id=? AND d.project_id=?`, id, projectID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM departments WHERE dept_id=? AND project_id=?`, id, projectID)
	if err != nil {
		return err
	}
	if affected, err := result.RowsAffected(); err != nil {
		return err
	} else if affected == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}
