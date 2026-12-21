// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：store.go
// 功能说明：负责存储相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"

	"emis-unified-go/internal/campusctx"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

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

// scopedTableQueries 是迁移 090 后平台隔离表的列表查询（带 project_id/
// campus_id 供当前项目+当前院区过滤）；迁移未跑时 ListTable 回退旧查询。
var scopedTableQueries = map[string]string{
	"dict_types":  `SELECT dict_id, project_id, campus_id, dict_name, dict_type, status, remark FROM dict_types ORDER BY dict_id`,
	"dict_data":   `SELECT dict_code, project_id, campus_id, dict_sort, dict_label, dict_value, dict_type, status, remark FROM dict_data ORDER BY dict_type, dict_sort, dict_code`,
	"medications": `SELECT medication_id, project_id, campus_id, drug_code, drug_name, COALESCE(generic_name, '') AS generic_name, COALESCE(pinyin_code, '') AS pinyin_code, COALESCE(specification, '') AS specification, COALESCE(dosage_form, '') AS dosage_form, COALESCE(unit, '') AS unit, COALESCE(manufacturer, '') AS manufacturer, COALESCE(approval_number, '') AS approval_number, COALESCE(category, '') AS category, status, COALESCE(remark, '') AS remark, create_time, update_time FROM medications ORDER BY project_id, drug_name, medication_id`,
	"files":       `SELECT file_id, COALESCE(project_id, 0) AS project_id, campus_id, original_name, object_key, url, content_type, size_bytes, uploaded_by, create_time FROM files ORDER BY file_id DESC`,
	"configs":     `SELECT config_id, project_id, campus_id, config_name, config_key, config_value, config_type, remark FROM configs ORDER BY config_id`,
}

// ListTable 查询表格，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListTable(ctx context.Context, table string) ([]map[string]any, error) {
	query, ok := exposedTableQueries[table]
	if !ok {
		return nil, fmt.Errorf("table %q is not exposed", table)
	}
	if scopedQuery, scoped := scopedTableQueries[table]; scoped && campusctx.ColumnExists(ctx, s.db, table) {
		query = scopedQuery
	}
	if table == "project_menus" && campusctx.ColumnExistsNamed(ctx, s.db, table, "layout") {
		query = `SELECT menu_id, project_id, parent_id, menu_name, path, component, menu_type, module_code, custom_action, permission_code, icon, order_num, visible, status, layout, create_time, update_time FROM project_menus ORDER BY project_id, order_num, menu_id`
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// 三期平台隔离：无项目参数时先按当前院区收窄（汇总放行/无上下文不收窄），
	// 项目维度由 ListTableForProject 追加。
	if _, scoped := scopedTableQueries[table]; scoped {
		result = filterPlatformRows(ctx, table, result, 0)
	}
	return result, nil
}

// ListTableForProject 查询表格，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListTableForProject(ctx context.Context, table string, projectID int64) ([]map[string]any, error) {
	rows, err := s.ListTable(ctx, table)
	if err != nil {
		return rows, err
	}
	// 三期平台隔离表：按当前项目过滤（0=通用行可见，药品严格本项目），
	// 院区维度已在 ListTable 按当前院区收窄。
	if _, scoped := scopedTableQueries[table]; scoped {
		return filterPlatformRows(ctx, table, rows, projectID), nil
	}
	if table != "roles" && table != "departments" && table != "users" {
		return rows, nil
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
