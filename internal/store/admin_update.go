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
	"strings"

	"golang.org/x/crypto/bcrypt"
)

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
		if err := syncUserCampusesFromValues(ctx, tx, id, values); err != nil {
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
		if err := syncRoleCampusesFromValues(ctx, tx, id, values); err != nil {
			return err
		}
		return tx.Commit()
	case "departments":
		projectID := intValue(values["projectId"])
		parentID := intValue(values["parentId"])
		if err := s.validateDepartmentScope(ctx, projectID, id, parentID); err != nil {
			return err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		result, err := tx.ExecContext(ctx, `UPDATE departments SET parent_id=?, dept_name=?, order_num=?, status=? WHERE dept_id=? AND project_id=?`, parentID, values["deptName"], intValue(values["orderNum"]), defaultValue(values["status"], "0"), id, projectID)
		if err != nil {
			return err
		}
		// payload 携带 campusIds 时部门必须真实存在，避免给不存在的部门
		// 写院区限定孤儿关联；未携带保持原有静默更新口径。
		if _, present, parseErr := campusIDsFromValues(values); parseErr != nil {
			return parseErr
		} else if present {
			if affected, affectedErr := result.RowsAffected(); affectedErr != nil {
				return affectedErr
			} else if affected == 0 {
				// MySQL 默认 RowsAffected 只计实际变更行：部门存在但字段
				// 未变时也为 0，需再确认存在性区分。
				var exists int
				if scanErr := tx.QueryRowContext(ctx, `SELECT 1 FROM departments WHERE dept_id=? AND project_id=? LIMIT 1`, id, projectID).Scan(&exists); scanErr != nil {
					return ErrNotFound
				}
			}
		}
		if err := syncDepartmentCampusesFromValues(ctx, tx, id, values); err != nil {
			return err
		}
		return tx.Commit()
	case "dictionaries":
		if err := ensurePlatformResourceVisible(ctx, s.db, "dictionaries", id, values); err != nil {
			return err
		}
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
			if err := renameDictDataTypeScoped(ctx, tx, id, previousType, dictType); err != nil {
				return err
			}
		}
		if err := s.syncProjectDictionaryProjection(ctx, tx); err != nil {
			return err
		}
		return tx.Commit()
	case "dictionary-items":
		if err := ensurePlatformResourceVisible(ctx, s.db, "dictionary-items", id, values); err != nil {
			return err
		}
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
		if err := ensurePlatformResourceVisible(ctx, s.db, "medications", id, values); err != nil {
			return err
		}
		projectID := intValue(values["projectId"])
		drugCode := strings.TrimSpace(values["drugCode"])
		drugName := strings.TrimSpace(values["drugName"])
		if projectID <= 0 || drugCode == "" || drugName == "" {
			return errors.New("project, drug code and drug name are required")
		}
		result, err := s.db.ExecContext(ctx, `UPDATE medications SET drug_code=?, drug_name=?, generic_name=?,
			pinyin_code=?, specification=?, dosage_form=?, unit=?, manufacturer=?, approval_number=?, category=?,
			status=?, remark=? WHERE medication_id=? AND project_id=?`, drugCode, drugName,
			storehelper.NullableString(values["genericName"]), storehelper.NullableString(values["pinyinCode"]), storehelper.NullableString(values["specification"]),
			storehelper.NullableString(values["dosageForm"]), storehelper.NullableString(values["unit"]), storehelper.NullableString(values["manufacturer"]),
			storehelper.NullableString(values["approvalNumber"]), storehelper.NullableString(values["category"]), defaultValue(values["status"], "0"),
			storehelper.NullableString(values["remark"]), id, projectID)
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
		if err := ensurePlatformResourceVisible(ctx, s.db, "files", id, values); err != nil {
			return err
		}
		_, err := s.db.ExecContext(ctx, `UPDATE files SET original_name=?, object_key=?, url=?, content_type=?, size_bytes=? WHERE file_id=?`, values["originalName"], values["objectKey"], values["url"], values["contentType"], intValue(values["sizeBytes"]), id)
		return err
	case "configs":
		if err := ensurePlatformResourceVisible(ctx, s.db, "configs", id, values); err != nil {
			return err
		}
		_, err := s.db.ExecContext(ctx, `UPDATE configs SET config_name=?, config_key=?, config_value=?, config_type=?, remark=? WHERE config_id=?`, values["configName"], values["configKey"], values["configValue"], defaultValue(values["configType"], "Y"), values["remark"], id)
		return err
	default:
		return errors.New("resource is read-only or unsupported")
	}
}
