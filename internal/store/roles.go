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
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type adminUserValues struct {
	projectID    int64
	departmentID int64
	employeeNo   string
	realName     string
	roleIDs      []int64
}

// normalizedAdminUserValues 执行用户，并保持调用方约定的输入、输出和错误边界。
func (s *Store) normalizedAdminUserValues(ctx context.Context, values map[string]string) (adminUserValues, error) {
	result := adminUserValues{
		projectID:    intValue(values["projectId"]),
		departmentID: intValue(values["deptId"]),
		employeeNo:   strings.TrimSpace(values["employeeNo"]),
		realName:     strings.TrimSpace(values["realName"]),
	}
	if result.projectID <= 0 {
		return result, errors.New("project is required")
	}
	if result.employeeNo == "" {
		return result, errors.New("工号不能为空")
	}
	if result.realName == "" {
		return result, errors.New("姓名不能为空")
	}
	if result.departmentID <= 0 {
		return result, errors.New("请选择部门")
	}
	var departmentExists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM departments WHERE dept_id=? AND project_id=? AND status='0' LIMIT 1`, result.departmentID, result.projectID).Scan(&departmentExists); err != nil {
		return result, errors.New("所选部门不存在或已停用")
	}

	seen := make(map[int64]bool)
	for value := range strings.SplitSeq(values["roleIds"], ",") {
		roleID := intValue(strings.TrimSpace(value))
		if roleID <= 0 || seen[roleID] {
			continue
		}
		var roleExists int
		if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM roles WHERE role_id=? AND project_id=? AND status='0' LIMIT 1`, roleID, result.projectID).Scan(&roleExists); err != nil {
			return result, errors.New("所选角色不存在或已停用")
		}
		seen[roleID] = true
		result.roleIDs = append(result.roleIDs, roleID)
	}
	if len(result.roleIDs) == 0 {
		return result, errors.New("请至少选择一个角色")
	}
	return result, nil
}

// syncUserRoles 在调用方事务中同步指定项目的用户角色。
func syncUserRoles(ctx context.Context, executor sqlExecutor, userID, projectID int64, roleIDs []int64) error {
	if _, err := executor.ExecContext(ctx, `DELETE ur FROM user_roles ur JOIN roles r ON r.role_id=ur.role_id WHERE ur.user_id=? AND r.project_id=?`, userID, projectID); err != nil {
		return err
	}
	for _, roleID := range roleIDs {
		if _, err := executor.ExecContext(ctx, `INSERT INTO user_roles(user_id, role_id) VALUES (?, ?)`, userID, roleID); err != nil {
			return err
		}
	}
	return nil
}

// UpdateUserProjectRoles 只同步指定项目的角色，不修改共享平台账号的全局身份字段。
func (s *Store) UpdateUserProjectRoles(ctx context.Context, userID, projectID int64, roleIDs []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := syncUserRoles(ctx, tx, userID, projectID, roleIDs); err != nil {
		return err
	}
	return tx.Commit()
}

// UserInProject 判断用户是否通过角色归属于指定项目。
func (s *Store) UserInProject(ctx context.Context, userID, projectID int64) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM user_roles ur JOIN roles r ON r.role_id=ur.role_id WHERE ur.user_id=? AND r.project_id=? LIMIT 1`, userID, projectID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// RemoveUserFromProject 只移除指定项目角色，不删除平台账号及其他项目身份。
func (s *Store) RemoveUserFromProject(ctx context.Context, userID, projectID int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE ur FROM user_roles ur JOIN roles r ON r.role_id=ur.role_id WHERE ur.user_id=? AND r.project_id=?`, userID, projectID)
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

// syncCampusProjects 同步项目，并保持调用方约定的输入、输出和错误边界。
func syncCampusProjects(ctx context.Context, executor sqlExecutor, campusID int64, encoded string) error {
	if _, err := executor.ExecContext(ctx, `DELETE FROM campus_projects WHERE campus_id=?`, campusID); err != nil {
		return err
	}
	seen := make(map[int64]bool)
	for item := range strings.SplitSeq(encoded, ",") {
		projectID := intValue(item)
		if projectID <= 0 || seen[projectID] {
			continue
		}
		seen[projectID] = true
		var exists int
		if err := executor.QueryRowContext(ctx, `SELECT 1 FROM projects WHERE project_id=? LIMIT 1`, projectID).Scan(&exists); err != nil {
			return ErrNotFound
		}
		if _, err := executor.ExecContext(ctx, `INSERT INTO campus_projects(campus_id, project_id) VALUES (?, ?)`, campusID, projectID); err != nil {
			return err
		}
	}
	return nil
}

// syncRoleMenuGrants 同步角色菜单，并保持调用方约定的输入、输出和错误边界。
func syncRoleMenuGrants(ctx context.Context, executor sqlExecutor, roleID, projectID int64, encoded string, administrator bool, validFrom, validUntil any) error {
	if _, err := executor.ExecContext(ctx, `DELETE FROM role_menu_permissions WHERE role_id=?`, roleID); err != nil {
		return err
	}
	if administrator || strings.TrimSpace(encoded) == "" {
		return nil
	}
	for item := range strings.SplitSeq(encoded, ",") {
		parts := strings.Split(strings.TrimSpace(item), "|")
		if len(parts) != 2 {
			return errors.New("invalid menu permission grant")
		}
		menuID := intValue(parts[0])
		mask, err := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 64)
		if err != nil || menuID <= 0 {
			return errors.New("invalid menu permission mask")
		}
		var menuType string
		if err := executor.QueryRowContext(ctx, `SELECT menu_type FROM project_menus WHERE menu_id=? AND project_id=? AND status='0'`, menuID, projectID).Scan(&menuType); err != nil {
			return ErrNotFound
		}
		if strings.EqualFold(menuType, "F") {
			mask = 0
		} else if strings.EqualFold(menuType, "M") {
			mask = 0
		} else if mask&^authz.StandardPermissionMask != 0 {
			return errors.New("permission mask contains undefined bits")
		}
		if _, err := executor.ExecContext(ctx, `INSERT INTO role_menu_permissions(role_id, menu_id, permission_mask, valid_from, valid_until) VALUES (?, ?, ?, ?, ?)`, roleID, menuID, mask, validFrom, validUntil); err != nil {
			return err
		}
	}
	return nil
}

// syncRoleDelegation 同步角色，并保持调用方约定的输入、输出和错误边界。
func syncRoleDelegation(ctx context.Context, executor sqlExecutor, roleID, projectID, parentRoleID int64, validFrom, validUntil any) error {
	if _, err := executor.ExecContext(ctx, `DELETE FROM role_delegations WHERE grantee_role_id=? AND project_id=?`, roleID, projectID); err != nil {
		return err
	}
	if parentRoleID <= 0 {
		return nil
	}
	_, err := executor.ExecContext(ctx, `INSERT INTO role_delegations(project_id, grantor_role_id, grantee_role_id, can_manage_roles, valid_from, valid_until, status) VALUES (?, ?, ?, 1, ?, ?, '0')`, projectID, parentRoleID, roleID, validFrom, validUntil)
	return err
}

// roleLevelForParent 执行角色，并保持调用方约定的输入、输出和错误边界。
func (s *Store) roleLevelForParent(ctx context.Context, projectID, parentRoleID int64, administrator bool) (int, error) {
	if administrator {
		return 0, nil
	}
	if parentRoleID <= 0 {
		return 1, nil
	}
	var level int
	var canDelegate, isAdmin bool
	if err := s.db.QueryRowContext(ctx, `SELECT role_level, can_delegate, is_admin FROM roles WHERE role_id=? AND project_id=? AND status='0' AND (valid_from IS NULL OR valid_from<=NOW()) AND (valid_until IS NULL OR valid_until>NOW())`, parentRoleID, projectID).Scan(&level, &canDelegate, &isAdmin); err != nil {
		return 0, ErrNotFound
	}
	if !canDelegate && !isAdmin {
		return 0, errors.New("parent role cannot delegate permissions")
	}
	return level + 1, nil
}

// roleParentCreatesCycle 执行角色新增，并保持调用方约定的输入、输出和错误边界。
func (s *Store) roleParentCreatesCycle(ctx context.Context, projectID, roleID, parentRoleID int64) (bool, error) {
	visited := make(map[int64]bool)
	for parentRoleID > 0 {
		if parentRoleID == roleID {
			return true, nil
		}
		if visited[parentRoleID] {
			return true, nil
		}
		visited[parentRoleID] = true
		var nextParentID int64
		if err := s.db.QueryRowContext(ctx, `SELECT parent_role_id FROM roles WHERE role_id=? AND project_id=?`, parentRoleID, projectID).Scan(&nextParentID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, ErrNotFound
			}
			return false, err
		}
		parentRoleID = nextParentID
	}
	return false, nil
}

// normalizedDataScope 执行数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func normalizedDataScope(value string, administrator bool) (string, error) {
	if administrator {
		return "ALL", nil
	}
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		value = "DEPARTMENT"
	}
	switch value {
	case "ALL", "DEPARTMENT_TREE", "DEPARTMENT", "CUSTOM", "SELF":
		return value, nil
	default:
		return "", errors.New("invalid data scope")
	}
}

type roleValidityNode struct {
	id, parentID          int64
	validFrom, validUntil string
}

func roleValidityContains(parentFromValue, parentUntilValue, childFromValue, childUntilValue string) error {
	parentFrom, err := parsePolicyTime(parentFromValue)
	if err != nil {
		return err
	}
	parentUntil, err := parsePolicyTime(parentUntilValue)
	if err != nil {
		return err
	}
	childFrom, err := parsePolicyTime(childFromValue)
	if err != nil {
		return err
	}
	childUntil, err := parsePolicyTime(childUntilValue)
	if err != nil {
		return err
	}
	if parentFrom != nil && (childFrom == nil || childFrom.Before(*parentFrom)) {
		return errors.New("role validity cannot exclude an existing delegated child")
	}
	if parentUntil != nil && (childUntil == nil || childUntil.After(*parentUntil)) {
		return errors.New("role validity cannot exclude an existing delegated child")
	}
	return nil
}

func roleDescendantValidityError(roleID int64, parentFrom, parentUntil string, roles []roleValidityNode) error {
	children := make(map[int64][]roleValidityNode)
	for _, role := range roles {
		children[role.parentID] = append(children[role.parentID], role)
	}
	queue := append([]roleValidityNode(nil), children[roleID]...)
	for len(queue) > 0 {
		child := queue[0]
		queue = queue[1:]
		if err := roleValidityContains(parentFrom, parentUntil, child.validFrom, child.validUntil); err != nil {
			return err
		}
		queue = append(queue, children[child.id]...)
	}
	return nil
}

func validateExistingRoleDescendantValidity(ctx context.Context, tx *sql.Tx, projectID, roleID int64, validFrom, validUntil string) error {
	rows, err := tx.QueryContext(ctx, `SELECT role_id, parent_role_id, COALESCE(DATE_FORMAT(valid_from, '%Y-%m-%dT%H:%i'), ''), COALESCE(DATE_FORMAT(valid_until, '%Y-%m-%dT%H:%i'), '') FROM roles WHERE project_id=? FOR UPDATE`, projectID)
	if err != nil {
		return err
	}
	defer rows.Close()
	roles := make([]roleValidityNode, 0)
	for rows.Next() {
		var role roleValidityNode
		if err := rows.Scan(&role.id, &role.parentID, &role.validFrom, &role.validUntil); err != nil {
			return err
		}
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return roleDescendantValidityError(roleID, validFrom, validUntil, roles)
}

// normalizedTimeRange 解析角色生效与失效时间，校验失效时间严格晚于生效时间，并转换为数据库可写入值。
func normalizedTimeRange(fromValue, untilValue string) (any, any, error) {
	from, err := parsePolicyTime(fromValue)
	if err != nil {
		return nil, nil, err
	}
	until, err := parsePolicyTime(untilValue)
	if err != nil {
		return nil, nil, err
	}
	if from != nil && until != nil && !until.After(*from) {
		return nil, nil, errors.New("valid until must be after valid from")
	}
	var fromResult, untilResult any
	if from != nil {
		fromResult = from.Format("2006-01-02 15:04:05")
	}
	if until != nil {
		untilResult = until.Format("2006-01-02 15:04:05")
	}
	return fromResult, untilResult, nil
}

// parsePolicyTime 兼容分钟和秒精度的本地时间格式，空值表示不限制，其他格式返回策略校验错误。
func parsePolicyTime(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02 15:04", "2006-01-02 15:04:05"} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return &parsed, nil
		}
	}
	return nil, errors.New("invalid time policy")
}

// syncRoleDepartments 同步角色部门，并保持调用方约定的输入、输出和错误边界。
func syncRoleDepartments(ctx context.Context, executor sqlExecutor, roleID, projectID int64, encoded string, administrator bool) error {
	if _, err := executor.ExecContext(ctx, `DELETE FROM role_departments WHERE role_id=?`, roleID); err != nil {
		return err
	}
	if administrator || strings.TrimSpace(encoded) == "" {
		return nil
	}
	for item := range strings.SplitSeq(encoded, ",") {
		deptID := intValue(item)
		if deptID <= 0 {
			continue
		}
		var exists int
		if err := executor.QueryRowContext(ctx, `SELECT 1 FROM departments WHERE dept_id=? AND project_id=? AND status='0'`, deptID, projectID).Scan(&exists); err != nil {
			return ErrNotFound
		}
		bindingCode := fmt.Sprintf("%d:%d", deptID, roleID)
		if _, err := executor.ExecContext(ctx, `INSERT INTO role_departments(role_id, dept_id, binding_code) VALUES (?, ?, ?)`, roleID, deptID, bindingCode); err != nil {
			return err
		}
	}
	return nil
}

// RoleMenuGrants 执行角色菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) RoleMenuGrants(ctx context.Context, projectID, roleID int64) (map[int64]uint64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rmp.menu_id, rmp.permission_mask FROM role_menu_permissions rmp JOIN roles r ON r.role_id=rmp.role_id WHERE rmp.role_id=? AND r.project_id=?`, roleID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := make(map[int64]uint64)
	for rows.Next() {
		var menuID int64
		var mask uint64
		if err := rows.Scan(&menuID, &mask); err != nil {
			return nil, err
		}
		grants[menuID] = mask
	}
	return grants, rows.Err()
}

// RoleDepartmentIDs 执行角色部门，并保持调用方约定的输入、输出和错误边界。
func (s *Store) RoleDepartmentIDs(ctx context.Context, projectID, roleID int64) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT rd.dept_id FROM role_departments rd JOIN roles r ON r.role_id=rd.role_id JOIN departments d ON d.dept_id=rd.dept_id AND d.project_id=r.project_id WHERE rd.role_id=? AND r.project_id=?`, roleID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	departmentIDs := make(map[int64]bool)
	for rows.Next() {
		var departmentID int64
		if err := rows.Scan(&departmentID); err != nil {
			return nil, err
		}
		departmentIDs[departmentID] = true
	}
	return departmentIDs, rows.Err()
}

// ListRoles 查询角色（含二期院区限定 CampusIDs，空集合 = 通用角色）。
func (s *Store) ListRoles(ctx context.Context, projectID int64) ([]model.Role, error) {
	roles, err := storehelper.QueryRows(ctx, s.db, `SELECT role_id, project_id, parent_role_id, role_name, role_key, is_admin, role_level, can_delegate, data_scope, COALESCE(DATE_FORMAT(valid_from, '%Y-%m-%dT%H:%i'), ''), COALESCE(DATE_FORMAT(valid_until, '%Y-%m-%dT%H:%i'), ''), status, COALESCE(remark,'') FROM roles WHERE project_id=? ORDER BY role_level, role_id`, func(rows *sql.Rows) (model.Role, error) {
		var role model.Role
		err := rows.Scan(&role.ID, &role.ProjectID, &role.ParentRoleID, &role.Name, &role.Key, &role.IsAdmin, &role.RoleLevel, &role.CanDelegate, &role.DataScope, &role.ValidFrom, &role.ValidUntil, &role.Status, &role.Remark)
		return role, err
	}, projectID)
	if err != nil {
		return nil, err
	}
	s.attachRoleCampuses(ctx, roles)
	return roles, nil
}

// DelegatableRoles 执行角色，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DelegatableRoles(ctx context.Context, user model.User, projectID int64) ([]model.Role, error) {
	roles, err := s.ListRoles(ctx, projectID)
	if err != nil {
		return nil, err
	}
	administrator := user.ProjectAdmins[0] || user.ProjectAdmins[projectID]
	reachable, err := s.delegatedRoleIDs(ctx, user, projectID)
	if err != nil && !administrator {
		return nil, err
	}
	filtered := make([]model.Role, 0)
	for _, role := range roles {
		if (role.CanDelegate || role.IsAdmin) && roleCurrentlyActive(role) && (administrator || reachable[role.ID]) {
			filtered = append(filtered, role)
		}
	}
	return filtered, nil
}

// ManageableRoles 返回当前操作者委托链内可编辑或删除的角色，不包含操作者自身角色。
func (s *Store) ManageableRoles(ctx context.Context, user model.User, projectID int64) ([]model.Role, error) {
	roles, err := s.ListRoles(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if user.ProjectAdmins[0] {
		return roles, nil
	}
	if user.ProjectAdmins[projectID] {
		return rolesManageableByProjectAdministrator(roles), nil
	}
	reachable, err := s.delegatedRoleIDs(ctx, user, projectID)
	if err != nil {
		return nil, err
	}
	own := make(map[int64]bool, len(user.ProjectRoleIDs[projectID]))
	for _, roleID := range user.ProjectRoleIDs[projectID] {
		own[roleID] = true
	}
	filtered := make([]model.Role, 0, len(roles))
	for _, role := range roles {
		if reachable[role.ID] && !own[role.ID] {
			filtered = append(filtered, role)
		}
	}
	return filtered, nil
}

func rolesManageableByProjectAdministrator(roles []model.Role) []model.Role {
	filtered := make([]model.Role, 0, len(roles))
	for _, role := range roles {
		if !role.IsAdmin {
			filtered = append(filtered, role)
		}
	}
	return filtered
}

// AssignableRoles 返回当前操作者可以分配给用户的有效项目角色。
func (s *Store) AssignableRoles(ctx context.Context, user model.User, projectID int64) ([]model.Role, error) {
	roles, err := s.ListRoles(ctx, projectID)
	if err != nil {
		return nil, err
	}
	administrator := user.ProjectAdmins[0] || user.ProjectAdmins[projectID]
	var reachable map[int64]bool
	if !administrator {
		reachable, err = s.delegatedRoleIDs(ctx, user, projectID)
		if err != nil {
			return nil, err
		}
	}
	own := make(map[int64]bool, len(user.ProjectRoleIDs[projectID]))
	for _, roleID := range user.ProjectRoleIDs[projectID] {
		own[roleID] = true
	}
	return filterAssignableRoles(roles, administrator, reachable, own), nil
}

// filterAssignableRoles 过滤停用、失效、委托链外及操作者自身角色，防止用户授权提权。
func filterAssignableRoles(roles []model.Role, administrator bool, reachable, own map[int64]bool) []model.Role {
	filtered := make([]model.Role, 0, len(roles))
	for _, role := range roles {
		if roleCurrentlyActive(role) && (administrator || (reachable[role.ID] && !own[role.ID])) {
			filtered = append(filtered, role)
		}
	}
	return filtered
}

// roleCurrentlyActive 执行角色有效，并保持调用方约定的输入、输出和错误边界。
func roleCurrentlyActive(role model.Role) bool {
	if role.Status != "0" {
		return false
	}
	now := time.Now()
	if validFrom, _ := parsePolicyTime(role.ValidFrom); validFrom != nil && validFrom.After(now) {
		return false
	}
	if validUntil, _ := parsePolicyTime(role.ValidUntil); validUntil != nil && !validUntil.After(now) {
		return false
	}
	return true
}

// CanManageRole 判断是否可以角色，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CanManageRole(ctx context.Context, user model.User, projectID, targetRoleID int64) (bool, error) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true, nil
	}
	reachable, err := s.delegatedRoleIDs(ctx, user, projectID)
	if err != nil {
		return false, err
	}
	return targetRoleID > 0 && reachable[targetRoleID] && !slices.Contains(user.ProjectRoleIDs[projectID], targetRoleID), nil
}

// CanDelegateFromRole 判断是否可以角色，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CanDelegateFromRole(ctx context.Context, user model.User, projectID, parentRoleID int64) (bool, error) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true, nil
	}
	reachable, err := s.delegatedRoleIDs(ctx, user, projectID)
	if err != nil {
		return false, err
	}
	return parentRoleID > 0 && reachable[parentRoleID], nil
}

// delegatedRoleIDs 执行角色，并保持调用方约定的输入、输出和错误边界。
func (s *Store) delegatedRoleIDs(ctx context.Context, user model.User, projectID int64) (map[int64]bool, error) {
	reachable := make(map[int64]bool)
	queue := append([]int64(nil), user.ProjectRoleIDs[projectID]...)
	rows, err := s.db.QueryContext(ctx, `SELECT grantor_role_id, grantee_role_id FROM role_delegations WHERE project_id=? AND status='0' AND can_manage_roles=1 AND (valid_from IS NULL OR valid_from<=NOW()) AND (valid_until IS NULL OR valid_until>NOW())`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	children := make(map[int64][]int64)
	for rows.Next() {
		var grantorRoleID, granteeRoleID int64
		if err := rows.Scan(&grantorRoleID, &granteeRoleID); err != nil {
			return nil, err
		}
		children[grantorRoleID] = append(children[grantorRoleID], granteeRoleID)
	}
	for len(queue) > 0 {
		roleID := queue[0]
		queue = queue[1:]
		if reachable[roleID] {
			continue
		}
		reachable[roleID] = true
		queue = append(queue, children[roleID]...)
	}
	return reachable, rows.Err()
}

// ValidateDelegatedRolePolicy 校验角色，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ValidateDelegatedRolePolicy(ctx context.Context, user model.User, projectID int64, values map[string]string) error {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return nil
	}
	parentRoleID := intValue(values["parentRoleId"])
	if err := s.validateDelegatedTimeRange(ctx, projectID, parentRoleID, values["validFrom"], values["validUntil"]); err != nil {
		return err
	}
	for item := range strings.SplitSeq(values["menuGrants"], ",") {
		parts := strings.Split(strings.TrimSpace(item), "|")
		if len(parts) != 2 {
			return errors.New("invalid delegated menu grant")
		}
		menuID := intValue(parts[0])
		mask, err := strconv.ParseUint(parts[1], 10, 64)
		if err != nil {
			return errors.New("invalid delegated permission mask")
		}
		actorMask, selected := user.ProjectMenuGrants[projectID][menuID]
		if !selected || mask&^actorMask != 0 {
			return errors.New("cannot delegate permissions that the current role does not own")
		}
	}
	dataScope, err := normalizedDataScope(values["dataScope"], false)
	if err != nil {
		return err
	}
	if dataScope == "ALL" {
		return errors.New("only campus administrators can delegate all-row access")
	}
	if dataScope == "SELF" {
		return nil
	}
	departmentIDs := make([]int64, 0)
	for departmentValue := range strings.SplitSeq(values["departmentIds"], ",") {
		if departmentID := intValue(departmentValue); departmentID > 0 {
			departmentIDs = append(departmentIDs, departmentID)
		}
	}
	if dataScope == "DEPARTMENT_TREE" {
		if !canDelegateDepartmentTree(user, projectID) {
			return errors.New("cannot delegate department-tree access without owning a tree scope")
		}
		expanded, expandErr := s.expandDepartmentIDs(ctx, projectID, departmentIDs)
		if expandErr != nil {
			return expandErr
		}
		return validateDelegatedDepartmentTreeIDs(user, projectID, expanded)
	}
	return validateDelegatedDepartmentIDs(user, projectID, departmentIDs)
}

func canDelegateDepartmentTree(user model.User, projectID int64) bool {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	for _, grant := range user.ProjectDataScopes[projectID] {
		if grant.Scope == "ALL" || grant.Scope == "DEPARTMENT_TREE" {
			return true
		}
	}
	return false
}

func validateDelegatedDepartmentTreeIDs(user model.User, projectID int64, departmentIDs []int64) error {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return nil
	}
	allowed := make(map[int64]bool)
	for _, grant := range user.ProjectDataScopes[projectID] {
		if grant.Scope == "ALL" {
			return nil
		}
		if grant.Scope == "DEPARTMENT_TREE" {
			for _, departmentID := range grant.DepartmentIDs {
				allowed[departmentID] = true
			}
		}
	}
	for _, departmentID := range departmentIDs {
		if !allowed[departmentID] {
			return errors.New("cannot delegate department-tree access outside an owned tree scope")
		}
	}
	return nil
}

func validateDelegatedDepartmentIDs(user model.User, projectID int64, departmentIDs []int64) error {
	for _, departmentID := range departmentIDs {
		if !authz.CanAccessRow(user, projectID, departmentID, 0) {
			return errors.New("cannot delegate departments outside the current row scope")
		}
	}
	return nil
}

// validateDelegatedTimeRange 保证子角色的生效时间不早于父角色，且失效时间不晚于父角色或无限延长。
func (s *Store) validateDelegatedTimeRange(ctx context.Context, projectID, parentRoleID int64, fromValue, untilValue string) error {
	var parentFromValue, parentUntilValue string
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(DATE_FORMAT(valid_from, '%Y-%m-%dT%H:%i'), ''), COALESCE(DATE_FORMAT(valid_until, '%Y-%m-%dT%H:%i'), '') FROM roles WHERE role_id=? AND project_id=?`, parentRoleID, projectID).Scan(&parentFromValue, &parentUntilValue); err != nil {
		return ErrNotFound
	}
	childFrom, err := parsePolicyTime(fromValue)
	if err != nil {
		return err
	}
	childUntil, err := parsePolicyTime(untilValue)
	if err != nil {
		return err
	}
	parentFrom, _ := parsePolicyTime(parentFromValue)
	parentUntil, _ := parsePolicyTime(parentUntilValue)
	if parentFrom != nil && (childFrom == nil || childFrom.Before(*parentFrom)) {
		return errors.New("delegated role cannot start before its parent role")
	}
	if parentUntil != nil && (childUntil == nil || childUntil.After(*parentUntil)) {
		return errors.New("delegated role cannot outlive its parent role")
	}
	return nil
}
