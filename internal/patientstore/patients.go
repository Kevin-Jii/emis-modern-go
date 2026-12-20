// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：patients.go
// 功能说明：负责患者相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package patientstore

import (
	"context"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"fmt"
	"strings"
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

	where, args := storehelper.PatientWhere(user, projectID, query)
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "patients", "", campusID, narrowing, &where, &args)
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
	where, args := storehelper.PatientWhere(user, projectID, query)
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "patients", "", campusID, narrowing, &where, &args)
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
