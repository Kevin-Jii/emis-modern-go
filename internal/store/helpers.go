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
	"emis-unified-go/internal/model"
	"strconv"
	"strings"
)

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

// boolInt 把布尔值转换为数据库使用的 1 或 0。
func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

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

// 以下患者筛选 helper 供尚未搬迁的 emergency 等域与测试共用
// （与 patientstore/roomstore 同名实现保持一致，域拆分过渡期各包一份）。
// patientWhere 执行患者筛选条件，并保持调用方约定的输入、输出和错误边界。
func patientWhere(user model.User, projectID int64, query model.PatientListQuery) ([]string, []any) {
	where := []string{"project_id = ?"}
	args := []any{projectID}
	if scope, scopeArgs := patientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
		if scope == "1 = 0" {
			return where, args
		}
	}
	where = append(where, "deleted_at IS NULL")
	if query.StartTime != "" {
		where = append(where, "emg_dat >= ?")
		args = append(args, query.StartTime)
	}
	if query.EndTime != "" {
		end := query.EndTime
		if len(end) == 10 {
			end += " 23:59:59"
		}
		where = append(where, "emg_dat <= ?")
		args = append(args, end)
	}
	if query.Condition != "" {
		where = append(where, "(cst_nam LIKE ? OR vst_cad LIKE ?)")
		value := "%" + query.Condition + "%"
		args = append(args, value, value)
	}
	if query.CstNam != "" {
		where = append(where, "cst_nam LIKE ?")
		args = append(args, "%"+query.CstNam+"%")
	}
	if query.VstCad != "" {
		where = append(where, "vst_cad LIKE ?")
		args = append(args, "%"+query.VstCad+"%")
	}
	for _, filter := range []struct {
		value  string
		column string
	}{
		{query.CstDspCod, "cst_dsp_cod"},
		{query.EmgDepCod, "emg_dep_cod"},
		{query.EmgFkCode, "emg_fk_code"},
		{query.ArvChlCod, "arv_chl_cod"},
		{query.GrnChl, "grn_chl"},
		{query.SzStatus, "sz_status"},
		{query.ShenqianStatus, "shenqian_status"},
		{query.LssyFlag, "lssy_flag"},
		{query.CstHzqx, "cst_hzqx"},
		{query.ClassiFication, "classification"},
	} {
		if filter.value != "" {
			where = append(where, filter.column+" = ?")
			args = append(args, filter.value)
		}
	}
	if isTrue(query.UsingBed) {
		where = append(where, "(lq_bed_nam <> '' OR fss_bed_nam <> '' OR lg_bed_nam <> '' OR frlg_bed_nam <> '' OR cy_bed <> '')")
	}
	if isTrue(query.NoWriteWs) {
		where = append(where, "ws_num = ''")
	}
	if isTrue(query.TwiceTriage) {
		where = append(where, "twice_triage = '1'")
	}
	if isTrue(query.Max24HzlFlag) || strings.TrimSpace(query.Max24HzlFlag) == "2" {
		where = append(where,
			"cst_dsp_cod IN ('6','11')",
			"sql_dat = ''",
			`COALESCE(
				STR_TO_DATE(NULLIF(CASE WHEN cst_dsp_cod='6' THEN rq_date ELSE rg_date END, ''), '%Y-%m-%d %H:%i:%s'),
				STR_TO_DATE(NULLIF(emg_dat, ''), '%Y-%m-%d %H:%i:%s')
			) <= DATE_SUB(NOW(), INTERVAL 72 HOUR)`,
		)
	}
	appendAgeFilter(&where, &args, query.AgeType, query.AgeOne, query.AgeTwo)
	return where, args
}

// patientScope 执行患者数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func patientScope(user model.User, projectID int64) (string, []any) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return "", nil
	}
	grants := user.ProjectDataScopes[projectID]
	if len(grants) == 0 {
		return "1 = 0", nil
	}
	clauses := make([]string, 0)
	args := make([]any, 0)
	for _, grant := range grants {
		switch grant.Scope {
		case "ALL":
			return "", nil
		case "SELF":
			clauses = append(clauses, "owner_user_id = ?")
			args = append(args, user.ID)
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			if len(grant.DepartmentIDs) == 0 {
				continue
			}
			placeholders := make([]string, len(grant.DepartmentIDs))
			for index, departmentID := range grant.DepartmentIDs {
				placeholders[index] = "?"
				args = append(args, departmentID)
			}
			clauses = append(clauses, "department_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		return "1 = 0", nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}

// appendAgeFilter 追加年龄筛选，并保持调用方约定的输入、输出和错误边界。
func appendAgeFilter(where *[]string, args *[]any, ageType, ageOne, ageTwo string) {
	if ageOne == "" {
		return
	}
	value, err := strconv.ParseFloat(ageOne, 64)
	if err != nil {
		return
	}
	column := "CAST(NULLIF(cst_age, '') AS DECIMAL(10,2))"
	operator := map[string]string{"1": "<", "2": ">", "3": "=", "4": "<=", "5": ">="}[ageType]
	if ageType == "6" {
		second, secondErr := strconv.ParseFloat(ageTwo, 64)
		if secondErr != nil {
			return
		}
		*where = append(*where, column+" BETWEEN ? AND ?")
		*args = append(*args, value, second)
		return
	}
	if operator == "" {
		return
	}
	*where = append(*where, column+" "+operator+" ?")
	*args = append(*args, value)
}

// isTrue 兼容查询参数中的 1、true、yes 和 on 表示法，其余输入均视为 false。
func isTrue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
