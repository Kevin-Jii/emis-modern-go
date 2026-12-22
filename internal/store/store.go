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
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/migration"
	"emis-unified-go/internal/storehelper"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var ErrNotFound = domainerr.ErrNotFound

// ErrConflict 定义相关使用的固定值或共享状态。
var ErrConflict = domainerr.ErrConflict

// ErrAccessDenied 定义相关使用的固定值或共享状态。
var ErrAccessDenied = domainerr.ErrAccessDenied

type Store struct {
	db *sql.DB
}

// DB 返回底层连接（域拆分过渡期供域 store 共用）。
func (s *Store) DB() *sql.DB {
	if s == nil {
		return nil
	}
	return s.db
}

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Open 建立并探测数据库连接，按配置执行迁移和兼容结构修复，再完成基础数据、权限投影及患者菜单初始化。
func Open(cfg config.Config) (*Store, error) {
	return open(cfg, true)
}

// OpenBusiness opens a business service database without running
// platform migrations, seeds, or compatibility writes from a business
// service process. The caller must pass a service-owned DSN. When
// auto_migrate is enabled, the service's own migration directory is applied
// after the database is created if it does not already exist.
func OpenBusiness(cfg config.Config) (*Store, error) {
	return open(cfg, false)
}

func open(cfg config.Config, initializePlatform bool) (*Store, error) {
	ctx, cancelStartup := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelStartup()
	if err := migration.EnsureDatabase(ctx, cfg.MySQL.DSN); err != nil {
		return nil, err
	}
	db, err := sql.Open("mysql", cfg.MySQL.DSN)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(cfg.MySQL.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MySQL.MaxIdleConns)
	if cfg.MySQL.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(time.Duration(cfg.MySQL.ConnMaxLifetime) * time.Minute)
	}
	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	if err := db.PingContext(pingCtx); err != nil {
		cancelPing()
		_ = db.Close()
		return nil, err
	}
	cancelPing()
	s := &Store{db: db}
	if cfg.MySQL.AutoMigrate {
		if initializePlatform {
			if err := s.ensureMassCasualtyEventProjectIndex(ctx); err != nil {
				_ = db.Close()
				return nil, err
			}
		}
		if err := s.Migrate(ctx, cfg.MySQL.MigrationDir); err != nil {
			_ = db.Close()
			return nil, err
		}
		if initializePlatform {
			if err := s.ensureRoleScopeColumn(ctx); err != nil {
				_ = db.Close()
				return nil, err
			}
			if err := s.ensureRoleScopeIndex(ctx); err != nil {
				_ = db.Close()
				return nil, err
			}
			if err := s.ensureCampusAuthorizationSchema(ctx); err != nil {
				_ = db.Close()
				return nil, err
			}
		}
	}
	if initializePlatform {
		if err := s.Seed(ctx, cfg.Auth.DevPassword); err != nil {
			_ = db.Close()
			return nil, err
		}
		if err := s.finalizeAuthorizationSeed(ctx); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if initializePlatform && cfg.MySQL.AutoMigrate {
		if err := s.syncProjectDictionaryProjection(ctx, s.db); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if initializePlatform {
		if err := s.ensurePatientMenu(ctx); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	return s, nil
}

// Close 关闭底层数据库连接池并返回驱动层错误。
func (s *Store) Close() error { return s.db.Close() }

// syncProjectDictionaryProjection 把字典投影到项目字典：通用字典
// （project_id=0）投影到每个项目，项目/院区专属字典只投影到所属
// 项目并保留 campus_id（三期平台隔离，迁移 090）；迁移未跑保持旧口径。
// 更新已有项并清理项目、类型或字典值已失效的孤立记录。
func (s *Store) syncProjectDictionaryProjection(ctx context.Context, executor sqlExecutor) error {
	if campusctx.ColumnExists(ctx, executor, "dict_types") {
		return syncProjectDictionaryProjectionScoped(ctx, executor)
	}
	if _, err := executor.ExecContext(ctx, `
		INSERT INTO project_dictionary_types (project_id, type_code, type_name, status, remark)
		SELECT p.project_id, dt.dict_type, dt.dict_name, dt.status, dt.remark
		FROM projects p, dict_types dt
		ON DUPLICATE KEY UPDATE
			type_name = VALUES(type_name),
			status = VALUES(status),
			remark = VALUES(remark)`); err != nil {
		return fmt.Errorf("sync project dictionary types: %w", err)
	}
	if _, err := executor.ExecContext(ctx, `
		INSERT INTO project_dictionary_items (
			project_id, dictionary_type_id, type_code, info_code, info,
			order_num, status, remark
		)
		SELECT
			pdt.project_id,
			pdt.dictionary_type_id,
			dd.dict_type,
			dd.dict_value,
			dd.dict_label,
			dd.dict_sort,
			dd.status,
			dd.remark
		FROM project_dictionary_types pdt
		JOIN (
			SELECT dict_type, dict_value, MIN(dict_code) AS dict_code
			FROM dict_data
			GROUP BY dict_type, dict_value
		) selected ON selected.dict_type = pdt.type_code
		JOIN dict_data dd ON dd.dict_code = selected.dict_code
		ON DUPLICATE KEY UPDATE
			dictionary_type_id = VALUES(dictionary_type_id),
			info = VALUES(info),
			order_num = VALUES(order_num),
			status = VALUES(status),
			remark = VALUES(remark)`); err != nil {
		return fmt.Errorf("sync project dictionary items: %w", err)
	}
	if _, err := executor.ExecContext(ctx, `
		DELETE pdi
		FROM project_dictionary_items pdi
		LEFT JOIN projects p ON p.project_id = pdi.project_id
		LEFT JOIN project_dictionary_types pdt
			ON pdt.project_id = pdi.project_id AND pdt.type_code = pdi.type_code
		LEFT JOIN dict_data dd
			ON dd.dict_type = pdi.type_code AND dd.dict_value = pdi.info_code
		WHERE p.project_id IS NULL OR pdt.dictionary_type_id IS NULL OR dd.dict_code IS NULL`); err != nil {
		return fmt.Errorf("clean project dictionary items: %w", err)
	}
	if _, err := executor.ExecContext(ctx, `
		DELETE pdt
		FROM project_dictionary_types pdt
		LEFT JOIN projects p ON p.project_id = pdt.project_id
		LEFT JOIN dict_types dt ON dt.dict_type = pdt.type_code
		WHERE p.project_id IS NULL OR dt.dict_id IS NULL`); err != nil {
		return fmt.Errorf("clean project dictionary types: %w", err)
	}
	return nil
}

// syncProjectDictionaryProjectionScoped 是迁移 090 后的投影：按
// project_id/campus_id 归属投影，专属字典不串项目不串院区，清理时
// 只删同 scope 下已失效的投影行。
func syncProjectDictionaryProjectionScoped(ctx context.Context, executor sqlExecutor) error {
	if _, err := executor.ExecContext(ctx, `
		INSERT INTO project_dictionary_types (project_id, campus_id, type_code, type_name, status, remark)
		SELECT p.project_id, dt.campus_id, dt.dict_type, dt.dict_name, dt.status, dt.remark
		FROM projects p
		JOIN dict_types dt ON dt.project_id IN (0, p.project_id)
		ON DUPLICATE KEY UPDATE
			type_name = VALUES(type_name),
			status = VALUES(status),
			remark = VALUES(remark)`); err != nil {
		return fmt.Errorf("sync project dictionary types: %w", err)
	}
	if _, err := executor.ExecContext(ctx, `
		INSERT INTO project_dictionary_items (
			project_id, campus_id, dictionary_type_id, type_code, info_code, info,
			order_num, status, remark
		)
		SELECT
			pdt.project_id,
			pdt.campus_id,
			pdt.dictionary_type_id,
			dd.dict_type,
			dd.dict_value,
			dd.dict_label,
			dd.dict_sort,
			dd.status,
			dd.remark
		FROM project_dictionary_types pdt
		JOIN (
			SELECT dict_type, dict_value, project_id, campus_id, MIN(dict_code) AS dict_code
			FROM dict_data
			GROUP BY dict_type, dict_value, project_id, campus_id
		) selected ON selected.dict_type = pdt.type_code AND selected.campus_id = pdt.campus_id
			AND selected.project_id IN (0, pdt.project_id)
		JOIN dict_data dd ON dd.dict_code = selected.dict_code
		ON DUPLICATE KEY UPDATE
			dictionary_type_id = VALUES(dictionary_type_id),
			info = VALUES(info),
			order_num = VALUES(order_num),
			status = VALUES(status),
			remark = VALUES(remark)`); err != nil {
		return fmt.Errorf("sync project dictionary items: %w", err)
	}
	if _, err := executor.ExecContext(ctx, `
		DELETE pdi
		FROM project_dictionary_items pdi
		LEFT JOIN projects p ON p.project_id = pdi.project_id
		LEFT JOIN project_dictionary_types pdt
			ON pdt.project_id = pdi.project_id AND pdt.campus_id = pdi.campus_id AND pdt.type_code = pdi.type_code
		LEFT JOIN dict_data dd
			ON dd.dict_type = pdi.type_code AND dd.dict_value = pdi.info_code
			AND dd.campus_id = pdi.campus_id AND dd.project_id IN (0, pdi.project_id)
		WHERE p.project_id IS NULL OR pdt.dictionary_type_id IS NULL OR dd.dict_code IS NULL`); err != nil {
		return fmt.Errorf("clean project dictionary items: %w", err)
	}
	if _, err := executor.ExecContext(ctx, `
		DELETE pdt
		FROM project_dictionary_types pdt
		LEFT JOIN projects p ON p.project_id = pdt.project_id
		LEFT JOIN dict_types dt ON dt.dict_type = pdt.type_code
			AND dt.campus_id = pdt.campus_id AND dt.project_id IN (0, pdt.project_id)
		WHERE p.project_id IS NULL OR dt.dict_id IS NULL`); err != nil {
		return fmt.Errorf("clean project dictionary types: %w", err)
	}
	return nil
}

// ensureDictionaryType 校验字典类型非空且已存在，避免项目字典写入引用无效的全局类型。
func ensureDictionaryType(ctx context.Context, executor sqlExecutor, dictType string) error {
	dictType = strings.TrimSpace(dictType)
	if dictType == "" {
		return errors.New("dictionary type is required")
	}
	var exists int
	if err := executor.QueryRowContext(ctx, `SELECT 1 FROM dict_types WHERE dict_type=? LIMIT 1`, dictType).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("dictionary type does not exist")
		}
		return err
	}
	return nil
}

// Migrate 创建迁移管理器并把指定目录内的待执行迁移升级到最新版本。
func (s *Store) Migrate(ctx context.Context, path string) error {
	manager, err := migration.New(s.db, path)
	if err != nil {
		return err
	}
	_, err = manager.Up(ctx)
	return err
}

// ensureRoleScopeColumn 确保角色数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Store) ensureRoleScopeColumn(ctx context.Context) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='roles' AND column_name='project_id'`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		if _, err := s.db.ExecContext(ctx, `ALTER TABLE roles ADD COLUMN project_id BIGINT NOT NULL DEFAULT 0 AFTER role_id`); err != nil {
			return err
		}
	}
	return nil
}

// ensureRoleScopeIndex 确保角色数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Store) ensureRoleScopeIndex(ctx context.Context) error {
	var legacyCount, scopedCount int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='roles' AND index_name='uk_roles_role_key'`).Scan(&legacyCount); err != nil {
		return err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name='roles' AND index_name='uk_roles_project_role_key'`).Scan(&scopedCount); err != nil {
		return err
	}
	if legacyCount > 0 {
		if _, err := s.db.ExecContext(ctx, `ALTER TABLE roles DROP INDEX uk_roles_role_key`); err != nil {
			return err
		}
	}
	if scopedCount == 0 {
		if _, err := s.db.ExecContext(ctx, `ALTER TABLE roles ADD UNIQUE KEY uk_roles_project_role_key (project_id, role_key)`); err != nil {
			return err
		}
	}
	return nil
}

// ensureCampusAuthorizationSchema 确保授权数据库结构，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ensureCampusAuthorizationSchema(ctx context.Context) error {
	columns := []struct {
		table      string
		column     string
		definition string
	}{
		{table: "departments", column: "project_id", definition: "BIGINT NOT NULL DEFAULT 0 AFTER dept_id"},
		{table: "departments", column: "dept_code", definition: "VARCHAR(128) NULL AFTER dept_name"},
		{table: "roles", column: "parent_role_id", definition: "BIGINT NOT NULL DEFAULT 0 AFTER project_id"},
		{table: "roles", column: "is_admin", definition: "TINYINT(1) NOT NULL DEFAULT 0 AFTER role_key"},
		{table: "roles", column: "role_level", definition: "INT NOT NULL DEFAULT 0 AFTER is_admin"},
		{table: "roles", column: "can_delegate", definition: "TINYINT(1) NOT NULL DEFAULT 0 AFTER role_level"},
		{table: "roles", column: "data_scope", definition: "VARCHAR(32) NOT NULL DEFAULT 'DEPARTMENT' AFTER can_delegate"},
		{table: "roles", column: "valid_from", definition: "DATETIME NULL AFTER data_scope"},
		{table: "roles", column: "valid_until", definition: "DATETIME NULL AFTER valid_from"},
		{table: "user_roles", column: "valid_from", definition: "DATETIME NULL AFTER role_id"},
		{table: "user_roles", column: "valid_until", definition: "DATETIME NULL AFTER valid_from"},
		{table: "project_menus", column: "module_code", definition: "VARCHAR(64) NULL AFTER menu_type"},
		{table: "project_menus", column: "custom_action", definition: "VARCHAR(64) NULL AFTER module_code"},
		{table: "role_menu_permissions", column: "permission_mask", definition: "BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER menu_id"},
		{table: "role_menu_permissions", column: "valid_from", definition: "DATETIME NULL AFTER permission_mask"},
		{table: "role_menu_permissions", column: "valid_until", definition: "DATETIME NULL AFTER valid_from"},
	}
	for _, column := range columns {
		if err := s.ensureColumn(ctx, column.table, column.column, column.definition); err != nil {
			return err
		}
	}

	if exists, err := s.indexExists(ctx, "departments", "uk_departments_name_parent"); err != nil {
		return err
	} else if exists {
		if _, err := s.db.ExecContext(ctx, `ALTER TABLE departments DROP INDEX uk_departments_name_parent`); err != nil {
			return err
		}
	}
	indexes := []struct {
		table      string
		name       string
		definition string
	}{
		{table: "departments", name: "uk_departments_project_name_parent", definition: "UNIQUE KEY uk_departments_project_name_parent (project_id, parent_id, dept_name)"},
		{table: "departments", name: "uk_departments_code", definition: "UNIQUE KEY uk_departments_code (dept_code)"},
		{table: "departments", name: "idx_departments_project_id", definition: "KEY idx_departments_project_id (project_id)"},
		{table: "roles", name: "idx_roles_parent_role_id", definition: "KEY idx_roles_parent_role_id (parent_role_id)"},
	}
	for _, index := range indexes {
		if exists, err := s.indexExists(ctx, index.table, index.name); err != nil {
			return err
		} else if !exists {
			if _, err := s.db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD %s", index.table, index.definition)); err != nil {
				return err
			}
		}
	}
	return s.backfillProjectMenuPermissionCodes(ctx)
}

// ensureColumn 查询 information_schema，仅在列缺失时执行 ALTER TABLE，保证兼容修复可重复运行。
func (s *Store) ensureColumn(ctx context.Context, table, column, definition string) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name=? AND column_name=?`, table, column).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, definition))
	return err
}

// indexExists 通过 information_schema 判断当前数据库表是否已存在指定索引。
func (s *Store) indexExists(ctx context.Context, table, index string) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.statistics WHERE table_schema=DATABASE() AND table_name=? AND index_name=?`, table, index).Scan(&count)
	return count > 0, err
}

// backfillProjectMenuPermissionCodes 执行菜单权限编码，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Store) backfillProjectMenuPermissionCodes(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `SELECT menu_id, project_id, path, COALESCE(component,''), menu_type, COALESCE(module_code,''), COALESCE(custom_action,''), COALESCE(permission_code,'') FROM project_menus`)
	if err != nil {
		return err
	}
	type menuCode struct {
		id, projectID                        int64
		path, component, menuType            string
		moduleCode, customAction, permission string
	}
	items := make([]menuCode, 0)
	for rows.Next() {
		var item menuCode
		if err := rows.Scan(&item.id, &item.projectID, &item.path, &item.component, &item.menuType, &item.moduleCode, &item.customAction, &item.permission); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range items {
		moduleCode := authz.NormalizeBusinessCode(item.moduleCode)
		parts := strings.Split(item.permission, ":")
		if moduleCode == "" && len(parts) == 3 {
			moduleCode = authz.NormalizeBusinessCode(parts[1])
		}
		if moduleCode == "" {
			moduleCode = authz.NormalizeBusinessCode(strings.Trim(item.path+"_"+item.component, "_ /"))
		}
		if moduleCode == "" {
			moduleCode = fmt.Sprintf("MENU_%d", item.id)
		}
		actionCode := authz.MenuOnlyMask
		customAction := ""
		if strings.EqualFold(item.menuType, "F") {
			customAction = authz.NormalizeBusinessCode(item.customAction)
			if customAction == "" && len(parts) == 3 && !authz.IsPermissionMaskCode(parts[2]) {
				customAction = authz.NormalizeBusinessCode(parts[2])
			}
			if customAction == "" {
				customAction = fmt.Sprintf("ACTION_%d", item.id)
			}
			actionCode = customAction
		}
		permission := authz.BusinessCode(item.projectID, moduleCode, actionCode)
		if _, err := s.db.ExecContext(ctx, `UPDATE project_menus SET module_code=?, custom_action=?, permission_code=? WHERE menu_id=?`, moduleCode, storehelper.NullableString(customAction), permission, item.id); err != nil {
			return err
		}
	}
	return nil
}

// finalizeAuthorizationSeed 执行授权，并保持调用方约定的输入、输出和错误边界。
func (s *Store) finalizeAuthorizationSeed(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE roles SET is_admin=1, can_delegate=1, data_scope='ALL', role_level=0 WHERE project_id=0 AND role_key='admin'`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO roles(project_id, role_name, role_key, is_admin, can_delegate, data_scope, status, remark) VALUES (0, '平台开发者', 'developer', 0, 0, 'SELF', '0', '维护项目接入和项目菜单，不含院区配置权限') ON DUPLICATE KEY UPDATE role_name=VALUES(role_name), status='0', remark=VALUES(remark)`); err != nil {
		return err
	}
	for _, permission := range []string{"system:projects:*", "system:project-menus:*"} {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO permissions(permission_code, description) VALUES (?, '平台开发者权限') ON DUPLICATE KEY UPDATE description=VALUES(description)`, permission); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO role_permissions(role_id, permission_id) SELECT r.role_id, p.permission_id FROM roles r JOIN permissions p ON p.permission_code=? WHERE r.project_id=0 AND r.role_key='developer'`, permission); err != nil {
			return err
		}
	}
	// 跨院区汇总种子角色：campus:summary:read 只授此角色，不默认给
	// 管理员（管理员不默认跨院区），需要汇总的用户显式绑此角色。
	// 注意 001 的历史兼容清理会删 campus:% 权限行，此处与迁移 102
	// 是该权限行的唯二合法来源，勿提前种入早期迁移。
	if _, err := s.db.ExecContext(ctx, `INSERT INTO roles(project_id, role_name, role_key, is_admin, can_delegate, data_scope, status, remark) VALUES (0, '跨院区汇总', 'campus-summary', 0, 0, 'ALL', '0', '显式授权跨院区汇总查询（campus:summary:read）') ON DUPLICATE KEY UPDATE role_name=VALUES(role_name), status='0', remark=VALUES(remark)`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO permissions(permission_code, description) VALUES ('campus:summary:read', '跨院区汇总查询') ON DUPLICATE KEY UPDATE description=VALUES(description)`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO role_permissions(role_id, permission_id) SELECT r.role_id, p.permission_id FROM roles r JOIN permissions p ON p.permission_code='campus:summary:read' WHERE r.project_id=0 AND r.role_key='campus-summary'`); err != nil {
		return err
	}
	// permissions 行对账：平台菜单声明的权限码必须有对应 permissions
	// 行，否则角色授权界面选不到、introspection 下发缺失。
	if _, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO permissions(permission_code, description) SELECT DISTINCT permission_code, menu_name FROM platform_menus WHERE permission_code IS NOT NULL AND permission_code<>''`); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE departments SET dept_code=CONCAT(project_id, ':', dept_id) WHERE dept_code IS NULL OR dept_code=''`)
	return err
}

// ensurePatientMenu 为急诊综合系统项目补齐患者列表菜单；已存在同模块页面菜单时保持幂等不重复插入。
func (s *Store) ensurePatientMenu(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO project_menus(project_id, parent_id, menu_name, path, component, menu_type, module_code, permission_code, icon, order_num, visible, status)
SELECT p.project_id, 0, '患者列表', 'patientList', 'menu-room-preTriage/preTriage-patient-list', 'C', 'PATIENT', CONCAT(p.project_id, ':PATIENT:', '0000'), 'Users', 40, '0', '0'
FROM projects p
WHERE p.system_id='2001705'
  AND NOT EXISTS (
    SELECT 1 FROM project_menus pm WHERE pm.project_id=p.project_id AND pm.module_code='PATIENT' AND pm.menu_type='C'
  )`)
	return err
}

// Seed 仅在用户表为空时创建默认部门、管理员、平台角色和示例项目，避免重复覆盖已有环境数据。
func (s *Store) Seed(ctx context.Context, defaultPassword string) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		if defaultPassword == "" {
			defaultPassword = "admin123"
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(defaultPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO departments(parent_id, dept_name, order_num, status) VALUES (0, '急诊管理中心', 1, '0')`); err != nil {
			return err
		}
		var deptID int64
		if err := s.db.QueryRowContext(ctx, `SELECT dept_id FROM departments WHERE dept_name = '急诊管理中心' LIMIT 1`).Scan(&deptID); err != nil {
			return err
		}
		userResult, err := s.db.ExecContext(ctx, `INSERT INTO users(user_name, employee_no, password_hash, nick_name, real_name, dept_id, status, hospital_code, hospital_rdn, hospital_name) VALUES (?, ?, ?, ?, ?, ?, '0', '1', 'demo-hospital', '示例医院')`, "admin", "admin", string(hash), "系统管理员", "系统管理员", deptID)
		if err != nil {
			return err
		}
		userID, err := userResult.LastInsertId()
		if err != nil {
			return err
		}
		// admin 角色已由迁移 001 前置种入，此处幂等复用不重复建。
		if _, err := s.db.ExecContext(ctx, `INSERT INTO roles(project_id, role_name, role_key, is_admin, can_delegate, data_scope, status, remark) VALUES (0, '平台管理员', 'admin', 1, 1, 'ALL', '0', '统一身份认证平台管理员') ON DUPLICATE KEY UPDATE role_name=VALUES(role_name), is_admin=1, can_delegate=1, data_scope='ALL', status='0'`); err != nil {
			return err
		}
		var roleID int64
		if err := s.db.QueryRowContext(ctx, `SELECT role_id FROM roles WHERE project_id=0 AND role_key='admin'`).Scan(&roleID); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO user_roles(user_id, role_id) VALUES (?, ?)`, userID, roleID); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO projects(code, name, description, base_url, system_id, enabled) VALUES ('emis-unified', '急诊综合系统', '急诊业务平台', 'http://127.0.0.1:9522', '2001705', 1), ('manager', '项目管理平台', '项目管理与配置平台', 'http://127.0.0.1:9527', 'manager', 1), ('first-aid', '急救中心', '急救专病与患者协同管理平台', 'http://127.0.0.1:8711', 'first-aid-web', 1), ('dynamic-form', '动态表单平台', '跨业务项目复用的动态表单设计与运行平台', 'http://127.0.0.1:8712', 'dynamic-form-web', 1) ON DUPLICATE KEY UPDATE code=VALUES(code)`); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO campus_projects(campus_id, project_id) SELECT c.campus_id, p.project_id FROM campuses c JOIN projects p ON p.system_id IN ('2001705', 'manager', 'first-aid-web', 'dynamic-form-web') WHERE c.code='00000001'`); err != nil {
			return err
		}
	}
	return nil
}
