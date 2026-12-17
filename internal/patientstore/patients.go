// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：patients.go
// 功能说明：负责患者相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package patientstore

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"emis-unified-go/internal/model"
)

const patientSelect = `
SELECT patient_id, project_id, emg_seq, bingrenid, vst_cad, mzh, binganhao,
       sql_inpatient_num, cst_nam, cst_sex_cod, cst_sex_cod_name, id_nbr,
       phe_nbr, cst_adr, bth_dat, cst_age, cst_age_cod, cst_age_code_nam,
       emg_dat, emg_dep_cod, emg_dep_cod_name, emg_are_cod_name, emg_fk_code,
       emg_fk_cod_name, COALESCE(pre_dgn_cod, ''), COALESCE(his_ys_zd, ''),
       cst_dsp_cod, cst_dsp_cod_name, cst_dsp_cod_name_new, cst_hzqx,
       cst_hzqx_name, classification, classification_name, arv_chl_cod,
       arv_chl_cod_name, grn_chl, grn_chl_name, hl_num, ws_num, rq_date,
       rg_date, sql_dat, hzqx_dat, jhsj, jzsj, doc_dat, rcsj, lg_zlsj_str,
       lq_zlsj_str, lq_bed_nam, fss_bed_nam, lg_bed_nam, frlg_bed_nam,
       cy_bed, bed_num, emg_bed, pre_usr_nam, doctor_name, mod_usr_nam,
       shenqianr_name, shenqian_status, sz_status, no_write_ws, lssy_flag,
       new_emis_flag, twice_triage, state, department_id, owner_user_id
       , version, signed_by_user_id,
       COALESCE(DATE_FORMAT(signed_at, '%Y-%m-%d %H:%i:%s'), '')
FROM patients`

type patientScanner interface {
	Scan(dest ...any) error
}

// ListPatients 查询患者，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPatients(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) (model.PatientPage, error) {
	if projectID <= 0 {
		return model.PatientPage{}, fmt.Errorf("project is required")
	}
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 20
	}
	if query.PageSize > 100 {
		query.PageSize = 100
	}

	where, args := patientWhere(user, projectID, query)
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM patients WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.PatientPage{}, err
	}

	order := "DESC"
	if strings.EqualFold(query.CqTimeSort, "asc") {
		order = "ASC"
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, patientSelect+" WHERE "+whereSQL+" ORDER BY emg_dat "+order+", patient_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.PatientPage{}, err
	}
	defer rows.Close()
	patients := make([]model.Patient, 0)
	for rows.Next() {
		patient, scanErr := scanPatient(rows)
		if scanErr != nil {
			return model.PatientPage{}, scanErr
		}
		patients = append(patients, patient)
	}
	if err := rows.Err(); err != nil {
		return model.PatientPage{}, err
	}
	return model.PatientPage{Rows: patients, Total: total, PjZlsj: "", PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// ListTriageReminderPatients 查询分诊提醒患者，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListTriageReminderPatients(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) ([]model.Patient, error) {
	if projectID <= 0 {
		return nil, fmt.Errorf("project is required")
	}
	where, args := patientWhere(user, projectID, query)
	where = append(where, "cst_dsp_cod = ''", "sql_dat = ''")
	rows, err := s.db.QueryContext(ctx, patientSelect+" WHERE "+strings.Join(where, " AND ")+" ORDER BY emg_dat ASC, patient_id ASC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	patients := make([]model.Patient, 0)
	for rows.Next() {
		patient, scanErr := scanPatient(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		patients = append(patients, patient)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return patients, nil
}

// scanPatient 扫描并转换患者，并保持调用方约定的输入、输出和错误边界。
func scanPatient(scanner patientScanner) (model.Patient, error) {
	var patient model.Patient
	err := scanner.Scan(
		&patient.PatientID, &patient.ProjectID, &patient.EmgSeq, &patient.BingrenID,
		&patient.VstCad, &patient.Mzh, &patient.Binganhao, &patient.SqlInpatientNum,
		&patient.CstNam, &patient.CstSexCod, &patient.CstSexCodName, &patient.IdNbr,
		&patient.PheNbr, &patient.CstAdr, &patient.BthDat, &patient.CstAge,
		&patient.CstAgeCod, &patient.CstAgeCodeNam, &patient.EmgDat, &patient.EmgDepCod,
		&patient.EmgDepCodName, &patient.EmgAreCodName, &patient.EmgFkCode,
		&patient.EmgFkCodName, &patient.PreDgnCod, &patient.HisYsZd, &patient.CstDspCod,
		&patient.CstDspCodName, &patient.CstDspCodNameNew, &patient.CstHzqx,
		&patient.CstHzqxName, &patient.ClassiFication, &patient.ClassiFicationName,
		&patient.ArvChlCod, &patient.ArvChlCodName, &patient.GrnChl, &patient.GrnChlName,
		&patient.HlNum, &patient.WsNum, &patient.RqDate, &patient.RgDate, &patient.SqlDat,
		&patient.HzqxDat, &patient.Jhsj, &patient.Jzsj, &patient.DocDat, &patient.Rcsj,
		&patient.LgZlsjStr, &patient.LqZlsjStr, &patient.LqBedNam, &patient.FssBedNam,
		&patient.LgBedNam, &patient.FrlgBedNam, &patient.CyBed, &patient.BedNum,
		&patient.EmgBed, &patient.PreUsrNam, &patient.DoctorName, &patient.ModUsrNam,
		&patient.ShenqianrName, &patient.ShenqianStatus, &patient.SzStatus, &patient.NoWriteWs,
		&patient.LssyFlag, &patient.NewEmisFlag, &patient.TwiceTriage, &patient.State, &patient.DepartmentID,
		&patient.OwnerUserID, &patient.Version, &patient.SignedByUserID, &patient.SignedAt,
	)
	return patient, err
}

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
