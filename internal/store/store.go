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
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/migration"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nurseworkstation"
	"emis-unified-go/internal/triage"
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

type AdminResourceInfo struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	ReadOnly   bool   `json:"readOnly"`
	Permission string `json:"permission"`
}

var adminResourceInfo = map[string]AdminResourceInfo{
	"campuses":         {Key: "campuses", Label: "院区配置", Permission: "campuses"},
	"users":            {Key: "users", Label: "用户与工号", Permission: "users"},
	"roles":            {Key: "roles", Label: "角色权限", Permission: "roles"},
	"departments":      {Key: "departments", Label: "部门管理", Permission: "departments"},
	"dictionaries":     {Key: "dictionaries", Label: "数据字典", Permission: "dictionaries"},
	"dictionary-items": {Key: "dictionary-items", Label: "字典数据", Permission: "dictionary-items"},
	"medications":      {Key: "medications", Label: "药品管理", Permission: "medications"},
	"files":            {Key: "files", Label: "文件管理", Permission: "files"},
	"configs":          {Key: "configs", Label: "配置管理", Permission: "configs"},
	"logs":             {Key: "logs", Label: "系统日志", ReadOnly: true, Permission: "logs"},
}

// AdminResource 执行资源，并保持调用方约定的输入、输出和错误边界。
func AdminResource(name string) (AdminResourceInfo, bool) {
	info, ok := adminResourceInfo[name]
	return info, ok
}

var exposedTableQueries = map[string]string{
	"campuses":      `SELECT c.campus_id, c.code, c.name, c.description, c.enabled, COUNT(cp.project_id) AS project_count, COALESCE(GROUP_CONCAT(cp.project_id ORDER BY cp.project_id SEPARATOR ','), '') AS project_ids, COALESCE(GROUP_CONCAT(p.name ORDER BY p.project_id SEPARATOR '、'), '') AS project_names, c.create_time, c.update_time FROM campuses c LEFT JOIN campus_projects cp ON cp.campus_id=c.campus_id LEFT JOIN projects p ON p.project_id=cp.project_id GROUP BY c.campus_id ORDER BY c.campus_id`,
	"users":         `SELECT u.user_id, u.user_name, u.employee_no, u.nick_name, u.real_name, u.dept_id, COALESCE(d.dept_name, '') AS dept_name, u.phonenumber, u.email, u.avatar, u.sex, u.status, u.hospital_code, u.hospital_rdn, u.hospital_name, COALESCE(GROUP_CONCAT(DISTINCT ur.role_id ORDER BY ur.role_id SEPARATOR ','), '') AS role_ids, u.create_time FROM users u LEFT JOIN departments d ON d.dept_id=u.dept_id LEFT JOIN user_roles ur ON ur.user_id=u.user_id GROUP BY u.user_id ORDER BY u.user_id`,
	"roles":         `SELECT r.role_id, r.project_id, r.parent_role_id, r.role_name, r.role_key, r.is_admin, r.role_level, r.can_delegate, r.data_scope, COALESCE(DATE_FORMAT(r.valid_from, '%Y-%m-%dT%H:%i'), '') AS valid_from, COALESCE(DATE_FORMAT(r.valid_until, '%Y-%m-%dT%H:%i'), '') AS valid_until, r.status, r.remark, (SELECT COUNT(*) FROM role_menu_permissions rmp WHERE rmp.role_id=r.role_id) AS menu_count, (SELECT COUNT(*) FROM role_departments rd WHERE rd.role_id=r.role_id) AS department_count, r.create_time FROM roles r ORDER BY r.project_id, r.role_level, r.role_id`,
	"departments":   `SELECT d.dept_id, d.project_id, d.parent_id, d.dept_name, d.dept_code, COALESCE(parent.dept_name, '一级部门') AS parent_name, d.order_num, d.status, d.create_time, d.update_time FROM departments d LEFT JOIN departments parent ON parent.dept_id=d.parent_id AND parent.project_id=d.project_id ORDER BY d.project_id, d.order_num, d.dept_id`,
	"projects":      `SELECT project_id, code, name, description, base_url, system_id, enabled, create_time, update_time FROM projects ORDER BY project_id`,
	"project_menus": `SELECT menu_id, project_id, parent_id, menu_name, path, component, menu_type, module_code, custom_action, permission_code, icon, order_num, visible, status, create_time, update_time FROM project_menus ORDER BY project_id, order_num, menu_id`,
	"dict_types":    `SELECT dict_id, dict_name, dict_type, status, remark FROM dict_types ORDER BY dict_id`,
	"dict_data":     `SELECT dict_code, dict_sort, dict_label, dict_value, dict_type, status, remark FROM dict_data ORDER BY dict_type, dict_sort, dict_code`,
	"medications":   `SELECT medication_id, project_id, drug_code, drug_name, COALESCE(generic_name, '') AS generic_name, COALESCE(pinyin_code, '') AS pinyin_code, COALESCE(specification, '') AS specification, COALESCE(dosage_form, '') AS dosage_form, COALESCE(unit, '') AS unit, COALESCE(manufacturer, '') AS manufacturer, COALESCE(approval_number, '') AS approval_number, COALESCE(category, '') AS category, status, COALESCE(remark, '') AS remark, create_time, update_time FROM medications ORDER BY project_id, drug_name, medication_id`,
	"files":         `SELECT file_id, original_name, object_key, url, content_type, size_bytes, uploaded_by, create_time FROM files ORDER BY file_id DESC`,
	"configs":       `SELECT config_id, config_name, config_key, config_value, config_type, remark FROM configs ORDER BY config_id`,
	"audit_logs":    `SELECT log_id, user_id, username, module, action, method, path, ip, detail, create_time FROM audit_logs ORDER BY create_time DESC, log_id DESC`,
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

// syncProjectDictionaryProjection 把全局字典投影到每个项目，更新已有项并清理项目、类型或字典值已失效的孤立记录。
func (s *Store) syncProjectDictionaryProjection(ctx context.Context, executor sqlExecutor) error {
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
		if _, err := s.db.ExecContext(ctx, `UPDATE project_menus SET module_code=?, custom_action=?, permission_code=? WHERE menu_id=?`, moduleCode, nullableString(customAction), permission, item.id); err != nil {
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
		roleResult, err := s.db.ExecContext(ctx, `INSERT INTO roles(project_id, role_name, role_key, status, remark) VALUES (0, '平台管理员', 'admin', '0', '统一身份认证平台管理员')`)
		if err != nil {
			return err
		}
		roleID, err := roleResult.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO user_roles(user_id, role_id) VALUES (?, ?)`, userID, roleID); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO projects(code, name, description, base_url, system_id, enabled) VALUES ('emis-unified', '急诊综合系统', '急诊业务平台', 'http://127.0.0.1:9522', '2001705', 1), ('manager', '项目管理平台', '项目管理与配置平台', 'http://127.0.0.1:9527', 'manager', 1), ('first-aid', '急救中心', '急救专病与患者协同管理平台', 'http://127.0.0.1:8711', 'first-aid-web', 1), ('dynamic-form', '动态表单平台', '跨业务项目复用的动态表单设计与运行平台', 'http://127.0.0.1:8712', 'dynamic-form-web', 1)`); err != nil {
			return err
		}
		if _, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO campus_projects(campus_id, project_id) SELECT c.campus_id, p.project_id FROM campuses c JOIN projects p ON p.system_id IN ('2001705', 'manager', 'first-aid-web', 'dynamic-form-web') WHERE c.code='00000001'`); err != nil {
			return err
		}
	}
	return nil
}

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

	grantRows, err := s.db.QueryContext(ctx, `SELECT r.project_id, rmp.menu_id, rmp.permission_mask, pm.menu_type, COALESCE(pm.module_code,''), COALESCE(pm.custom_action,'') FROM roles r JOIN user_roles ur ON ur.role_id=r.role_id JOIN role_menu_permissions rmp ON rmp.role_id=r.role_id JOIN project_menus pm ON pm.menu_id=rmp.menu_id AND pm.project_id=r.project_id WHERE `+activeRoleWhere+` AND pm.status='0' AND (rmp.valid_from IS NULL OR rmp.valid_from<=NOW()) AND (rmp.valid_until IS NULL OR rmp.valid_until>NOW()) ORDER BY r.project_id, rmp.menu_id`, user.ID)
	if err != nil {
		return user, err
	}
	defer grantRows.Close()
	for grantRows.Next() {
		var projectID, menuID int64
		var mask uint64
		var menuType, moduleCode, customAction string
		if err := grantRows.Scan(&projectID, &menuID, &mask, &menuType, &moduleCode, &customAction); err != nil {
			return user, err
		}
		if user.ProjectMenuGrants[projectID] == nil {
			user.ProjectMenuGrants[projectID] = make(map[int64]uint64)
		}
		user.ProjectMenuGrants[projectID][menuID] |= mask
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
	for key, departmentIDs := range scopeDepartments {
		if key.scope == "DEPARTMENT_TREE" {
			departmentIDs, err = s.expandDepartmentIDs(ctx, key.projectID, departmentIDs)
			if err != nil {
				return user, err
			}
		}
		user.ProjectDataScopes[key.projectID] = append(user.ProjectDataScopes[key.projectID], model.DataScopeGrant{RoleID: key.roleID, Scope: key.scope, DepartmentIDs: departmentIDs})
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
			user.ProjectDataScopes[projectID] = []model.DataScopeGrant{{Scope: "ALL"}}
		}
	}
	if user.ProjectAdmins[0] || slices.Contains(user.Roles, "admin") {
		user.Permissions = []string{"*:*:*"}
		user.ProjectPermissions[0] = []string{"*:*:*"}
	}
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
func (s *Store) TokenUser(ctx context.Context, value string) (model.User, error) {
	var userID int64
	if err := s.db.QueryRowContext(ctx, `SELECT user_id FROM auth_tokens WHERE token=? AND expires_at > NOW()`, value).Scan(&userID); err != nil {
		return model.User{}, err
	}
	user, err := s.UserByID(ctx, userID)
	if err != nil {
		return model.User{}, err
	}
	return s.enrichUser(ctx, user)
}

// RevokeToken 执行令牌，并保持调用方约定的输入、输出和错误边界。
func (s *Store) RevokeToken(ctx context.Context, value string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM auth_tokens WHERE token=?`, value)
	return err
}

// ListProjects 查询项目，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListProjects(ctx context.Context) ([]model.Project, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT project_id, code, name, COALESCE(description,''), COALESCE(base_url,''), enabled, system_id FROM projects ORDER BY project_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects := make([]model.Project, 0)
	for rows.Next() {
		var project model.Project
		var enabled int
		if err := rows.Scan(&project.ID, &project.Code, &project.Name, &project.Description, &project.BaseURL, &enabled, &project.SystemID); err != nil {
			return nil, err
		}
		project.Enabled = enabled == 1
		projects = append(projects, project)
	}
	return projects, rows.Err()
}

// ListBoundProjects 查询项目，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListBoundProjects(ctx context.Context) ([]model.Project, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT p.project_id, p.code, p.name, COALESCE(p.description,''), COALESCE(p.base_url,''), p.enabled, p.system_id FROM projects p JOIN campus_projects cp ON cp.project_id=p.project_id JOIN campuses c ON c.campus_id=cp.campus_id WHERE c.enabled=1 ORDER BY p.project_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects := make([]model.Project, 0)
	for rows.Next() {
		var project model.Project
		var enabled int
		if err := rows.Scan(&project.ID, &project.Code, &project.Name, &project.Description, &project.BaseURL, &enabled, &project.SystemID); err != nil {
			return nil, err
		}
		project.Enabled = enabled == 1
		projects = append(projects, project)
	}
	return projects, rows.Err()
}

// BoundProjectByID 执行标识，并保持调用方约定的输入、输出和错误边界。
func (s *Store) BoundProjectByID(ctx context.Context, projectID int64) (model.Project, error) {
	var project model.Project
	var enabled int
	err := s.db.QueryRowContext(ctx, `SELECT p.project_id, p.code, p.name, COALESCE(p.description,''), COALESCE(p.base_url,''), p.enabled, p.system_id FROM projects p WHERE p.project_id=? AND p.enabled=1 AND EXISTS (SELECT 1 FROM campus_projects cp JOIN campuses c ON c.campus_id=cp.campus_id WHERE cp.project_id=p.project_id AND c.enabled=1)`, projectID).Scan(&project.ID, &project.Code, &project.Name, &project.Description, &project.BaseURL, &enabled, &project.SystemID)
	project.Enabled = enabled == 1
	return project, err
}

// CreateProject 生成服务端控制的项目编码和系统标识，写入项目后返回数据库分配的主键。
func (s *Store) CreateProject(ctx context.Context, project model.Project) (model.Project, error) {
	code, systemID, err := generateProjectIdentifiers()
	if err != nil {
		return model.Project{}, err
	}
	project.Code = code
	project.SystemID = systemID
	result, err := s.db.ExecContext(ctx, `INSERT INTO projects(code, name, description, base_url, system_id, enabled) VALUES (?, ?, ?, ?, ?, ?)`, project.Code, project.Name, project.Description, project.BaseURL, project.SystemID, boolInt(project.Enabled))
	if err != nil {
		return model.Project{}, err
	}
	project.ID, err = result.LastInsertId()
	return project, err
}

// UpdateProject 仅更新项目可编辑字段，保留服务端生成的编码和系统标识不变。
func (s *Store) UpdateProject(ctx context.Context, project model.Project) error {
	_, err := s.db.ExecContext(ctx, `UPDATE projects SET name=?, description=?, base_url=?, enabled=? WHERE project_id=?`, project.Name, project.Description, project.BaseURL, boolInt(project.Enabled), project.ID)
	return err
}

// generateProjectIdentifiers 使用 128 位安全随机数同时生成短项目编码和完整系统标识，保证两者可关联且碰撞概率足够低。
func generateProjectIdentifiers() (string, string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", "", err
	}
	encoded := strings.ToUpper(hex.EncodeToString(value))
	return "PRJ-" + encoded[:16], "SYS-" + encoded, nil
}

// generateCampusCode 使用安全随机数生成固定八位院区编码，不足位数以前导零补齐。
func generateCampusCode() (string, error) {
	value, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%08d", value.Int64()), nil
}

// DeleteProject 在同一事务中先清理院区绑定再删除项目，任一步失败均回滚。
func (s *Store) DeleteProject(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM campus_projects WHERE project_id=?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE project_id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateMenu 创建菜单，并在同一事务内校验项目、父级和写入，避免并发产生孤儿节点。
func (s *Store) CreateMenu(ctx context.Context, menu model.Menu) (model.Menu, error) {
	if err := prepareMenuPermission(&menu); err != nil {
		return model.Menu{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Menu{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := validateMenuProjectTx(ctx, tx, menu.ProjectID); err != nil {
		return model.Menu{}, err
	}
	if err := validateMenuParentTx(ctx, tx, menu.ProjectID, menu.ParentID); err != nil {
		return model.Menu{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO project_menus(project_id, parent_id, menu_name, path, component, menu_type, module_code, custom_action, permission_code, icon, order_num, visible, status) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, menu.ProjectID, menu.ParentID, menu.Name, menu.Path, menu.Component, menu.MenuType, menu.ModuleCode, nullableString(menu.CustomAction), menu.Permission, menu.Icon, menu.OrderNum, menu.Visible, menu.Status)
	if err != nil {
		return model.Menu{}, err
	}
	menu.ID, err = result.LastInsertId()
	if err != nil {
		return model.Menu{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Menu{}, err
	}
	return menu, nil
}

// UpdateMenu 更新菜单，并在同一事务内校验层级不变量。
func (s *Store) UpdateMenu(ctx context.Context, menu model.Menu) error {
	if err := prepareMenuPermission(&menu); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := validateMenuProjectTx(ctx, tx, menu.ProjectID); err != nil {
		return err
	}
	var currentParent int64
	if err := tx.QueryRowContext(ctx, `SELECT parent_id FROM project_menus WHERE menu_id=? AND project_id=? FOR UPDATE`, menu.ID, menu.ProjectID).Scan(&currentParent); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if menu.ParentID == menu.ID {
		return ErrConflict
	}
	if err := validateMenuParentTx(ctx, tx, menu.ProjectID, menu.ParentID); err != nil {
		return err
	}
	if menu.MenuType == "F" {
		var children int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_menus WHERE project_id=? AND parent_id=?`, menu.ProjectID, menu.ID).Scan(&children); err != nil {
			return err
		}
		if children > 0 {
			return ErrConflict
		}
	}
	if menu.ParentID > 0 {
		contains, err := menuParentContainsTx(ctx, tx, menu.ProjectID, menu.ParentID, menu.ID)
		if err != nil {
			return err
		}
		if contains {
			return ErrConflict
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE project_menus SET parent_id=?, menu_name=?, path=?, component=?, menu_type=?, module_code=?, custom_action=?, permission_code=?, icon=?, order_num=?, visible=?, status=? WHERE menu_id=? AND project_id=?`, menu.ParentID, menu.Name, menu.Path, menu.Component, menu.MenuType, menu.ModuleCode, nullableString(menu.CustomAction), menu.Permission, menu.Icon, menu.OrderNum, menu.Visible, menu.Status, menu.ID, menu.ProjectID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteMenu 仅允许删除叶子菜单，并在事务内保持授权与菜单的一致性。
func (s *Store) DeleteMenu(ctx context.Context, projectID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM project_menus WHERE menu_id=? AND project_id=? FOR UPDATE`, id, projectID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	var children int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_menus WHERE project_id=? AND parent_id=?`, projectID, id).Scan(&children); err != nil {
		return err
	}
	if children > 0 {
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `DELETE rmp FROM role_menu_permissions rmp JOIN project_menus pm ON pm.menu_id=rmp.menu_id WHERE pm.menu_id=? AND pm.project_id=?`, id, projectID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_menus WHERE menu_id=? AND project_id=?`, id, projectID); err != nil {
		return err
	}
	return tx.Commit()
}

// prepareMenuPermission 校验菜单输入并生成服务端权限编码。
func prepareMenuPermission(menu *model.Menu) error {
	menu.MenuType = strings.ToUpper(defaultValue(menu.MenuType, "C"))
	if menu.MenuType != "M" && menu.MenuType != "C" && menu.MenuType != "F" {
		return errors.New("invalid menu type")
	}
	menu.Name = strings.TrimSpace(menu.Name)
	if menu.Name == "" {
		return errors.New("menu name is required")
	}
	menu.ModuleCode = authz.NormalizeBusinessCode(menu.ModuleCode)
	if menu.ModuleCode == "" {
		return errors.New("module code is required")
	}
	if menu.OrderNum < 0 {
		return errors.New("order number must not be negative")
	}
	if menu.Visible != "" && menu.Visible != "0" && menu.Visible != "1" {
		return errors.New("invalid visible value")
	}
	if menu.Status != "" && menu.Status != "0" && menu.Status != "1" {
		return errors.New("invalid status value")
	}
	menu.Visible = defaultValue(menu.Visible, "0")
	menu.Status = defaultValue(menu.Status, "0")
	menu.CustomAction = authz.NormalizeBusinessCode(menu.CustomAction)
	actionCode := authz.MenuOnlyMask
	if menu.MenuType == "F" {
		if menu.CustomAction == "" {
			return errors.New("custom action is required for button menus")
		}
		actionCode = menu.CustomAction
	} else {
		menu.CustomAction = ""
	}
	menu.Permission = authz.BusinessCode(menu.ProjectID, menu.ModuleCode, actionCode)
	return nil
}

// validateMenuProjectTx 锁定并验证启用项目。
func validateMenuProjectTx(ctx context.Context, tx *sql.Tx, projectID int64) error {
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM projects WHERE project_id=? AND enabled=1 FOR UPDATE`, projectID).Scan(&exists); err != nil {
		return ErrNotFound
	}
	return nil
}

// validateMenuParentTx 验证父级同项目且不是按钮节点。
func validateMenuParentTx(ctx context.Context, tx *sql.Tx, projectID, parentID int64) error {
	if parentID <= 0 {
		return nil
	}
	var menuType string
	if err := tx.QueryRowContext(ctx, `SELECT menu_type FROM project_menus WHERE menu_id=? AND project_id=? FOR UPDATE`, parentID, projectID).Scan(&menuType); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if strings.EqualFold(menuType, "F") {
		return ErrConflict
	}
	return nil
}

// menuParentContainsTx 判断候选父级是否位于目标节点的子树中。
func menuParentContainsTx(ctx context.Context, tx *sql.Tx, projectID, candidateParentID, targetID int64) (bool, error) {
	seen := map[int64]bool{}
	for current := candidateParentID; current > 0; {
		if current == targetID {
			return true, nil
		}
		if seen[current] {
			return false, ErrConflict
		}
		seen[current] = true
		var parentID int64
		if err := tx.QueryRowContext(ctx, `SELECT parent_id FROM project_menus WHERE menu_id=? AND project_id=?`, current, projectID).Scan(&parentID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, ErrNotFound
			}
			return false, err
		}
		current = parentID
	}
	return false, nil
}

// validateMenuScope 保留给其他调用方的项目/父级范围校验。
func (s *Store) validateMenuScope(ctx context.Context, projectID, parentID int64) error {
	if projectID <= 0 {
		return ErrNotFound
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM projects WHERE project_id=? AND enabled=1 LIMIT 1`, projectID).Scan(&exists); err != nil {
		return ErrNotFound
	}
	if parentID <= 0 {
		return nil
	}
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM project_menus WHERE menu_id=? AND project_id=? LIMIT 1`, parentID, projectID).Scan(&exists); err != nil {
		return ErrNotFound
	}
	return nil
}

// validateDepartmentScope 校验部门数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Store) validateDepartmentScope(ctx context.Context, projectID, departmentID, parentID int64) error {
	if projectID <= 0 {
		return errors.New("必须选择所属项目")
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM projects WHERE project_id=? AND enabled=1 LIMIT 1`, projectID).Scan(&exists); err != nil {
		return errors.New("所属项目不存在或已停用")
	}
	if parentID <= 0 {
		return nil
	}
	depth := 1
	currentID := parentID
	visited := make(map[int64]bool)
	for currentID > 0 {
		if currentID == departmentID {
			return errors.New("上级部门不能选择当前部门或其下级部门")
		}
		if visited[currentID] {
			return errors.New("部门层级存在循环，请重新选择上级部门")
		}
		visited[currentID] = true
		var nextParentID int64
		if err := s.db.QueryRowContext(ctx, `SELECT parent_id FROM departments WHERE dept_id=? AND project_id=? LIMIT 1`, currentID, projectID).Scan(&nextParentID); err != nil {
			return errors.New("上级部门不存在或不属于当前项目")
		}
		depth++
		if depth > 3 {
			return errors.New("部门最多维护三级，三级部门不能继续添加下级")
		}
		currentID = nextParentID
	}
	return nil
}

// ListTable 查询表格，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListTable(ctx context.Context, table string) ([]map[string]any, error) {
	query, ok := exposedTableQueries[table]
	if !ok {
		return nil, fmt.Errorf("table %q is not exposed", table)
	}
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		record := make(map[string]any, len(columns))
		for i, column := range columns {
			if bytes, ok := values[i].([]byte); ok {
				record[column] = string(bytes)
			} else {
				record[column] = values[i]
			}
		}
		result = append(result, record)
	}
	return result, rows.Err()
}

// ListTableForProject 查询表格，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListTableForProject(ctx context.Context, table string, projectID int64) ([]map[string]any, error) {
	rows, err := s.ListTable(ctx, table)
	if err != nil || (table != "roles" && table != "departments" && table != "users" && table != "medications") {
		return rows, err
	}
	if table == "users" {
		roleRows, roleErr := s.db.QueryContext(ctx, `SELECT role_id FROM roles WHERE project_id=?`, projectID)
		if roleErr != nil {
			return nil, roleErr
		}
		projectRoles := make(map[string]bool)
		for roleRows.Next() {
			var roleID string
			if err := roleRows.Scan(&roleID); err != nil {
				roleRows.Close()
				return nil, err
			}
			projectRoles[roleID] = true
		}
		if err := roleRows.Err(); err != nil {
			roleRows.Close()
			return nil, err
		}
		if err := roleRows.Close(); err != nil {
			return nil, err
		}
		filtered := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			roleIDs := filterProjectRoleIDs(fmt.Sprint(row["role_ids"]), projectRoles)
			if roleIDs == "" {
				continue
			}
			row["role_ids"] = roleIDs
			filtered = append(filtered, row)
		}
		return filtered, nil
	}
	filtered := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if intValue(fmt.Sprint(row["project_id"])) == projectID {
			filtered = append(filtered, row)
		}
	}
	return filtered, nil
}

func validateAdminPassword(password string, required bool) error {
	if password == "" {
		if required {
			return errors.New("密码不能为空")
		}
		return nil
	}
	if utf8.RuneCountInString(password) < 8 {
		return errors.New("密码至少需要8个字符")
	}
	if len([]byte(password)) > 72 {
		return errors.New("密码不能超过72个字节")
	}
	return nil
}

func filterProjectRoleIDs(roleIDs string, projectRoles map[string]bool) string {
	filtered := make([]string, 0)
	for roleID := range strings.SplitSeq(roleIDs, ",") {
		roleID = strings.TrimSpace(roleID)
		if roleID != "" && projectRoles[roleID] {
			filtered = append(filtered, roleID)
		}
	}
	return strings.Join(filtered, ",")
}

// CreateAdminResource 创建资源，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateAdminResource(ctx context.Context, resource string, values map[string]string) (int64, error) {
	switch resource {
	case "campuses":
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return 0, err
		}
		defer func() { _ = tx.Rollback() }()
		var result sql.Result
		for attempt := 0; attempt < 12; attempt++ {
			code, generateErr := generateCampusCode()
			if generateErr != nil {
				return 0, generateErr
			}
			result, err = tx.ExecContext(ctx, `INSERT INTO campuses(code, name, description, enabled) VALUES (?, ?, ?, ?)`, code, values["name"], values["description"], boolValue(defaultValue(values["enabled"], "true")))
			if err == nil {
				break
			}
			var mysqlErr *mysql.MySQLError
			if !errors.As(err, &mysqlErr) || mysqlErr.Number != 1062 {
				return 0, err
			}
		}
		if err != nil {
			return 0, errors.New("unable to generate a unique campus code")
		}
		id, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		if err := syncCampusProjects(ctx, tx, id, values["projectIds"]); err != nil {
			return 0, err
		}
		return id, tx.Commit()
	case "users":
		userValues, err := s.normalizedAdminUserValues(ctx, values)
		if err != nil {
			return 0, err
		}
		password := values["password"]
		if err := validateAdminPassword(password, true); err != nil {
			return 0, err
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return 0, err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return 0, err
		}
		defer func() { _ = tx.Rollback() }()
		result, err := tx.ExecContext(ctx, `INSERT INTO users(user_name, employee_no, password_hash, nick_name, real_name, dept_id, phonenumber, email, avatar, sex, status, hospital_code, hospital_rdn, hospital_name) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, userValues.employeeNo, userValues.employeeNo, string(hash), userValues.realName, userValues.realName, userValues.departmentID, values["phonenumber"], values["email"], values["avatar"], defaultValue(values["sex"], "0"), defaultValue(values["status"], "0"), values["hospitalCode"], values["hospitalRdn"], values["hospitalName"])
		if err != nil {
			return 0, err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		if err := syncUserRoles(ctx, tx, id, userValues.projectID, userValues.roleIDs); err != nil {
			return 0, err
		}
		return id, tx.Commit()
	case "roles":
		projectID := intValue(values["projectId"])
		if projectID <= 0 {
			return 0, errors.New("project is required")
		}
		var exists int
		if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM projects WHERE project_id=? AND enabled=1 LIMIT 1`, projectID).Scan(&exists); err != nil {
			return 0, ErrNotFound
		}
		isAdmin := values["actorIsSuperAdmin"] == "1" && boolValue(values["isAdmin"])
		parentRoleID := intValue(values["parentRoleId"])
		if isAdmin {
			parentRoleID = 0
		}
		roleLevel, err := s.roleLevelForParent(ctx, projectID, parentRoleID, isAdmin)
		if err != nil {
			return 0, err
		}
		dataScope, err := normalizedDataScope(values["dataScope"], isAdmin)
		if err != nil {
			return 0, err
		}
		canDelegate := isAdmin || boolValue(values["canDelegate"])
		validFrom, validUntil, err := normalizedTimeRange(values["validFrom"], values["validUntil"])
		if err != nil {
			return 0, err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return 0, err
		}
		defer func() { _ = tx.Rollback() }()
		roleKey := strings.TrimSpace(values["roleKey"])
		if roleKey == "" {
			roleKey = fmt.Sprintf("P%d_PENDING_%d", projectID, time.Now().UnixNano())
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO roles(project_id, parent_role_id, role_name, role_key, is_admin, role_level, can_delegate, data_scope, valid_from, valid_until, status, remark) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, projectID, parentRoleID, values["roleName"], roleKey, isAdmin, roleLevel, canDelegate, dataScope, validFrom, validUntil, defaultValue(values["status"], "0"), values["remark"])
		if err != nil {
			return 0, err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		if strings.TrimSpace(values["roleKey"]) == "" {
			roleKey = fmt.Sprintf("P%d_R%d", projectID, id)
			if _, err := tx.ExecContext(ctx, `UPDATE roles SET role_key=? WHERE role_id=?`, roleKey, id); err != nil {
				return 0, err
			}
		}
		if err := syncRoleMenuGrants(ctx, tx, id, projectID, values["menuGrants"], isAdmin, validFrom, validUntil); err != nil {
			return 0, err
		}
		departmentIDs := values["departmentIds"]
		if dataScope == "SELF" {
			departmentIDs = ""
		}
		if err := syncRoleDepartments(ctx, tx, id, projectID, departmentIDs, isAdmin); err != nil {
			return 0, err
		}
		if err := syncRoleDelegation(ctx, tx, id, projectID, parentRoleID, validFrom, validUntil); err != nil {
			return 0, err
		}
		if err := tx.Commit(); err != nil {
			return 0, err
		}
		return id, nil
	case "departments":
		projectID := intValue(values["projectId"])
		parentID := intValue(values["parentId"])
		if err := s.validateDepartmentScope(ctx, projectID, 0, parentID); err != nil {
			return 0, err
		}
		result, err := s.db.ExecContext(ctx, `INSERT INTO departments(project_id, parent_id, dept_name, order_num, status) VALUES (?, ?, ?, ?, ?)`, projectID, parentID, values["deptName"], intValue(values["orderNum"]), defaultValue(values["status"], "0"))
		if err != nil {
			return 0, err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		code := fmt.Sprintf("%d:%d", projectID, id)
		if _, err := s.db.ExecContext(ctx, `UPDATE departments SET dept_code=? WHERE dept_id=?`, code, id); err != nil {
			return 0, err
		}
		return id, nil
	case "dictionaries":
		dictName := strings.TrimSpace(values["dictName"])
		dictType := strings.TrimSpace(values["dictType"])
		if dictName == "" || dictType == "" {
			return 0, errors.New("dictionary name and type are required")
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return 0, err
		}
		defer func() { _ = tx.Rollback() }()
		result, err := tx.ExecContext(ctx, `INSERT INTO dict_types(dict_name, dict_type, status, remark) VALUES (?, ?, ?, ?)`, dictName, dictType, defaultValue(values["status"], "0"), values["remark"])
		if err != nil {
			return 0, err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		if err := s.syncProjectDictionaryProjection(ctx, tx); err != nil {
			return 0, err
		}
		return id, tx.Commit()
	case "dictionary-items":
		dictType := strings.TrimSpace(values["dictType"])
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return 0, err
		}
		defer func() { _ = tx.Rollback() }()
		if err := ensureDictionaryType(ctx, tx, dictType); err != nil {
			return 0, err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO dict_data(dict_sort, dict_label, dict_value, dict_type, status, remark) VALUES (?, ?, ?, ?, ?, ?)`, intValue(values["dictSort"]), values["dictLabel"], values["dictValue"], dictType, defaultValue(values["status"], "0"), values["remark"])
		if err != nil {
			return 0, err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		if err := s.syncProjectDictionaryProjection(ctx, tx); err != nil {
			return 0, err
		}
		return id, tx.Commit()
	case "medications":
		projectID := intValue(values["projectId"])
		drugCode := strings.TrimSpace(values["drugCode"])
		drugName := strings.TrimSpace(values["drugName"])
		if projectID <= 0 || drugCode == "" || drugName == "" {
			return 0, errors.New("project, drug code and drug name are required")
		}
		result, err := s.db.ExecContext(ctx, `INSERT INTO medications(
			project_id, drug_code, drug_name, generic_name, pinyin_code, specification, dosage_form,
			unit, manufacturer, approval_number, category, status, remark
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, projectID, drugCode, drugName,
			nullableString(values["genericName"]), nullableString(values["pinyinCode"]), nullableString(values["specification"]),
			nullableString(values["dosageForm"]), nullableString(values["unit"]), nullableString(values["manufacturer"]),
			nullableString(values["approvalNumber"]), nullableString(values["category"]), defaultValue(values["status"], "0"),
			nullableString(values["remark"]))
		if err != nil {
			return 0, err
		}
		return result.LastInsertId()
	case "files":
		result, err := s.db.ExecContext(ctx, `INSERT INTO files(original_name, object_key, url, content_type, size_bytes, uploaded_by) VALUES (?, ?, ?, ?, ?, ?)`, values["originalName"], values["objectKey"], values["url"], values["contentType"], intValue(values["sizeBytes"]), intValue(values["uploadedBy"]))
		if err != nil {
			return 0, err
		}
		return result.LastInsertId()
	case "configs":
		result, err := s.db.ExecContext(ctx, `INSERT INTO configs(config_name, config_key, config_value, config_type, remark) VALUES (?, ?, ?, ?, ?)`, values["configName"], values["configKey"], values["configValue"], defaultValue(values["configType"], "Y"), values["remark"])
		if err != nil {
			return 0, err
		}
		return result.LastInsertId()
	default:
		return 0, errors.New("resource is read-only or unsupported")
	}
}

// UpdateAdminResource 更新资源，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateAdminResource(ctx context.Context, resource string, id int64, values map[string]string) error {
	switch resource {
	case "campuses":
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		_, err = tx.ExecContext(ctx, `UPDATE campuses SET name=?, description=?, enabled=? WHERE campus_id=?`, values["name"], values["description"], boolValue(defaultValue(values["enabled"], "true")), id)
		if err != nil {
			return err
		}
		if err := syncCampusProjects(ctx, tx, id, values["projectIds"]); err != nil {
			return err
		}
		return tx.Commit()
	case "users":
		userValues, err := s.normalizedAdminUserValues(ctx, values)
		if err != nil {
			return err
		}
		query := `UPDATE users SET user_name=?, employee_no=?, nick_name=?, real_name=?, dept_id=?, phonenumber=?, email=?, avatar=?, sex=?, status=?, hospital_code=?, hospital_rdn=?, hospital_name=?`
		args := []any{userValues.employeeNo, userValues.employeeNo, userValues.realName, userValues.realName, userValues.departmentID, values["phonenumber"], values["email"], values["avatar"], defaultValue(values["sex"], "0"), defaultValue(values["status"], "0"), values["hospitalCode"], values["hospitalRdn"], values["hospitalName"]}
		passwordChanged := values["password"] != ""
		if err := validateAdminPassword(values["password"], false); err != nil {
			return err
		}
		if passwordChanged {
			hash, err := bcrypt.GenerateFromPassword([]byte(values["password"]), bcrypt.DefaultCost)
			if err != nil {
				return err
			}
			query += `, password_hash=?`
			args = append(args, string(hash))
		}
		query += ` WHERE user_id=?`
		args = append(args, id)
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
		if err := syncUserRoles(ctx, tx, id, userValues.projectID, userValues.roleIDs); err != nil {
			return err
		}
		if passwordChanged || defaultValue(values["status"], "0") == "1" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM auth_tokens WHERE user_id=?`, id); err != nil {
				return err
			}
		}
		return tx.Commit()
	case "roles":
		projectID := intValue(values["projectId"])
		var currentAdmin bool
		if err := s.db.QueryRowContext(ctx, `SELECT is_admin FROM roles WHERE role_id=? AND project_id=?`, id, projectID).Scan(&currentAdmin); err != nil {
			return ErrNotFound
		}
		actorIsSuperAdmin := values["actorIsSuperAdmin"] == "1"
		if currentAdmin && !actorIsSuperAdmin {
			return errors.New("project administrator roles can only be changed by the platform administrator")
		}
		isAdmin := currentAdmin
		if actorIsSuperAdmin {
			isAdmin = boolValue(values["isAdmin"])
		}
		parentRoleID := intValue(values["parentRoleId"])
		if isAdmin {
			parentRoleID = 0
		}
		if parentRoleID == id {
			return errors.New("role cannot delegate to itself")
		}
		if cycle, err := s.roleParentCreatesCycle(ctx, projectID, id, parentRoleID); err != nil {
			return err
		} else if cycle {
			return errors.New("role delegation cannot contain a cycle")
		}
		roleLevel, err := s.roleLevelForParent(ctx, projectID, parentRoleID, isAdmin)
		if err != nil {
			return err
		}
		dataScope, err := normalizedDataScope(values["dataScope"], isAdmin)
		if err != nil {
			return err
		}
		canDelegate := isAdmin || boolValue(values["canDelegate"])
		validFrom, validUntil, err := normalizedTimeRange(values["validFrom"], values["validUntil"])
		if err != nil {
			return err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err := validateExistingRoleDescendantValidity(ctx, tx, projectID, id, values["validFrom"], values["validUntil"]); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE roles SET parent_role_id=?, role_name=?, is_admin=?, role_level=?, can_delegate=?, data_scope=?, valid_from=?, valid_until=?, status=?, remark=? WHERE role_id=? AND project_id=?`, parentRoleID, values["roleName"], isAdmin, roleLevel, canDelegate, dataScope, validFrom, validUntil, defaultValue(values["status"], "0"), values["remark"], id, projectID)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil {
			return err
		} else if affected == 0 {
			return ErrNotFound
		}
		if err := syncRoleMenuGrants(ctx, tx, id, projectID, values["menuGrants"], isAdmin, validFrom, validUntil); err != nil {
			return err
		}
		departmentIDs := values["departmentIds"]
		if dataScope == "SELF" {
			departmentIDs = ""
		}
		if err := syncRoleDepartments(ctx, tx, id, projectID, departmentIDs, isAdmin); err != nil {
			return err
		}
		if err := syncRoleDelegation(ctx, tx, id, projectID, parentRoleID, validFrom, validUntil); err != nil {
			return err
		}
		return tx.Commit()
	case "departments":
		projectID := intValue(values["projectId"])
		parentID := intValue(values["parentId"])
		if err := s.validateDepartmentScope(ctx, projectID, id, parentID); err != nil {
			return err
		}
		_, err := s.db.ExecContext(ctx, `UPDATE departments SET parent_id=?, dept_name=?, order_num=?, status=? WHERE dept_id=? AND project_id=?`, parentID, values["deptName"], intValue(values["orderNum"]), defaultValue(values["status"], "0"), id, projectID)
		return err
	case "dictionaries":
		dictName := strings.TrimSpace(values["dictName"])
		dictType := strings.TrimSpace(values["dictType"])
		if dictName == "" || dictType == "" {
			return errors.New("dictionary name and type are required")
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		var previousType string
		if err := tx.QueryRowContext(ctx, `SELECT dict_type FROM dict_types WHERE dict_id=? FOR UPDATE`, id).Scan(&previousType); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE dict_types SET dict_name=?, dict_type=?, status=?, remark=? WHERE dict_id=?`, dictName, dictType, defaultValue(values["status"], "0"), values["remark"], id); err != nil {
			return err
		}
		if previousType != dictType {
			if _, err := tx.ExecContext(ctx, `UPDATE dict_data SET dict_type=? WHERE dict_type=?`, dictType, previousType); err != nil {
				return err
			}
		}
		if err := s.syncProjectDictionaryProjection(ctx, tx); err != nil {
			return err
		}
		return tx.Commit()
	case "dictionary-items":
		dictType := strings.TrimSpace(values["dictType"])
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM dict_data WHERE dict_code=? FOR UPDATE`, id).Scan(&exists); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if err := ensureDictionaryType(ctx, tx, dictType); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE dict_data SET dict_sort=?, dict_label=?, dict_value=?, dict_type=?, status=?, remark=? WHERE dict_code=?`, intValue(values["dictSort"]), values["dictLabel"], values["dictValue"], dictType, defaultValue(values["status"], "0"), values["remark"], id); err != nil {
			return err
		}
		if err := s.syncProjectDictionaryProjection(ctx, tx); err != nil {
			return err
		}
		return tx.Commit()
	case "medications":
		projectID := intValue(values["projectId"])
		drugCode := strings.TrimSpace(values["drugCode"])
		drugName := strings.TrimSpace(values["drugName"])
		if projectID <= 0 || drugCode == "" || drugName == "" {
			return errors.New("project, drug code and drug name are required")
		}
		result, err := s.db.ExecContext(ctx, `UPDATE medications SET drug_code=?, drug_name=?, generic_name=?,
			pinyin_code=?, specification=?, dosage_form=?, unit=?, manufacturer=?, approval_number=?, category=?,
			status=?, remark=? WHERE medication_id=? AND project_id=?`, drugCode, drugName,
			nullableString(values["genericName"]), nullableString(values["pinyinCode"]), nullableString(values["specification"]),
			nullableString(values["dosageForm"]), nullableString(values["unit"]), nullableString(values["manufacturer"]),
			nullableString(values["approvalNumber"]), nullableString(values["category"]), defaultValue(values["status"], "0"),
			nullableString(values["remark"]), id, projectID)
		if err != nil {
			return err
		}
		if affected, err := result.RowsAffected(); err != nil {
			return err
		} else if affected == 0 {
			return ErrNotFound
		}
		return nil
	case "files":
		_, err := s.db.ExecContext(ctx, `UPDATE files SET original_name=?, object_key=?, url=?, content_type=?, size_bytes=? WHERE file_id=?`, values["originalName"], values["objectKey"], values["url"], values["contentType"], intValue(values["sizeBytes"]), id)
		return err
	case "configs":
		_, err := s.db.ExecContext(ctx, `UPDATE configs SET config_name=?, config_key=?, config_value=?, config_type=?, remark=? WHERE config_id=?`, values["configName"], values["configKey"], values["configValue"], defaultValue(values["configType"], "Y"), values["remark"], id)
		return err
	default:
		return errors.New("resource is read-only or unsupported")
	}
}

// DeleteAdminResource 删除资源，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteAdminResource(ctx context.Context, resource string, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if resource == "dictionaries" {
		var dictType string
		if err := tx.QueryRowContext(ctx, `SELECT dict_type FROM dict_types WHERE dict_id=? FOR UPDATE`, id).Scan(&dictType); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM dict_data WHERE dict_type=?`, dictType); err != nil {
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

// WriteAuditLog 写入审计日志，并保持调用方约定的输入、输出和错误边界。
func (s *Store) WriteAuditLog(ctx context.Context, user model.User, module, action, method, path, detail, ip string) error {
	encodedDetail, err := json.Marshal(map[string]string{"message": detail})
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, module, action, method, path, ip, encodedDetail)
	return err
}

// intValue 把去除空白后的十进制文本转换为 int64，格式无效时按零值处理。
func intValue(value string) int64 {
	parsed, _ := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return parsed
}

// defaultValue 在输入为空白时返回默认值，否则保留原始输入。
func defaultValue(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// nullableString 把空白文本转换为数据库 NULL，非空值保持原样。
func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

// boolValue 兼容表单常见的 1、true、on 和 yes 表示法，其余输入均视为 false。
func boolValue(value string) bool {
	value = strings.TrimSpace(strings.ToLower(value))
	return value == "1" || value == "true" || value == "on" || value == "yes"
}

// ProjectBySystemID 执行系统标识，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ProjectBySystemID(ctx context.Context, systemID string) (model.Project, error) {
	var project model.Project
	var enabled int
	err := s.db.QueryRowContext(ctx, `SELECT project_id, code, name, COALESCE(description,''), COALESCE(base_url,''), enabled, system_id FROM projects WHERE system_id=? AND enabled=1`, systemID).Scan(&project.ID, &project.Code, &project.Name, &project.Description, &project.BaseURL, &enabled, &project.SystemID)
	project.Enabled = enabled == 1
	return project, err
}

// ProjectMenus 执行菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ProjectMenus(ctx context.Context, projectID int64) ([]model.Menu, error) {
	return s.listProjectMenus(ctx, projectID, true)
}

// ListProjectMenus 查询菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListProjectMenus(ctx context.Context, projectID int64) ([]model.Menu, error) {
	return s.listProjectMenus(ctx, projectID, false)
}

// ListDepartments 查询部门，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDepartments(ctx context.Context, projectID int64) ([]model.Department, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT dept_id, project_id, parent_id, dept_name, COALESCE(dept_code,''), order_num, status FROM departments WHERE project_id=? ORDER BY order_num, dept_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	departments := make([]model.Department, 0)
	for rows.Next() {
		var department model.Department
		if err := rows.Scan(&department.ID, &department.ProjectID, &department.ParentID, &department.Name, &department.Code, &department.OrderNum, &department.Status); err != nil {
			return nil, err
		}
		departments = append(departments, department)
	}
	return departments, rows.Err()
}

// expandDepartmentIDs 执行部门，并保持调用方约定的输入、输出和错误边界。
func (s *Store) expandDepartmentIDs(ctx context.Context, projectID int64, roots []int64) ([]int64, error) {
	departments, err := s.ListDepartments(ctx, projectID)
	if err != nil {
		return nil, err
	}
	children := make(map[int64][]int64)
	for _, department := range departments {
		children[department.ParentID] = append(children[department.ParentID], department.ID)
	}
	selected := make(map[int64]bool)
	queue := append([]int64(nil), roots...)
	for len(queue) > 0 {
		departmentID := queue[0]
		queue = queue[1:]
		if selected[departmentID] {
			continue
		}
		selected[departmentID] = true
		queue = append(queue, children[departmentID]...)
	}
	result := make([]int64, 0, len(selected))
	for _, department := range departments {
		if selected[department.ID] {
			result = append(result, department.ID)
		}
	}
	return result, nil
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

// ListRoles 查询角色，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListRoles(ctx context.Context, projectID int64) ([]model.Role, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT role_id, project_id, parent_role_id, role_name, role_key, is_admin, role_level, can_delegate, data_scope, COALESCE(DATE_FORMAT(valid_from, '%Y-%m-%dT%H:%i'), ''), COALESCE(DATE_FORMAT(valid_until, '%Y-%m-%dT%H:%i'), ''), status, COALESCE(remark,'') FROM roles WHERE project_id=? ORDER BY role_level, role_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := make([]model.Role, 0)
	for rows.Next() {
		var role model.Role
		if err := rows.Scan(&role.ID, &role.ProjectID, &role.ParentRoleID, &role.Name, &role.Key, &role.IsAdmin, &role.RoleLevel, &role.CanDelegate, &role.DataScope, &role.ValidFrom, &role.ValidUntil, &role.Status, &role.Remark); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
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

// listProjectMenus 查询菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) listProjectMenus(ctx context.Context, projectID int64, activeOnly bool) ([]model.Menu, error) {
	query := `SELECT menu_id, project_id, parent_id, menu_name, path, COALESCE(component,''), menu_type, COALESCE(module_code,''), COALESCE(custom_action,''), COALESCE(permission_code,''), COALESCE(icon,''), order_num, visible, status FROM project_menus WHERE project_id=?`
	if activeOnly {
		query += ` AND visible='0' AND status='0'`
	}
	query += ` ORDER BY order_num, menu_id`
	rows, err := s.db.QueryContext(ctx, query, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	menus := make([]model.Menu, 0)
	for rows.Next() {
		var menu model.Menu
		if err := rows.Scan(&menu.ID, &menu.ProjectID, &menu.ParentID, &menu.Name, &menu.Path, &menu.Component, &menu.MenuType, &menu.ModuleCode, &menu.CustomAction, &menu.Permission, &menu.Icon, &menu.OrderNum, &menu.Visible, &menu.Status); err != nil {
			return nil, err
		}
		menus = append(menus, menu)
	}
	return menus, rows.Err()
}

// PlatformMenus 执行菜单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) PlatformMenus(ctx context.Context) ([]model.PortalMenu, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT menu_id, group_key, group_name, menu_name, path, COALESCE(permission_code,''), COALESCE(icon,''), order_num, visible, status FROM platform_menus WHERE visible='0' AND status='0' ORDER BY group_order, order_num, menu_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	menus := make([]model.PortalMenu, 0)
	for rows.Next() {
		var menu model.PortalMenu
		if err := rows.Scan(&menu.ID, &menu.GroupKey, &menu.GroupName, &menu.Name, &menu.Path, &menu.Permission, &menu.Icon, &menu.OrderNum, &menu.Visible, &menu.Status); err != nil {
			return nil, err
		}
		menus = append(menus, menu)
	}
	return menus, rows.Err()
}

// scanUser 扫描并转换用户，并保持调用方约定的输入、输出和错误边界。
func scanUser(row interface{ Scan(...any) error }) (model.User, error) {
	var user model.User
	err := row.Scan(&user.ID, &user.Username, &user.EmployeeNo, &user.PasswordHash, &user.RealName, &user.NickName, &user.DeptID, &user.DeptName, &user.Phone, &user.Email, &user.Avatar, &user.Sex, &user.Status, &user.HospitalCode, &user.HospitalRDN, &user.HospitalName, &user.CreatedAt)
	return user, err
}

// boolInt 把布尔值转换为数据库使用的 1 或 0。
func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func displayUserName(user model.User) string {
	if strings.TrimSpace(user.RealName) != "" {
		return strings.TrimSpace(user.RealName)
	}
	return strings.TrimSpace(user.Username)
}

func isDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

func writeTriageAudit(ctx context.Context, executor sqlExecutor, user model.User, event triage.AuditEvent, metadata map[string]any) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return nil
	}
	detailFields := map[string]any{"message": event.Detail}
	for key, value := range metadata {
		detailFields[key] = value
	}
	detail, err := json.Marshal(detailFields)
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}

func (s *Store) getMassCasualtyEvent(ctx context.Context, projectID, eventID int64, user model.User) (triage.MassCasualtyEvent, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+massCasualtyEventSelect+" FROM mass_casualty_events e WHERE e.project_id=? AND e.event_id=? AND e.status='ACTIVE'", projectID, eventID)
	event, err := scanMassCasualtyEvent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return triage.MassCasualtyEvent{}, ErrNotFound
	}
	if err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	if !authz.CanAccessRow(user, projectID, event.DepartmentID, event.OwnerUserID) {
		return triage.MassCasualtyEvent{}, ErrAccessDenied
	}
	return event, nil
}

func preTriageDictionaryLabel(ctx context.Context, tx *sql.Tx, projectID int64, code string, typeCodes []string) string {
	_ = ctx
	_ = tx
	_ = projectID
	_ = typeCodes
	return strings.TrimSpace(code)
}

type massCasualtyScanner interface {
	Scan(...any) error
}

func scanMassCasualtyEvent(scanner massCasualtyScanner) (triage.MassCasualtyEvent, error) {
	var event triage.MassCasualtyEvent
	if err := scanner.Scan(
		&event.ID, &event.ProjectID, &event.OccurredAt, &event.EventTypeCode,
		&event.Location, &event.Content, &event.BatchCount, &event.PeopleCount,
		&event.DepartmentID, &event.OwnerUserID, &event.Status, &event.Version,
		&event.CreatedAt, &event.UpdatedAt,
	); err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	return event, nil
}

const massCasualtyEventSelect = `e.event_id, e.project_id,
	DATE_FORMAT(e.occurred_at, '%Y-%m-%d %H:%i:%s'), e.event_type_code,
	e.location, COALESCE(e.content, ''), e.batch_count, e.people_count,
	e.department_id, e.owner_user_id, e.status, e.version,
	DATE_FORMAT(e.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(e.update_time, '%Y-%m-%d %H:%i:%s')`

// 与 registrationstore 同名 helper 保持一致（域拆分过渡期各包一份）。
func registrationScope(user model.User, projectID int64, alias string) (string, []any) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return "", nil
	}
	grants := user.ProjectDataScopes[projectID]
	if len(grants) == 0 {
		return "1=0", nil
	}
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	clauses := make([]string, 0)
	args := make([]any, 0)
	for _, grant := range grants {
		switch grant.Scope {
		case "ALL":
			return "", nil
		case "SELF":
			clauses, args = append(clauses, prefix+"owner_user_id=?"), append(args, user.ID)
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			if len(grant.DepartmentIDs) == 0 {
				continue
			}
			placeholders := make([]string, len(grant.DepartmentIDs))
			for index, departmentID := range grant.DepartmentIDs {
				placeholders[index] = "?"
				args = append(args, departmentID)
			}
			clauses = append(clauses, prefix+"department_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		return "1=0", nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}

// 与 registrationstore 同名 helper 保持一致（域拆分过渡期各包一份）。
func expectAffected(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// 与 registrationstore 同名 helper 保持一致（域拆分过渡期各包一份）。
func projectDepartmentID(ctx context.Context, executor sqlExecutor, projectID, departmentID int64) (int64, error) {
	_ = ctx
	_ = executor
	if projectID <= 0 || departmentID <= 0 {
		return 0, nil
	}
	// Department IDs come from the authenticated platform identity and are stored as external identifiers.
	return departmentID, nil
}

// 与 registrationstore 同名 helper 保持一致（域拆分过渡期各包一份）。
func splitCodes(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

// 与 registrationstore 同名 helper 保持一致（域拆分过渡期各包一份）。
func joinCodes(values []string) string {
	clean := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			clean = append(clean, value)
		}
	}
	return strings.Join(clean, ",")
}

// 与 registrationstore 同名实现保持一致（patient_operations 仍直连 store，过渡期各包一份）。
func registrationEditDictionaryKey(typeCode string) string {
	upper := strings.ToUpper(strings.TrimSpace(typeCode))
	aliases := map[string]string{
		"QXCD": "qxcd", "SEN_RCT_COD": "qxcd",
		"SENRCTCOD": "qxcd",
		"YSZT":      "yszt", "SEN_STU_COD": "yszt",
		"SENSTUCOD": "yszt",
		"BRQX":      "brqx", "CST_DSP_COD": "brqx",
		"CSTDSPCOD": "brqx",
		"FZBRQX":    "fzbrqx", "FENKE": "fenke", "EMG_FK_COD": "fenke",
		"EMGFKCOD": "fenke",
		"GMYW":     "gmyw", "NXYJS": "nxyjs", "YCX": "ycx", "JWS": "jws",
		"KSFZ": "ksfz", "PSRY": "psry", "CMP_PSN_COD": "psry",
		"DYFS": "dyfs", "ARV_CHL_COD": "dyfs",
		"ARVCHLCOD": "dyfs",
		"NRS_TTBW":  "nrs_ttbw", "NRS_TTXZ": "nrs_ttxz", "NRS_TTSJ": "nrs_ttsj",
		"NRS_TTKZ": "nrs_ttkz", "GCS_ZYFY": "gcs_zyfy", "NRS_YYFY": "nrs_yyfy",
		"NRS_ZTYD": "nrs_ztyd", "CRAMS_XHJB": "crams_xhjb", "CRAMS_HXJB": "crams_hxjb",
		"CRAMS_XFBJB": "crams_xfbjb", "CRAMS_YDJB": "crams_ydjb", "CRAMS_YYJB": "crams_yyjb",
	}
	if key := aliases[upper]; key != "" {
		return key
	}
	var builder strings.Builder
	for _, character := range strings.ToLower(strings.TrimSpace(typeCode)) {
		if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' {
			builder.WriteRune(character)
		} else if builder.Len() > 0 && !strings.HasSuffix(builder.String(), "_") {
			builder.WriteByte('_')
		}
	}
	return strings.Trim(builder.String(), "_")
}

// 与 registrationstore 同名实现保持一致（patient_operations 仍直连 store，过渡期各包一份）。
func validRegistrationEditTypeCode(value string) bool {
	for _, character := range value {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || strings.ContainsRune("_.:-", character) {
			continue
		}
		return false
	}
	return true
}

var ErrRegistrationEditDictionaryType = errors.New("registration edit dictionary type is invalid")

// 与 registrationstore 同名实现保持一致（patient_operations 仍直连 store，过渡期各包一份）。
func (s *Store) ListRegistrationEditDictionaries(ctx context.Context, projectID int64, typeCode string) (map[string][]model.RegistrationEditDictionaryItem, error) {
	typeCode = strings.TrimSpace(typeCode)
	if len(typeCode) > 100 || !validRegistrationEditTypeCode(typeCode) {
		return nil, ErrRegistrationEditDictionaryType
	}
	_ = ctx
	_ = projectID
	result := make(map[string][]model.RegistrationEditDictionaryItem)
	if typeCode != "" {
		result[registrationEditDictionaryKey(typeCode)] = []model.RegistrationEditDictionaryItem{}
	}
	return result, nil
}

// 以下护士记录方法供尚未搬迁的 nursing_management/patient_operations 直连
// （与 workstationstore 同实现，域搬迁后删除）。
const nurseRecordSelect = `
r.record_id, r.project_id, r.record_type, r.emg_seq, r.patient_id,
	r.visit_card, r.patient_name, r.business_no,
	DATE_FORMAT(r.occurred_at, '%Y-%m-%d %H:%i:%s'), r.record_state, r.fields,
	r.department_id, r.owner_user_id, r.version,
	DATE_FORMAT(r.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(r.update_time, '%Y-%m-%d %H:%i:%s')`

type nurseRecordScanner interface{ Scan(...any) error }

func (s *Store) ListNurseRecords(ctx context.Context, projectID int64, user model.User, query model.NurseRecordQuery) (model.NurseRecordPage, error) {
	where, args := nurseRecordWhere(projectID, user, query)
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM nurse_workstation_records r WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.NurseRecordPage{}, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+nurseRecordSelect+" FROM nurse_workstation_records r WHERE "+whereSQL+" ORDER BY r.occurred_at DESC, r.record_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.NurseRecordPage{}, err
	}
	defer rows.Close()
	result := make([]model.NurseRecord, 0)
	for rows.Next() {
		record, scanErr := scanNurseRecord(rows)
		if scanErr != nil {
			return model.NurseRecordPage{}, scanErr
		}
		result = append(result, record)
	}
	if err := rows.Err(); err != nil {
		return model.NurseRecordPage{}, err
	}
	return model.NurseRecordPage{Rows: result, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

func (s *Store) CreateNurseRecordAudited(ctx context.Context, projectID int64, resource string, user model.User, input model.NurseRecordInput, state string, event nurseworkstation.AuditEvent) (model.NurseRecord, error) {
	fields, err := json.Marshal(input.Fields)
	if err != nil {
		return model.NurseRecord{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.NurseRecord{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO nurse_workstation_records(
		project_id, record_type, emg_seq, patient_id, visit_card, patient_name,
		business_no, occurred_at, record_state, fields, department_id, owner_user_id
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, projectID, resource, input.EmgSeq, input.PatientID,
		input.VstCad, input.PatientName, input.BusinessNo, input.OccurredAt, state, fields, user.DeptID, user.ID)
	if err != nil {
		return model.NurseRecord{}, err
	}
	recordID, err := result.LastInsertId()
	if err != nil {
		return model.NurseRecord{}, err
	}
	if err := writeNurseAudit(ctx, tx, user, event, resource, recordID, 1, state); err != nil {
		return model.NurseRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.NurseRecord{}, err
	}
	return s.GetNurseRecord(ctx, projectID, resource, recordID, user)
}

func nurseRecordWhere(projectID int64, user model.User, query model.NurseRecordQuery) ([]string, []any) {
	where := []string{"r.project_id=?", "r.record_type=?", "r.status='ACTIVE'"}
	args := []any{projectID, query.Resource}
	if scope, scopeArgs := registrationScope(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if query.Condition != "" {
		value := "%" + query.Condition + "%"
		search := []string{"r.patient_name LIKE ?", "r.visit_card LIKE ?", "r.business_no LIKE ?"}
		args = append(args, value, value, value)
		switch query.Resource {
		case model.NurseResourceOrders:
			search = append(search, "JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.orderName')) LIKE ?")
			args = append(args, value)
		case model.NurseResourceCharges:
			search = append(search,
				"JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.fymc')) LIKE ?",
				"JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.xmmc')) LIKE ?",
				"JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.chargeName')) LIKE ?",
			)
			args = append(args, value, value, value)
		}
		where = append(where, "("+strings.Join(search, " OR ")+")")
	}
	if query.EmgSeq > 0 {
		where = append(where, "r.emg_seq=?")
		args = append(args, query.EmgSeq)
	}
	for _, filter := range []struct{ value, column string }{
		{query.VstCad, "r.visit_card"}, {query.PatientName, "r.patient_name"},
		{query.BusinessNo, "r.business_no"}, {query.State, "r.record_state"},
	} {
		if filter.value != "" {
			where = append(where, filter.column+" LIKE ?")
			args = append(args, "%"+filter.value+"%")
		}
	}
	if query.StartDate != "" {
		where = append(where, "r.occurred_at>=?")
		args = append(args, query.StartDate+" 00:00:00")
	}
	if query.EndDate != "" {
		where = append(where, "r.occurred_at<=?")
		args = append(args, query.EndDate+" 23:59:59")
	}
	if query.Resource == model.NurseResourceOrders && query.OrderType != "" {
		where = append(where, "JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.yzlx'))=?")
		args = append(args, query.OrderType)
	}
	return where, args
}

func scanNurseRecord(scanner nurseRecordScanner) (model.NurseRecord, error) {
	var record model.NurseRecord
	var fields []byte
	if err := scanner.Scan(&record.RecordID, &record.ProjectID, &record.Resource, &record.EmgSeq, &record.PatientID,
		&record.VstCad, &record.PatientName, &record.BusinessNo, &record.OccurredAt, &record.State, &fields,
		&record.DepartmentID, &record.OwnerUserID, &record.Version, &record.CreatedAt, &record.UpdatedAt); err != nil {
		return model.NurseRecord{}, err
	}
	if err := json.Unmarshal(fields, &record.Fields); err != nil {
		return model.NurseRecord{}, fmt.Errorf("decode nurse workstation fields: %w", err)
	}
	if record.Fields == nil {
		record.Fields = map[string]any{}
	}
	return record, nil
}

func writeNurseAudit(ctx context.Context, executor sqlExecutor, user model.User, event nurseworkstation.AuditEvent, resource string, recordID, version int64, state string) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return errors.New("nurse workstation audit metadata is required")
	}
	detail, err := json.Marshal(map[string]any{
		"message": event.Detail, "resource": resource, "recordId": recordID,
		"version": version, "state": state,
	})
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}

func (s *Store) GetNurseRecord(ctx context.Context, projectID int64, resource string, recordID int64, user model.User) (model.NurseRecord, error) {
	where := []string{"r.project_id=?", "r.record_type=?", "r.record_id=?", "r.status='ACTIVE'"}
	args := []any{projectID, resource, recordID}
	if scope, scopeArgs := registrationScope(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	record, err := scanNurseRecord(s.db.QueryRowContext(ctx, "SELECT "+nurseRecordSelect+" FROM nurse_workstation_records r WHERE "+strings.Join(where, " AND "), args...))
	if errors.Is(err, sql.ErrNoRows) {
		return model.NurseRecord{}, nurseworkstation.ErrNotFound
	}
	return record, err
}

func lockedNurseRecord(ctx context.Context, tx *sql.Tx, projectID int64, resource string, recordID int64, user model.User) (model.NurseRecord, error) {
	where := []string{"r.project_id=?", "r.record_type=?", "r.record_id=?", "r.status='ACTIVE'"}
	args := []any{projectID, resource, recordID}
	if scope, scopeArgs := registrationScope(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	record, err := scanNurseRecord(tx.QueryRowContext(ctx, "SELECT "+nurseRecordSelect+" FROM nurse_workstation_records r WHERE "+strings.Join(where, " AND ")+" FOR UPDATE", args...))
	if errors.Is(err, sql.ErrNoRows) {
		return model.NurseRecord{}, nurseworkstation.ErrNotFound
	}
	return record, err
}
