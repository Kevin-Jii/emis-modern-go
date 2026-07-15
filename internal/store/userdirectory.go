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

// ListProjectUsers implements userdirectory.Repository using active project
// role assignments. Only non-sensitive selector fields are returned.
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

// ListProjectUserRoles implements userdirectory.Repository and returns active
// role keys only from the requested project and employee.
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
