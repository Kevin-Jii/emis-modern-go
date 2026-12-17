// Package storehelper 收敛各域 store 包重复的数据范围、患者筛选、
// 编码拆分与列表查询 helper（原各包一份的语义复刻，SQL 文本与
// 参数顺序保持不变）。
package storehelper

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	"errors"
	"strconv"
	"strings"

	"github.com/go-sql-driver/mysql"
)

func RegistrationScope(user model.User, projectID int64, alias string) (string, []any) {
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

func PatientScope(user model.User, projectID int64) (string, []any) {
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

func PatientWhere(user model.User, projectID int64, query model.PatientListQuery) ([]string, []any) {
	where := []string{"project_id = ?"}
	args := []any{projectID}
	if scope, scopeArgs := PatientScope(user, projectID); scope != "" {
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
	if IsTrue(query.UsingBed) {
		where = append(where, "(lq_bed_nam <> '' OR fss_bed_nam <> '' OR lg_bed_nam <> '' OR frlg_bed_nam <> '' OR cy_bed <> '')")
	}
	if IsTrue(query.NoWriteWs) {
		where = append(where, "ws_num = ''")
	}
	if IsTrue(query.TwiceTriage) {
		where = append(where, "twice_triage = '1'")
	}
	if IsTrue(query.Max24HzlFlag) || strings.TrimSpace(query.Max24HzlFlag) == "2" {
		where = append(where,
			"cst_dsp_cod IN ('6','11')",
			"sql_dat = ''",
			`COALESCE(
				STR_TO_DATE(NULLIF(CASE WHEN cst_dsp_cod='6' THEN rq_date ELSE rg_date END, ''), '%Y-%m-%d %H:%i:%s'),
				STR_TO_DATE(NULLIF(emg_dat, ''), '%Y-%m-%d %H:%i:%s')
			) <= DATE_SUB(NOW(), INTERVAL 72 HOUR)`,
		)
	}
	AppendAgeFilter(&where, &args, query.AgeType, query.AgeOne, query.AgeTwo)
	return where, args
}

func AppendAgeFilter(where *[]string, args *[]any, ageType, ageOne, ageTwo string) {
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

func IsTrue(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func ExpectAffected(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return domainerr.ErrNotFound
	}
	return nil
}

func SplitCodes(value string) []string {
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

func JoinCodes(values []string) string {
	clean := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			clean = append(clean, value)
		}
	}
	return strings.Join(clean, ",")
}

func NullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func DisplayUserName(user model.User) string {
	if strings.TrimSpace(user.RealName) != "" {
		return strings.TrimSpace(user.RealName)
	}
	return strings.TrimSpace(user.Username)
}

func IsDuplicateKey(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

// QueryRows 执行查询并逐行扫描为 []T，收敛列表查询骨架。
func QueryRows[T any](ctx context.Context, db *sql.DB, query string, scan func(*sql.Rows) (T, error), args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]T, 0)
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
