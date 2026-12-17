// Package roomstore 是抢救留观域的持久化实现（第 2b 步自
// internal/store 搬出），实现 roomapi.Store 接口。床位错误
// ErrRoomObservation* 在本包 room_observation.go 唯一定义，
// triagestore/patientstore 以别名引用，保证 errors.Is 身份一致。
package roomstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
)

var (
	ErrNotFound     = domainerr.ErrNotFound
	ErrConflict     = domainerr.ErrConflict
	ErrAccessDenied = domainerr.ErrAccessDenied
)

type Store struct {
	db *sql.DB
}

func New(db *sql.DB) *Store {
	return &Store{db: db}
}

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// 以下患者查询 helper 与 patientstore 同名实现保持一致
// （域拆分过渡期各包一份，不反向依赖 patientstore）。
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
