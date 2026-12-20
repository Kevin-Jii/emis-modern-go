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
	"emis-unified-go/internal/storehelper"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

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
		if err := syncUserCampusesFromValues(ctx, tx, id, values); err != nil {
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
		if err := syncRoleCampusesFromValues(ctx, tx, id, values); err != nil {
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
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return 0, err
		}
		defer func() { _ = tx.Rollback() }()
		result, err := tx.ExecContext(ctx, `INSERT INTO departments(project_id, parent_id, dept_name, order_num, status) VALUES (?, ?, ?, ?, ?)`, projectID, parentID, values["deptName"], intValue(values["orderNum"]), defaultValue(values["status"], "0"))
		if err != nil {
			return 0, err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		code := fmt.Sprintf("%d:%d", projectID, id)
		if _, err := tx.ExecContext(ctx, `UPDATE departments SET dept_code=? WHERE dept_id=?`, code, id); err != nil {
			return 0, err
		}
		if err := syncDepartmentCampusesFromValues(ctx, tx, id, values); err != nil {
			return 0, err
		}
		return id, tx.Commit()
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
		if err := stampPlatformRow(ctx, tx, "dict_types", id, platformScopeProjectID(values)); err != nil {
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
		if err := stampPlatformRow(ctx, tx, "dict_data", id, platformScopeProjectID(values)); err != nil {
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
			storehelper.NullableString(values["genericName"]), storehelper.NullableString(values["pinyinCode"]), storehelper.NullableString(values["specification"]),
			storehelper.NullableString(values["dosageForm"]), storehelper.NullableString(values["unit"]), storehelper.NullableString(values["manufacturer"]),
			storehelper.NullableString(values["approvalNumber"]), storehelper.NullableString(values["category"]), defaultValue(values["status"], "0"),
			storehelper.NullableString(values["remark"]))
		if err != nil {
			return 0, err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		if err := stampPlatformRow(ctx, s.db, "medications", id, projectID); err != nil {
			return 0, err
		}
		return id, nil
	case "files":
		result, err := s.db.ExecContext(ctx, `INSERT INTO files(original_name, object_key, url, content_type, size_bytes, uploaded_by) VALUES (?, ?, ?, ?, ?, ?)`, values["originalName"], values["objectKey"], values["url"], values["contentType"], intValue(values["sizeBytes"]), intValue(values["uploadedBy"]))
		if err != nil {
			return 0, err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		if err := stampPlatformRow(ctx, s.db, "files", id, platformScopeProjectID(values)); err != nil {
			return 0, err
		}
		return id, nil
	case "configs":
		result, err := s.db.ExecContext(ctx, `INSERT INTO configs(config_name, config_key, config_value, config_type, remark) VALUES (?, ?, ?, ?, ?)`, values["configName"], values["configKey"], values["configValue"], defaultValue(values["configType"], "Y"), values["remark"])
		if err != nil {
			return 0, err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return 0, err
		}
		if err := stampPlatformRow(ctx, s.db, "configs", id, platformScopeProjectID(values)); err != nil {
			return 0, err
		}
		return id, nil
	default:
		return 0, errors.New("resource is read-only or unsupported")
	}
}
