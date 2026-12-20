package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/model"
)

// 三级模型一期（docs/campus-model-plan.md）：用户院区归属 user_campuses 与
// 菜单适用院区 project_menu_campuses。兼容口径：用户无归属 = 不收窄，
// 菜单无适用院区 = 全部院区适用；迁移 088 未跑（表不存在）时读取降级为空集合，
// 不阻断登录与菜单查询，显式写入院区集合则照常报错提示先跑迁移。
// 二期（迁移 089）：角色院区限定 role_campuses 与部门院区限定
// department_campuses，空集合 = 通用（全部院区生效），口径同一期。

// UserCampusAssignment 是单个用户的院区归属集合与默认院区。
type UserCampusAssignment struct {
	CampusIDs       []int64
	DefaultCampusID int64
}

// isMissingTableError 判断错误是否为表不存在（迁移未跑），用于一期兼容降级。
func isMissingTableError(err error) bool {
	if err == nil {
		return false
	}
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1146 {
		return true
	}
	message := err.Error()
	return strings.Contains(message, "doesn't exist") || strings.Contains(message, "Unknown table")
}

// normalizeCampusIDs 去重并剔除非正值，保持首次出现顺序。
func normalizeCampusIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	normalized := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		normalized = append(normalized, id)
	}
	return normalized
}

// parseCampusIDList 解析逗号分隔的院区 ID 集合（管理端 payload 形态）。
// 空串返回空集合；含非数字或非正值时报错，避免静默丢弃配置。
func parseCampusIDList(encoded string) ([]int64, error) {
	ids := make([]int64, 0)
	for item := range strings.SplitSeq(encoded, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		id, err := strconv.ParseInt(item, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("院区 ID 无效: %s", item)
		}
		ids = append(ids, id)
	}
	return normalizeCampusIDs(ids), nil
}

// validateCampusIDsExist 校验院区集合中的每个院区都存在（不要求启用，
// 允许先配置后启用）。
func validateCampusIDsExist(ctx context.Context, executor sqlExecutor, campusIDs []int64) error {
	for _, campusID := range campusIDs {
		var exists int
		if err := executor.QueryRowContext(ctx, `SELECT 1 FROM campuses WHERE campus_id=? LIMIT 1`, campusID).Scan(&exists); err != nil {
			return fmt.Errorf("院区不存在: %d", campusID)
		}
	}
	return nil
}

// normalizedUserCampusAssignment 校验并规整用户院区归属：默认院区必须在集合内；
// 未指定默认且集合非空时取第一个；集合为空时默认必须为 0。
func normalizedUserCampusAssignment(campusIDs []int64, defaultCampusID int64) ([]int64, int64, error) {
	campusIDs = normalizeCampusIDs(campusIDs)
	if len(campusIDs) == 0 {
		if defaultCampusID != 0 {
			return nil, 0, errors.New("默认院区必须在院区归属集合内")
		}
		return campusIDs, 0, nil
	}
	if defaultCampusID == 0 {
		defaultCampusID = campusIDs[0]
	}
	if !slices.Contains(campusIDs, defaultCampusID) {
		return nil, 0, errors.New("默认院区必须在院区归属集合内")
	}
	return campusIDs, defaultCampusID, nil
}

// syncUserCampuses 在事务内全量同步用户院区归属（先校验院区存在与默认口径）。
func syncUserCampuses(ctx context.Context, executor sqlExecutor, userID int64, campusIDs []int64, defaultCampusID int64) error {
	campusIDs, defaultCampusID, err := normalizedUserCampusAssignment(campusIDs, defaultCampusID)
	if err != nil {
		return err
	}
	if err := validateCampusIDsExist(ctx, executor, campusIDs); err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `DELETE FROM user_campuses WHERE user_id=?`, userID); err != nil {
		return err
	}
	for _, campusID := range campusIDs {
		if _, err := executor.ExecContext(ctx, `INSERT INTO user_campuses(user_id, campus_id, is_default) VALUES (?, ?, ?)`, userID, campusID, boolInt(campusID == defaultCampusID)); err != nil {
			return err
		}
	}
	return nil
}

// syncMenuCampuses 在事务内全量同步菜单适用院区；空集合 = 全部院区适用。
func syncMenuCampuses(ctx context.Context, executor sqlExecutor, menuID int64, campusIDs []int64) error {
	campusIDs = normalizeCampusIDs(campusIDs)
	if err := validateCampusIDsExist(ctx, executor, campusIDs); err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `DELETE FROM project_menu_campuses WHERE menu_id=?`, menuID); err != nil {
		return err
	}
	for _, campusID := range campusIDs {
		if _, err := executor.ExecContext(ctx, `INSERT INTO project_menu_campuses(menu_id, campus_id) VALUES (?, ?)`, menuID, campusID); err != nil {
			return err
		}
	}
	return nil
}

// userCampusAssignmentFromValues 从管理端 values 提取用户院区配置。
// present=false 表示 payload 未携带院区字段，调用方应保持现有归属不变
// （兼容旧客户端与未跑迁移的环境）。
func userCampusAssignmentFromValues(values map[string]string) (campusIDs []int64, defaultCampusID int64, present bool, err error) {
	encoded, hasIDs := values["campusIds"]
	if !hasIDs {
		encoded, hasIDs = values["campus_ids"]
	}
	defaultEncoded, hasDefault := values["defaultCampusId"]
	if !hasDefault {
		defaultEncoded, hasDefault = values["default_campus_id"]
	}
	if !hasIDs && !hasDefault {
		return nil, 0, false, nil
	}
	campusIDs, err = parseCampusIDList(encoded)
	if err != nil {
		return nil, 0, true, err
	}
	if strings.TrimSpace(defaultEncoded) != "" {
		defaultCampusID, err = strconv.ParseInt(strings.TrimSpace(defaultEncoded), 10, 64)
		if err != nil || defaultCampusID < 0 {
			return nil, 0, true, fmt.Errorf("默认院区 ID 无效: %s", strings.TrimSpace(defaultEncoded))
		}
	}
	return campusIDs, defaultCampusID, true, nil
}

// syncUserCampusesFromValues 仅在 payload 携带院区字段时同步用户归属。
func syncUserCampusesFromValues(ctx context.Context, executor sqlExecutor, userID int64, values map[string]string) error {
	campusIDs, defaultCampusID, present, err := userCampusAssignmentFromValues(values)
	if err != nil || !present {
		return err
	}
	return syncUserCampuses(ctx, executor, userID, campusIDs, defaultCampusID)
}

// loadUserCampusAssignment 读取用户院区归属；表不存在或查询失败时降级为空集合，
// 不阻断登录（配置了归属但读取失败时按无归属处理，属兼容降级而非放宽配置）。
func (s *Store) loadUserCampusAssignment(ctx context.Context, userID int64) UserCampusAssignment {
	assignment := UserCampusAssignment{CampusIDs: []int64{}}
	rows, err := s.db.QueryContext(ctx, `SELECT campus_id, is_default FROM user_campuses WHERE user_id=? ORDER BY is_default DESC, campus_id`, userID)
	if err != nil {
		return assignment
	}
	defer rows.Close()
	for rows.Next() {
		var campusID int64
		var isDefault bool
		if err := rows.Scan(&campusID, &isDefault); err != nil {
			return UserCampusAssignment{CampusIDs: []int64{}}
		}
		assignment.CampusIDs = append(assignment.CampusIDs, campusID)
		if isDefault {
			assignment.DefaultCampusID = campusID
		}
	}
	if rows.Err() != nil {
		return UserCampusAssignment{CampusIDs: []int64{}}
	}
	if assignment.DefaultCampusID == 0 && len(assignment.CampusIDs) > 0 {
		assignment.DefaultCampusID = assignment.CampusIDs[0]
	}
	return assignment
}

// attachUserCampuses 把院区归属填入用户模型（登录/TokenUser 加载链）。
func (s *Store) attachUserCampuses(ctx context.Context, user *model.User) {
	assignment := s.loadUserCampusAssignment(ctx, user.ID)
	user.CampusIDs = assignment.CampusIDs
	user.DefaultCampusID = assignment.DefaultCampusID
}

// UserCampusAssignments 批量读取全部用户院区归属（用户列表/详情用）；
// 表不存在时返回空映射降级。
func (s *Store) UserCampusAssignments(ctx context.Context) map[int64]UserCampusAssignment {
	assignments := make(map[int64]UserCampusAssignment)
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, campus_id, is_default FROM user_campuses ORDER BY user_id, is_default DESC, campus_id`)
	if err != nil {
		return assignments
	}
	defer rows.Close()
	for rows.Next() {
		var userID, campusID int64
		var isDefault bool
		if err := rows.Scan(&userID, &campusID, &isDefault); err != nil {
			return make(map[int64]UserCampusAssignment)
		}
		assignment := assignments[userID]
		assignment.CampusIDs = append(assignment.CampusIDs, campusID)
		if isDefault {
			assignment.DefaultCampusID = campusID
		}
		assignments[userID] = assignment
	}
	if rows.Err() != nil {
		return make(map[int64]UserCampusAssignment)
	}
	for userID, assignment := range assignments {
		if assignment.DefaultCampusID == 0 && len(assignment.CampusIDs) > 0 {
			assignment.DefaultCampusID = assignment.CampusIDs[0]
			assignments[userID] = assignment
		}
	}
	return assignments
}

// attachMenuCampuses 批量把适用院区填入菜单集合；表不存在时全部按空集合
// （全部院区适用）降级，不阻断菜单查询。
func (s *Store) attachMenuCampuses(ctx context.Context, menus []model.Menu) {
	for index := range menus {
		menus[index].CampusIDs = []int64{}
	}
	if len(menus) == 0 {
		return
	}
	placeholders := make([]string, len(menus))
	args := make([]any, len(menus))
	indexByID := make(map[int64]int, len(menus))
	for index, menu := range menus {
		placeholders[index] = "?"
		args[index] = menu.ID
		indexByID[menu.ID] = index
	}
	rows, err := s.db.QueryContext(ctx, `SELECT menu_id, campus_id FROM project_menu_campuses WHERE menu_id IN (`+strings.Join(placeholders, ",")+`) ORDER BY menu_id, campus_id`, args...)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var menuID, campusID int64
		if err := rows.Scan(&menuID, &campusID); err != nil {
			return
		}
		if index, exists := indexByID[menuID]; exists {
			menus[index].CampusIDs = append(menus[index].CampusIDs, campusID)
		}
	}
}

// ListCampuses 返回院区目录（含停用院区，由调用方按场景过滤 enabled）。
func (s *Store) ListCampuses(ctx context.Context) ([]model.Campus, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT campus_id, code, name, COALESCE(description,''), enabled FROM campuses ORDER BY campus_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	campuses := make([]model.Campus, 0)
	for rows.Next() {
		var campus model.Campus
		var enabled int
		if err := rows.Scan(&campus.ID, &campus.Code, &campus.Name, &campus.Description, &enabled); err != nil {
			return nil, err
		}
		campus.Enabled = enabled == 1
		campuses = append(campuses, campus)
	}
	return campuses, rows.Err()
}

// ProjectCampusBindings 返回启用院区与项目的绑定关系 projectID -> campusIDs，
// 供 bound 项目列表与 session 当前院区校验使用。
func (s *Store) ProjectCampusBindings(ctx context.Context) (map[int64][]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT cp.project_id, cp.campus_id FROM campus_projects cp JOIN campuses c ON c.campus_id=cp.campus_id WHERE c.enabled=1 ORDER BY cp.project_id, cp.campus_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bindings := make(map[int64][]int64)
	for rows.Next() {
		var projectID, campusID int64
		if err := rows.Scan(&projectID, &campusID); err != nil {
			return nil, err
		}
		bindings[projectID] = append(bindings[projectID], campusID)
	}
	return bindings, rows.Err()
}

// deleteCampusScopeLinks 清理院区在用户归属、菜单适用院区、角色与部门
// 院区限定中的关联；迁移未跑（表不存在）时忽略，其余错误照常返回。
func deleteCampusScopeLinks(ctx context.Context, executor sqlExecutor, campusID int64) error {
	for _, query := range []string{
		`DELETE FROM user_campuses WHERE campus_id=?`,
		`DELETE FROM project_menu_campuses WHERE campus_id=?`,
		`DELETE FROM role_campuses WHERE campus_id=?`,
		`DELETE FROM department_campuses WHERE campus_id=?`,
	} {
		if _, err := executor.ExecContext(ctx, query, campusID); err != nil && !isMissingTableError(err) {
			return err
		}
	}
	return nil
}

// ---- 二期：角色/部门院区限定（role_campuses / department_campuses）----

// campusLinkTable 描述一张院区多对多关联表（表名/属主列均为内部常量，
// 不接受外部输入拼接）。
type campusLinkTable struct {
	table    string
	ownerCol string
}

var (
	roleCampusLinks       = campusLinkTable{table: "role_campuses", ownerCol: "role_id"}
	departmentCampusLinks = campusLinkTable{table: "department_campuses", ownerCol: "dept_id"}
)

// syncCampusLinks 在事务内全量同步院区限定集合（先校验院区存在）；
// 空集合 = 通用。显式写入时迁移 089 未跑照常报错，提示先跑迁移。
func syncCampusLinks(ctx context.Context, executor sqlExecutor, link campusLinkTable, ownerID int64, campusIDs []int64) error {
	campusIDs = normalizeCampusIDs(campusIDs)
	if err := validateCampusIDsExist(ctx, executor, campusIDs); err != nil {
		return err
	}
	if _, err := executor.ExecContext(ctx, `DELETE FROM `+link.table+` WHERE `+link.ownerCol+`=?`, ownerID); err != nil {
		return err
	}
	for _, campusID := range campusIDs {
		if _, err := executor.ExecContext(ctx, `INSERT INTO `+link.table+`(`+link.ownerCol+`, campus_id) VALUES (?, ?)`, ownerID, campusID); err != nil {
			return err
		}
	}
	return nil
}

// campusIDsFromValues 从管理端 values 提取院区限定集合。present=false
// 表示 payload 未携带 campusIds，调用方保持现有限定不变（同一期语义）；
// 携带空串（显式 []）返回空集合清空限定，恢复通用。
func campusIDsFromValues(values map[string]string) (campusIDs []int64, present bool, err error) {
	encoded, present := values["campusIds"]
	if !present {
		encoded, present = values["campus_ids"]
	}
	if !present {
		return nil, false, nil
	}
	campusIDs, err = parseCampusIDList(encoded)
	if err != nil {
		return nil, true, err
	}
	return campusIDs, true, nil
}

// syncCampusLinksFromValues 仅在 payload 携带 campusIds 时同步院区限定。
func syncCampusLinksFromValues(ctx context.Context, executor sqlExecutor, link campusLinkTable, ownerID int64, values map[string]string) error {
	campusIDs, present, err := campusIDsFromValues(values)
	if err != nil || !present {
		return err
	}
	return syncCampusLinks(ctx, executor, link, ownerID, campusIDs)
}

// syncRoleCampusesFromValues 维护角色院区限定（payload 语义同一期）。
func syncRoleCampusesFromValues(ctx context.Context, executor sqlExecutor, roleID int64, values map[string]string) error {
	return syncCampusLinksFromValues(ctx, executor, roleCampusLinks, roleID, values)
}

// syncDepartmentCampusesFromValues 维护部门院区限定（payload 语义同一期）。
func syncDepartmentCampusesFromValues(ctx context.Context, executor sqlExecutor, departmentID int64, values map[string]string) error {
	return syncCampusLinksFromValues(ctx, executor, departmentCampusLinks, departmentID, values)
}

// deleteCampusLinks 清理单个属主（角色/部门）的院区限定；迁移 089 未跑
// （表不存在）时忽略降级，其余错误照常返回。
func deleteCampusLinks(ctx context.Context, executor sqlExecutor, link campusLinkTable, ownerID int64) error {
	if _, err := executor.ExecContext(ctx, `DELETE FROM `+link.table+` WHERE `+link.ownerCol+`=?`, ownerID); err != nil && !isMissingTableError(err) {
		return err
	}
	return nil
}

// loadCampusLinkMap 批量读取院区限定 ownerID -> campusIDs；ownerIDs 为空
// 时读取全表（管理端行补字段用）。表不存在或查询失败降级为空映射，
// 全部按通用处理，不阻断角色/部门加载与登录。
func (s *Store) loadCampusLinkMap(ctx context.Context, link campusLinkTable, ownerIDs []int64) map[int64][]int64 {
	assignments := make(map[int64][]int64)
	query := `SELECT ` + link.ownerCol + `, campus_id FROM ` + link.table
	args := make([]any, 0, len(ownerIDs))
	if len(ownerIDs) > 0 {
		placeholders := make([]string, len(ownerIDs))
		for index, ownerID := range ownerIDs {
			placeholders[index] = "?"
			args = append(args, ownerID)
		}
		query += ` WHERE ` + link.ownerCol + ` IN (` + strings.Join(placeholders, ",") + `)`
	}
	query += ` ORDER BY ` + link.ownerCol + `, campus_id`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return assignments
	}
	defer rows.Close()
	for rows.Next() {
		var ownerID, campusID int64
		if err := rows.Scan(&ownerID, &campusID); err != nil {
			return make(map[int64][]int64)
		}
		assignments[ownerID] = append(assignments[ownerID], campusID)
	}
	if rows.Err() != nil {
		return make(map[int64][]int64)
	}
	return assignments
}

// attachRoleCampuses 批量把院区限定填入角色集合；保证 CampusIDs 非 nil
// （空集合 = 通用），迁移未跑时全部降级为空集合。
func (s *Store) attachRoleCampuses(ctx context.Context, roles []model.Role) {
	ids := make([]int64, 0, len(roles))
	for index := range roles {
		roles[index].CampusIDs = []int64{}
		ids = append(ids, roles[index].ID)
	}
	if len(roles) == 0 {
		return
	}
	assignments := s.loadCampusLinkMap(ctx, roleCampusLinks, ids)
	for index := range roles {
		if campusIDs := assignments[roles[index].ID]; len(campusIDs) > 0 {
			roles[index].CampusIDs = campusIDs
		}
	}
}

// attachDepartmentCampuses 批量把院区限定填入部门集合；保证 CampusIDs
// 非 nil（空集合 = 通用），迁移未跑时全部降级为空集合。
func (s *Store) attachDepartmentCampuses(ctx context.Context, departments []model.Department) {
	ids := make([]int64, 0, len(departments))
	for index := range departments {
		departments[index].CampusIDs = []int64{}
		ids = append(ids, departments[index].ID)
	}
	if len(departments) == 0 {
		return
	}
	assignments := s.loadCampusLinkMap(ctx, departmentCampusLinks, ids)
	for index := range departments {
		if campusIDs := assignments[departments[index].ID]; len(campusIDs) > 0 {
			departments[index].CampusIDs = campusIDs
		}
	}
}

// RoleCampusAssignments 返回全部角色院区限定（管理端列表/详情行补
// campusIds 用）；表不存在时返回空映射降级。
func (s *Store) RoleCampusAssignments(ctx context.Context) map[int64][]int64 {
	return s.loadCampusLinkMap(ctx, roleCampusLinks, nil)
}

// DepartmentCampusAssignments 返回全部部门院区限定（管理端列表/详情行补
// campusIds 与数据范围院区校验用）；表不存在时返回空映射降级。
func (s *Store) DepartmentCampusAssignments(ctx context.Context) map[int64][]int64 {
	return s.loadCampusLinkMap(ctx, departmentCampusLinks, nil)
}

// adminScopeCampusIDs 计算管理员 ALL 数据范围的院区限定：管理员角色
// 院区集合的并集；任一管理员角色通用（空集合）或无逐角色明细时返回
// nil（全部院区生效，兼容存量）。
func adminScopeCampusIDs(grants []model.ProjectRoleGrant) []int64 {
	var union []int64
	adminGrants := 0
	for _, grant := range grants {
		if !grant.IsAdmin {
			continue
		}
		adminGrants++
		if len(grant.CampusIDs) == 0 {
			return nil
		}
		union = append(union, grant.CampusIDs...)
	}
	if adminGrants == 0 {
		return nil
	}
	return normalizeCampusIDs(union)
}
