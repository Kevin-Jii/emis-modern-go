// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：patient_operations.go
// 功能说明：负责患者操作相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package patientstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"encoding/json"
	"errors"
	"strings"
)

type patientOperationRecord struct {
	PatientID      int64
	EmgSeq         int64
	Version        int64
	DepartmentID   int64
	OwnerUserID    int64
	SignatureState string
	BingrenID      string
	VisitCard      string
	PatientName    string
	IdentityNumber string
	Phone          string
	BirthDate      string
	SexCode        string
}

// GetPatientByEmgSeq 读取患者，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetPatientByEmgSeq(ctx context.Context, projectID, emgSeq int64, user model.User) (model.Patient, error) {
	where := []string{"project_id=?", "emg_seq=?", "deleted_at IS NULL"}
	args := []any{projectID, emgSeq}
	if scope, scopeArgs := storehelper.PatientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "patients", "", campusID, narrowing, &where, &args)
	patient, err := scanPatient(s.db.QueryRowContext(ctx, patientSelect+" WHERE "+strings.Join(where, " AND "), args...))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Patient{}, ErrNotFound
	}
	return patient, err
}

// ListPatientStatistics 查询患者统计，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPatientStatistics(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) (model.PatientStatistics, error) {
	where, args := storehelper.PatientWhere(user, projectID, query)
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "patients", "", campusID, narrowing, &where, &args)
	rows, err := s.db.QueryContext(ctx, `SELECT cst_dsp_cod,
		COALESCE(NULLIF(cst_dsp_cod_name_new,''), NULLIF(cst_dsp_cod_name,''), '未分类'),
		COUNT(*),
		SUM(CASE WHEN shenqian_status='1' OR signed_by_user_id>0 OR shenqianr_name<>'' THEN 1 ELSE 0 END),
		SUM(CASE WHEN cst_dsp_cod IN ('6','11') AND sql_dat=''
			AND COALESCE(
				STR_TO_DATE(NULLIF(CASE WHEN cst_dsp_cod='6' THEN rq_date ELSE rg_date END,''), '%Y-%m-%d %H:%i:%s'),
				STR_TO_DATE(NULLIF(emg_dat,''), '%Y-%m-%d %H:%i:%s')
			) <= DATE_SUB(NOW(), INTERVAL 72 HOUR)
		THEN 1 ELSE 0 END)
		FROM patients WHERE `+strings.Join(where, " AND ")+`
		GROUP BY cst_dsp_cod, cst_dsp_cod_name_new, cst_dsp_cod_name
		ORDER BY COUNT(*) DESC, cst_dsp_cod`, args...)
	if err != nil {
		return model.PatientStatistics{}, err
	}
	defer rows.Close()
	result := model.PatientStatistics{Types: make([]model.PatientStatisticsItem, 0)}
	for rows.Next() {
		var item model.PatientStatisticsItem
		var signed, over72 int
		if err := rows.Scan(&item.Code, &item.Name, &item.Count, &signed, &over72); err != nil {
			return model.PatientStatistics{}, err
		}
		result.Total += item.Count
		result.Signed += signed
		result.Over72Hours += over72
		result.Types = append(result.Types, item)
	}
	if err := rows.Err(); err != nil {
		return model.PatientStatistics{}, err
	}
	result.Unsigned = result.Total - result.Signed
	return result, nil
}

// SignPatientAudited 签署患者；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) SignPatientAudited(ctx context.Context, projectID, emgSeq int64, input model.PatientSignatureInput, user model.User, event model.PatientOperationAuditEvent) (model.Patient, error) {
	if err := model.ValidatePatientSignatureInput(input); err != nil {
		return model.Patient{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Patient{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockedPatientOperation(ctx, tx, projectID, emgSeq, user)
	if err != nil {
		return model.Patient{}, err
	}
	if current.Version != input.Version {
		return model.Patient{}, ErrConflict
	}
	if current.SignatureState == "1" {
		return model.Patient{}, ErrConflict
	}
	var signerUserID int64
	var signerName string
	signerEmployeeNo := strings.TrimSpace(input.SignerEmployeeNo)
	if user.ID <= 0 || (signerEmployeeNo != strings.TrimSpace(user.EmployeeNo) && signerEmployeeNo != strings.TrimSpace(user.Username)) {
		return model.Patient{}, ErrNotFound
	}
	signerUserID = user.ID
	signerName = strings.TrimSpace(user.RealName)
	if signerName == "" {
		signerName = strings.TrimSpace(user.Username)
	}
	if signerName == "" {
		signerName = signerEmployeeNo
	}
	result, err := tx.ExecContext(ctx, `UPDATE patients SET shenqian_status='1', shenqianr_name=?,
		signed_by_user_id=?, signed_at=CURRENT_TIMESTAMP, version=version+1
		WHERE project_id=? AND emg_seq=? AND deleted_at IS NULL AND version=?`,
		signerName, signerUserID, projectID, emgSeq, input.Version)
	if err != nil {
		return model.Patient{}, err
	}
	if err := requirePatientOperationRow(result); err != nil {
		return model.Patient{}, err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"emgSeq": emgSeq, "version": input.Version + 1, "signerUserId": signerUserID,
		"signerEmployeeNo": signerEmployeeNo, "signerName": signerName,
	}); err != nil {
		return model.Patient{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Patient{}, err
	}
	return s.GetPatientByEmgSeq(ctx, projectID, emgSeq, user)
}

// UpdatePatientGreenChannelAudited 更新患者绿色通道；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdatePatientGreenChannelAudited(ctx context.Context, projectID, emgSeq int64, input model.PatientGreenChannelInput, user model.User, event model.PatientOperationAuditEvent) (model.Patient, error) {
	if err := model.ValidatePatientGreenChannelInput(input); err != nil {
		return model.Patient{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Patient{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockedPatientOperation(ctx, tx, projectID, emgSeq, user)
	if err != nil {
		return model.Patient{}, err
	}
	if current.Version != input.Version {
		return model.Patient{}, ErrConflict
	}
	if err := validatePatientGreenChannelProfile(current, input.Enabled); err != nil {
		return model.Patient{}, err
	}
	code, name := "0", "未开通"
	if input.Enabled {
		code, name = "1", "绿色通道"
	}
	result, err := tx.ExecContext(ctx, `UPDATE patients SET grn_chl=?, grn_chl_name=?, version=version+1
		WHERE project_id=? AND emg_seq=? AND deleted_at IS NULL AND version=?`,
		code, name, projectID, emgSeq, input.Version)
	if err != nil {
		return model.Patient{}, err
	}
	if err := requirePatientOperationRow(result); err != nil {
		return model.Patient{}, err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"emgSeq": emgSeq, "enabled": input.Enabled, "version": input.Version + 1,
	}); err != nil {
		return model.Patient{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Patient{}, err
	}
	return s.GetPatientByEmgSeq(ctx, projectID, emgSeq, user)
}

// DeletePatientAudited 删除患者；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeletePatientAudited(ctx context.Context, projectID, emgSeq, version int64, user model.User, event model.PatientOperationAuditEvent) error {
	if err := model.ValidatePatientVersion(version); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockedPatientOperation(ctx, tx, projectID, emgSeq, user)
	if err != nil {
		return err
	}
	if current.Version != version {
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `UPDATE room_observation_beds
		SET emg_seq=NULL, assigned_at=NULL, version=version+1
		WHERE project_id=? AND emg_seq=? AND status='ACTIVE'`, projectID, emgSeq); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE patients SET deleted_at=CURRENT_TIMESTAMP,
		deleted_by_user_id=?, lq_bed_nam='', fss_bed_nam='', lg_bed_nam='',
		frlg_bed_nam='', cy_bed='', bed_num='', emg_bed='', version=version+1
		WHERE project_id=? AND emg_seq=? AND deleted_at IS NULL AND version=?`,
		user.ID, projectID, emgSeq, version)
	if err != nil {
		return err
	}
	if err := requirePatientOperationRow(result); err != nil {
		return err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"emgSeq": emgSeq, "version": version + 1, "deleteMode": "SOFT",
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// CreatePatientOutcomeAudited 创建患者去向；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreatePatientOutcomeAudited(ctx context.Context, projectID, emgSeq int64, user model.User, input model.PatientOutcomeCreateInput, event model.PatientOperationAuditEvent) (model.RegistrationEditOutcome, error) {
	if err := model.ValidatePatientOutcomeCreateInput(input); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	outcomeAt, _ := model.NormalizePatientOperationTimestamp(input.OutcomeAt)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockedPatientOperation(ctx, tx, projectID, emgSeq, user)
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if current.Version != input.Version {
		return model.RegistrationEditOutcome{}, ErrConflict
	}
	bedNumber, err := applyPatientOutcomeBed(ctx, tx, projectID, emgSeq, input)
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	statusCode := strings.TrimSpace(input.StatusCode)
	statusName := preTriageDictionaryLabel(ctx, tx, projectID, statusCode, []string{"CST_DSP_COD", "BRQX", "FZBRQX"})
	departmentName := preTriageDictionaryLabel(ctx, tx, projectID, input.DepartmentCode, []string{"FENKE", "EMG_FK_COD"})
	fields, err := json.Marshal(map[string]any{
		"bedId": input.BedID, "bedVersion": input.BedVersion,
		"jbzdDes": input.Diagnosis, "ryzdXy": input.DiagnosisCodes,
		"departmentName": departmentName, "cstHzqxCod": input.DestinationCode,
		"emgDepCod": input.EmergencyLevelCode, "zyCode": input.TransferredCode,
		"abnId": input.OtherHospitalID, "sqlNurNbr": input.EscortNurse,
		"receiveNur": input.ReceivingNurse, "doctorQm": input.DoctorSignature,
		"czqkFlag": input.DisposalFlag, "czqkInfo": normalizedDisposalDetails(input),
		"cstRosc": input.ROSC, "qgcg": input.TrachealIntubation,
	})
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO registration_outcomes(
		project_id, emg_seq, outcome_at, status_code, department_code, bed_number,
		inpatient_number, description, nurse_user_id, nurse_name, outcome_remark,
		remark, fields, department_id, owner_user_id
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		projectID, emgSeq, outcomeAt, statusCode, strings.TrimSpace(input.DepartmentCode), bedNumber,
		strings.TrimSpace(input.InpatientNumber), strings.TrimSpace(input.TransferredHospital), user.ID,
		patientOutcomeNurseName(input, user), strings.TrimSpace(input.Remark), strings.TrimSpace(input.OutcomeRemark), fields,
		current.DepartmentID, user.ID)
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	outcomeID, err := result.LastInsertId()
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	patientUpdate, err := tx.ExecContext(ctx, `UPDATE patients SET sql_dat=?, cst_dsp_cod=?,
		cst_dsp_cod_name_new=?, sql_inpatient_num=?, binganhao=?,
		his_ys_zd=CASE WHEN ?='' THEN his_ys_zd ELSE ? END,
		version=version+1
		WHERE project_id=? AND emg_seq=? AND deleted_at IS NULL AND version=?`,
		outcomeAt, statusCode, statusName, strings.TrimSpace(input.InpatientNumber), strings.TrimSpace(input.MedicalRecordNo),
		strings.TrimSpace(input.Diagnosis), strings.TrimSpace(input.Diagnosis), projectID, emgSeq, input.Version)
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if err := requirePatientOperationRow(patientUpdate); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"emgSeq": emgSeq, "sqlSeq": outcomeID, "statusCode": statusCode,
		"bedId": input.BedID, "version": input.Version + 1,
	}); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	return model.RegistrationEditOutcome{
		SQLSeq: outcomeID, ProjectID: projectID, EmgSeq: emgSeq, SQLDat: outcomeAt,
		SQLStaCod: statusCode, SQLDepCod: strings.TrimSpace(input.DepartmentCode), SQLBed: bedNumber,
		SQLInpatientNum: strings.TrimSpace(input.InpatientNumber), SQLDes: strings.TrimSpace(input.TransferredHospital),
		SQLNurNam: patientOutcomeNurseName(input, user), SQLRemark: strings.TrimSpace(input.Remark), Remark: strings.TrimSpace(input.OutcomeRemark),
		Fields: map[string]any{
			"bedId": input.BedID, "jbzdDes": strings.TrimSpace(input.Diagnosis), "ryzdXy": strings.TrimSpace(input.DiagnosisCodes),
			"statusName": statusName, "departmentName": departmentName, "cstHzqxCod": strings.TrimSpace(input.DestinationCode),
			"emgDepCod": strings.TrimSpace(input.EmergencyLevelCode), "zyCode": strings.TrimSpace(input.TransferredCode),
			"abnId": strings.TrimSpace(input.OtherHospitalID), "sqlNurNbr": strings.TrimSpace(input.EscortNurse),
			"receiveNur": strings.TrimSpace(input.ReceivingNurse), "doctorQm": strings.TrimSpace(input.DoctorSignature),
			"czqkFlag": input.DisposalFlag, "czqkInfo": normalizedDisposalDetails(input),
			"cstRosc": strings.TrimSpace(input.ROSC), "qgcg": strings.TrimSpace(input.TrachealIntubation),
		},
		DepartmentID: current.DepartmentID, OwnerUserID: user.ID, Version: 1,
	}, nil
}

// patientOutcomeNurseName 生成患者去向护士，并保持调用方约定的输入、输出和错误边界。
func patientOutcomeNurseName(input model.PatientOutcomeCreateInput, user model.User) string {
	if value := strings.TrimSpace(input.EscortNurse); value != "" {
		return value
	}
	return storehelper.DisplayUserName(user)
}

// normalizedDisposalDetails 执行详情，并保持调用方约定的输入、输出和错误边界。
func normalizedDisposalDetails(input model.PatientOutcomeCreateInput) string {
	if input.DisposalFlag != 1 {
		return ""
	}
	return strings.TrimSpace(input.DisposalDetails)
}
