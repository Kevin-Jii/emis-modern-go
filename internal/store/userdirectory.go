// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：userdirectory.go
// 功能说明：负责存储相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"fmt"

	"emis-unified-go/internal/userdirectory"
)

const activeProjectUserWhere = `u.status='0' AND r.status='0'
	AND (r.valid_from IS NULL OR r.valid_from<=NOW())
	AND (r.valid_until IS NULL OR r.valid_until>NOW())
	AND (ur.valid_from IS NULL OR ur.valid_from<=NOW())
	AND (ur.valid_until IS NULL OR ur.valid_until>NOW())`

// ListProjectUsers 查询用户，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListProjectUsers(ctx context.Context, projectID int64, searchText string, limit int) ([]userdirectory.User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT
		u.user_id, u.employee_no, u.user_name, u.real_name, u.dept_id, COALESCE(d.dept_name, '')
		FROM users u
		JOIN user_roles ur ON ur.user_id=u.user_id
		JOIN roles r ON r.role_id=ur.role_id AND r.project_id=?
		LEFT JOIN departments d ON d.dept_id=u.dept_id AND d.project_id=r.project_id
		WHERE `+activeProjectUserWhere+`
		AND (?='' OR LOCATE(?, u.employee_no)>0 OR LOCATE(?, u.user_name)>0 OR LOCATE(?, u.real_name)>0)
		ORDER BY u.real_name, u.employee_no
		LIMIT ?`, projectID, searchText, searchText, searchText, searchText, limit)
	if err != nil {
		return nil, fmt.Errorf("list project users: %w", err)
	}
	defer rows.Close()
	users := make([]userdirectory.User, 0)
	for rows.Next() {
		var user userdirectory.User
		if err := rows.Scan(&user.UserID, &user.EmployeeNo, &user.UserName, &user.RealName, &user.DepartmentID, &user.DepartmentName); err != nil {
			return nil, fmt.Errorf("scan project user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project users: %w", err)
	}
	return users, nil
}

// ListProjectUserRoles 查询用户角色，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListProjectUserRoles(ctx context.Context, projectID int64, employeeNo string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT r.role_key
		FROM users u
		JOIN user_roles ur ON ur.user_id=u.user_id
		JOIN roles r ON r.role_id=ur.role_id AND r.project_id=?
		WHERE `+activeProjectUserWhere+` AND u.employee_no=?
		ORDER BY r.role_level, r.role_id`, projectID, employeeNo)
	if err != nil {
		return nil, fmt.Errorf("list project user roles: %w", err)
	}
	defer rows.Close()
	roles := make([]string, 0)
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, fmt.Errorf("scan project user role: %w", err)
		}
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project user roles: %w", err)
	}
	return roles, nil
}
