// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：store.go
// 功能说明：负责存储相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/model"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Authenticate 按账号或工号读取用户，拒绝停用账号和密码校验失败请求，成功后加载完整角色、权限及数据范围。
func (s *Store) Authenticate(ctx context.Context, login, password string) (model.User, error) {
	user, err := s.UserByLogin(ctx, login)
	if err != nil {
		return model.User{}, err
	}
	if user.Status == "1" || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return model.User{}, errors.New("invalid credentials")
	}
	return s.enrichUser(ctx, user)
}

// UserByLogin 执行用户登录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UserByLogin(ctx context.Context, login string) (model.User, error) {
	login = strings.TrimSpace(strings.TrimSuffix(login, "_sso"))
	row := s.db.QueryRowContext(ctx, `SELECT u.user_id, u.user_name, u.employee_no, u.password_hash, u.real_name, u.nick_name, u.dept_id, COALESCE(d.dept_name,''), COALESCE(u.phonenumber,''), COALESCE(u.email,''), COALESCE(u.avatar,''), COALESCE(u.sex,'0'), u.status, COALESCE(u.hospital_code,''), COALESCE(u.hospital_rdn,''), COALESCE(u.hospital_name,''), u.create_time FROM users u LEFT JOIN departments d ON d.dept_id=u.dept_id WHERE u.user_name=? OR u.employee_no=? LIMIT 1`, login, login)
	return scanUser(row)
}

// UserByID 执行用户标识，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UserByID(ctx context.Context, id int64) (model.User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT u.user_id, u.user_name, u.employee_no, u.password_hash, u.real_name, u.nick_name, u.dept_id, COALESCE(d.dept_name,''), COALESCE(u.phonenumber,''), COALESCE(u.email,''), COALESCE(u.avatar,''), COALESCE(u.sex,'0'), u.status, COALESCE(u.hospital_code,''), COALESCE(u.hospital_rdn,''), COALESCE(u.hospital_name,''), u.create_time FROM users u LEFT JOIN departments d ON d.dept_id=u.dept_id WHERE u.user_id=?`, id)
	return scanUser(row)
}

// enrichUser 执行用户，并保持调用方约定的输入、输出和错误边界。
func (s *Store) enrichUser(ctx context.Context, user model.User) (model.User, error) {
	user.Roles = nil
	user.Permissions = nil
	user.ProjectRoles = make(map[int64][]string)
	user.ProjectPermissions = make(map[int64][]string)
	user.ProjectAdmins = make(map[int64]bool)
	user.ProjectMenuGrants = make(map[int64]map[int64]uint64)
	user.ProjectRoleIDs = make(map[int64][]int64)
	user.ProjectDataScopes = make(map[int64][]model.DataScopeGrant)
	user.ProjectRoleGrants = make(map[int64][]model.ProjectRoleGrant)
	// roleGrantIndex 逐角色授权明细索引（二期）：合并字段无法按当前院区
	// 拆分，session 过滤与 introspection 透传以逐角色明细为准。
	roleGrantIndex := make(map[int64]map[int64]*model.ProjectRoleGrant)
	roleGrantFor := func(projectID, roleID int64) *model.ProjectRoleGrant {
		byRole := roleGrantIndex[projectID]
		if byRole == nil {
			byRole = make(map[int64]*model.ProjectRoleGrant)
			roleGrantIndex[projectID] = byRole
		}
		grant := byRole[roleID]
		if grant == nil {
			grant = &model.ProjectRoleGrant{RoleID: roleID}
			byRole[roleID] = grant
		}
		return grant
	}
	activeRoleWhere := `ur.user_id=? AND r.status='0' AND (r.valid_from IS NULL OR r.valid_from<=NOW()) AND (r.valid_until IS NULL OR r.valid_until>NOW()) AND (ur.valid_from IS NULL OR ur.valid_from<=NOW()) AND (ur.valid_until IS NULL OR ur.valid_until>NOW())`
	rows, err := s.db.QueryContext(ctx, `SELECT r.role_id, r.project_id, r.role_key, r.is_admin, r.can_delegate, COALESCE(p.permission_code,'') FROM roles r JOIN user_roles ur ON ur.role_id=r.role_id LEFT JOIN role_permissions rp ON rp.role_id=r.role_id LEFT JOIN permissions p ON p.permission_id=rp.permission_id WHERE `+activeRoleWhere+` ORDER BY r.project_id, r.role_id, p.permission_id`, user.ID)
	if err != nil {
		return user, err
	}
	defer rows.Close()
	for rows.Next() {
		var roleID, projectID int64
		var role, permission string
		var isAdmin, canDelegate bool
		if err := rows.Scan(&roleID, &projectID, &role, &isAdmin, &canDelegate, &permission); err != nil {
			return user, err
		}
		if isAdmin {
			user.ProjectAdmins[projectID] = true
		}
		roleGrant := roleGrantFor(projectID, roleID)
		roleGrant.Key = role
		roleGrant.IsAdmin = isAdmin
		roleGrant.CanDelegate = canDelegate
		if permission != "" && !slices.Contains(roleGrant.Permissions, permission) {
			roleGrant.Permissions = append(roleGrant.Permissions, permission)
		}
		if !slices.Contains(user.ProjectRoles[projectID], role) {
			user.ProjectRoles[projectID] = append(user.ProjectRoles[projectID], role)
		}
		if !slices.Contains(user.ProjectRoleIDs[projectID], roleID) {
			user.ProjectRoleIDs[projectID] = append(user.ProjectRoleIDs[projectID], roleID)
		}
		if canDelegate && !slices.Contains(user.ProjectPermissions[projectID], "project:roles:*") {
			user.ProjectPermissions[projectID] = append(user.ProjectPermissions[projectID], "project:roles:*")
		}
		if projectID == 0 && !slices.Contains(user.Roles, role) {
			user.Roles = append(user.Roles, role)
		}
		if permission != "" && projectID == 0 {
			if !slices.Contains(user.ProjectPermissions[projectID], permission) {
				user.ProjectPermissions[projectID] = append(user.ProjectPermissions[projectID], permission)
			}
			if projectID == 0 && !slices.Contains(user.Permissions, permission) {
				user.Permissions = append(user.Permissions, permission)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return user, err
	}
	if err := rows.Close(); err != nil {
		return user, err
	}

	grantRows, err := s.db.QueryContext(ctx, `SELECT r.project_id, r.role_id, rmp.menu_id, rmp.permission_mask, pm.menu_type, COALESCE(pm.module_code,''), COALESCE(pm.custom_action,'') FROM roles r JOIN user_roles ur ON ur.role_id=r.role_id JOIN role_menu_permissions rmp ON rmp.role_id=r.role_id JOIN project_menus pm ON pm.menu_id=rmp.menu_id AND pm.project_id=r.project_id WHERE `+activeRoleWhere+` AND pm.status='0' AND (rmp.valid_from IS NULL OR rmp.valid_from<=NOW()) AND (rmp.valid_until IS NULL OR rmp.valid_until>NOW()) ORDER BY r.project_id, rmp.menu_id`, user.ID)
	if err != nil {
		return user, err
	}
	defer grantRows.Close()
	for grantRows.Next() {
		var projectID, roleID, menuID int64
		var mask uint64
		var menuType, moduleCode, customAction string
		if err := grantRows.Scan(&projectID, &roleID, &menuID, &mask, &menuType, &moduleCode, &customAction); err != nil {
			return user, err
		}
		if user.ProjectMenuGrants[projectID] == nil {
			user.ProjectMenuGrants[projectID] = make(map[int64]uint64)
		}
		user.ProjectMenuGrants[projectID][menuID] |= mask
		roleGrant := roleGrantFor(projectID, roleID)
		if roleGrant.MenuGrants == nil {
			roleGrant.MenuGrants = make(map[int64]uint64)
		}
		roleGrant.MenuGrants[menuID] |= mask
		actionCode := authz.PermissionMaskCode(mask)
		if strings.EqualFold(menuType, "F") {
			actionCode = authz.NormalizeBusinessCode(customAction)
		}
		if moduleCode != "" && actionCode != "" {
			permission := authz.BusinessCode(projectID, moduleCode, actionCode)
			if !slices.Contains(user.ProjectPermissions[projectID], permission) {
				user.ProjectPermissions[projectID] = append(user.ProjectPermissions[projectID], permission)
			}
		}
	}
	if err := grantRows.Err(); err != nil {
		return user, err
	}
	if err := grantRows.Close(); err != nil {
		return user, err
	}

	scopeRows, err := s.db.QueryContext(ctx, `SELECT r.project_id, r.role_id, r.data_scope, rd.dept_id FROM roles r JOIN user_roles ur ON ur.role_id=r.role_id LEFT JOIN role_departments rd ON rd.role_id=r.role_id WHERE `+activeRoleWhere+` ORDER BY r.project_id, r.role_id, rd.dept_id`, user.ID)
	if err != nil {
		return user, err
	}
	type scopeKey struct {
		projectID int64
		roleID    int64
		scope     string
	}
	scopeDepartments := make(map[scopeKey][]int64)
	for scopeRows.Next() {
		var key scopeKey
		var departmentID sql.NullInt64
		if err := scopeRows.Scan(&key.projectID, &key.roleID, &key.scope, &departmentID); err != nil {
			scopeRows.Close()
			return user, err
		}
		if _, exists := scopeDepartments[key]; !exists {
			scopeDepartments[key] = nil
		}
		if departmentID.Valid {
			scopeDepartments[key] = append(scopeDepartments[key], departmentID.Int64)
		}
	}
	if err := scopeRows.Close(); err != nil {
		return user, err
	}
	// 二期角色院区限定：批量加载用户全部角色的院区集合（迁移 089 未跑
	// 降级为空集合 = 通用），填入逐角色明细与数据范围授权。
	allRoleIDs := make([]int64, 0)
	for _, roleIDs := range user.ProjectRoleIDs {
		allRoleIDs = append(allRoleIDs, roleIDs...)
	}
	roleCampuses := make(map[int64][]int64)
	if len(allRoleIDs) > 0 {
		roleCampuses = s.loadCampusLinkMap(ctx, roleCampusLinks, allRoleIDs)
	}
	for projectID, byRole := range roleGrantIndex {
		grants := make([]model.ProjectRoleGrant, 0, len(byRole))
		for _, roleID := range user.ProjectRoleIDs[projectID] {
			grant := byRole[roleID]
			if grant == nil {
				continue
			}
			grant.CampusIDs = roleCampuses[roleID]
			grants = append(grants, *grant)
		}
		user.ProjectRoleGrants[projectID] = grants
	}
	for key, departmentIDs := range scopeDepartments {
		if key.scope == "DEPARTMENT_TREE" {
			departmentIDs, err = s.expandDepartmentIDs(ctx, key.projectID, departmentIDs)
			if err != nil {
				return user, err
			}
		}
		user.ProjectDataScopes[key.projectID] = append(user.ProjectDataScopes[key.projectID], model.DataScopeGrant{RoleID: key.roleID, Scope: key.scope, DepartmentIDs: departmentIDs, CampusIDs: roleCampuses[key.roleID]})
	}
	if len(user.Roles) == 0 && len(user.ProjectRoles) == 0 && user.Username == "admin" {
		user.Roles = []string{"admin"}
		user.ProjectRoles[0] = []string{"admin"}
		user.ProjectAdmins[0] = true
	}
	for projectID := range user.ProjectAdmins {
		permission := "project:*:*"
		if projectID == 0 {
			permission = "*:*:*"
		}
		if !slices.Contains(user.ProjectPermissions[projectID], permission) {
			user.ProjectPermissions[projectID] = append(user.ProjectPermissions[projectID], permission)
		}
		if projectID > 0 {
			// 管理员 ALL 范围的院区限定 = 其管理员角色院区集合并集；
			// 任一管理员角色通用（空集合）则 ALL 全部院区生效。
			user.ProjectDataScopes[projectID] = []model.DataScopeGrant{{Scope: "ALL", CampusIDs: adminScopeCampusIDs(user.ProjectRoleGrants[projectID])}}
		}
	}
	if user.ProjectAdmins[0] || slices.Contains(user.Roles, "admin") {
		user.Permissions = []string{"*:*:*"}
		user.ProjectPermissions[0] = []string{"*:*:*"}
	}
	s.attachUserCampuses(ctx, &user)
	return user, nil
}

// CreateToken 创建令牌，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateToken(ctx context.Context, userID int64, ttl time.Duration) (model.Token, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return model.Token{}, err
	}
	token := model.Token{Value: hex.EncodeToString(bytes), UserID: userID, ExpiresAt: time.Now().Add(ttl)}
	_, err := s.db.ExecContext(ctx, `INSERT INTO auth_tokens(token, user_id, expires_at) VALUES (?, ?, ?)`, token.Value, token.UserID, token.ExpiresAt)
	return token, err
}

// CreateTokenSession persists a caller-issued session identifier. JWT access
// tokens carry this value as jti so logout and password changes can revoke a
// token without storing the full signed token.
func (s *Store) CreateTokenSession(ctx context.Context, userID int64, sessionID string, expiresAt time.Time) error {
	sessionID = strings.TrimSpace(sessionID)
	if userID <= 0 || sessionID == "" || len(sessionID) > 128 || !expiresAt.After(time.Now()) {
		return errors.New("invalid auth session")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO auth_tokens(token, user_id, expires_at) VALUES (?, ?, ?)`, sessionID, userID, expiresAt)
	return err
}

// TokenUser 执行令牌用户，并保持调用方约定的输入、输出和错误边界。
func (s *Store) TokenUser(ctx context.Context, value string) (identity.Principal, error) {
	var userID int64
	if err := s.db.QueryRowContext(ctx, `SELECT user_id FROM auth_tokens WHERE token=? AND expires_at > NOW()`, value).Scan(&userID); err != nil {
		return identity.Principal{}, err
	}
	user, err := s.UserByID(ctx, userID)
	if err != nil {
		return identity.Principal{}, err
	}
	enriched, err := s.enrichUser(ctx, user)
	if err != nil {
		return identity.Principal{}, err
	}
	return model.PrincipalFromUser(enriched), nil
}

// RevokeToken 执行令牌，并保持调用方约定的输入、输出和错误边界。
func (s *Store) RevokeToken(ctx context.Context, value string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM auth_tokens WHERE token=?`, value)
	return err
}

// scanUser 扫描并转换用户，并保持调用方约定的输入、输出和错误边界。
func scanUser(row interface{ Scan(...any) error }) (model.User, error) {
	var user model.User
	err := row.Scan(&user.ID, &user.Username, &user.EmployeeNo, &user.PasswordHash, &user.RealName, &user.NickName, &user.DeptID, &user.DeptName, &user.Phone, &user.Email, &user.Avatar, &user.Sex, &user.Status, &user.HospitalCode, &user.HospitalRDN, &user.HospitalName, &user.CreatedAt)
	return user, err
}
