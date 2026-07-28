// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：patient_operations.go
// 功能说明：负责患者操作相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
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
	if scope, scopeArgs := patientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	patient, err := scanPatient(s.db.QueryRowContext(ctx, patientSelect+" WHERE "+strings.Join(where, " AND "), args...))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Patient{}, ErrNotFound
	}
	return patient, err
}

// ListPatientStatistics 查询患者统计，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPatientStatistics(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) (model.PatientStatistics, error) {
	where, args := patientWhere(user, projectID, query)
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
	err = tx.QueryRowContext(ctx, `SELECT u.user_id,
		COALESCE(NULLIF(u.real_name,''), NULLIF(u.nick_name,''), NULLIF(u.user_name,''), u.employee_no)
		FROM users u
		JOIN user_roles ur ON ur.user_id=u.user_id
		JOIN roles r ON r.role_id=ur.role_id AND r.project_id=?
		WHERE `+activeProjectUserWhere+` AND u.employee_no=?
		ORDER BY r.role_level, r.role_id LIMIT 1`, projectID, signerEmployeeNo).Scan(&signerUserID, &signerName)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Patient{}, ErrNotFound
	}
	if err != nil {
		return model.Patient{}, err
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
	return displayUserName(user)
}

// normalizedDisposalDetails 执行详情，并保持调用方约定的输入、输出和错误边界。
func normalizedDisposalDetails(input model.PatientOutcomeCreateInput) string {
	if input.DisposalFlag != 1 {
		return ""
	}
	return strings.TrimSpace(input.DisposalDetails)
}

// ListPatientHealthEducation 查询患者健康宣教，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPatientHealthEducation(ctx context.Context, projectID, emgSeq int64, user model.User) ([]model.PatientHealthEducation, error) {
	if _, err := s.GetPatientByEmgSeq(ctx, projectID, emgSeq, user); err != nil {
		return nil, err
	}
	where := []string{"project_id=?", "emg_seq=?", "status='ACTIVE'"}
	args := []any{projectID, emgSeq}
	if scope, scopeArgs := registrationScope(user, projectID, ""); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT education_id, project_id, emg_seq,
		DATE_FORMAT(education_at, '%Y-%m-%d %H:%i:%s'), education_content,
		education_item, education_object, education_timing, education_method,
		education_result, remark, department_id, owner_user_id, version,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM patient_health_education_records WHERE `+strings.Join(where, " AND ")+`
		ORDER BY education_at DESC, education_id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.PatientHealthEducation, 0)
	for rows.Next() {
		var item model.PatientHealthEducation
		if err := rows.Scan(&item.EducationID, &item.ProjectID, &item.EmgSeq, &item.EducationAt,
			&item.EducationContent, &item.EducationItem, &item.EducationObject, &item.EducationTiming,
			&item.EducationMethod, &item.EducationResult, &item.Remark, &item.DepartmentID,
			&item.OwnerUserID, &item.Version, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// ListPatientHealthEducationCatalog 查询患者健康宣教，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPatientHealthEducationCatalog(ctx context.Context, projectID int64) (model.PatientHealthEducationCatalog, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT item_no, parent_no, item_name, content
		FROM patient_health_education_items
		WHERE project_id=? AND enable_state=1
		ORDER BY show_order, item_no`, projectID)
	if err != nil {
		return model.PatientHealthEducationCatalog{}, err
	}
	defer rows.Close()
	type catalogItem struct {
		itemNo, parentNo, itemName, content string
	}
	childrenByParent := make(map[string][]catalogItem)
	for rows.Next() {
		var item catalogItem
		if err := rows.Scan(&item.itemNo, &item.parentNo, &item.itemName, &item.content); err != nil {
			return model.PatientHealthEducationCatalog{}, err
		}
		childrenByParent[item.parentNo] = append(childrenByParent[item.parentNo], item)
	}
	if err := rows.Err(); err != nil {
		return model.PatientHealthEducationCatalog{}, err
	}
	var buildChildren func(string, map[string]bool) []model.PatientHealthEducationCatalogNode
	buildChildren = func(parentNo string, ancestors map[string]bool) []model.PatientHealthEducationCatalogNode {
		items := childrenByParent[parentNo]
		result := make([]model.PatientHealthEducationCatalogNode, 0, len(items))
		for _, item := range items {
			if ancestors[item.itemNo] {
				continue
			}
			nextAncestors := make(map[string]bool, len(ancestors)+1)
			for key, value := range ancestors {
				nextAncestors[key] = value
			}
			nextAncestors[item.itemNo] = true
			result = append(result, model.PatientHealthEducationCatalogNode{
				ID: item.itemNo, Label: item.itemName, Content: item.content,
				Children: buildChildren(item.itemNo, nextAncestors),
			})
		}
		return result
	}
	tree := make([]model.PatientHealthEducationCatalogNode, 0, 1)
	if children := buildChildren("00100", map[string]bool{"00100": true}); len(children) > 0 {
		tree = append(tree, model.PatientHealthEducationCatalogNode{
			ID: "00100", Label: "健康教育", Disabled: true, Children: children,
		})
	}
	dictionaries, err := s.ListRegistrationEditDictionaries(ctx, projectID, "")
	if err != nil {
		return model.PatientHealthEducationCatalog{}, err
	}
	options := make(map[string][]model.RegistrationEditDictionaryItem, 5)
	for _, key := range []string{"jynr", "jyff", "jyxg", "jysj", "jydx"} {
		items := dictionaries[key]
		if items == nil {
			items = []model.RegistrationEditDictionaryItem{}
		}
		options[key] = items
	}
	return model.PatientHealthEducationCatalog{Tree: tree, Options: options}, nil
}

// CreatePatientHealthEducationAudited 创建患者健康宣教；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreatePatientHealthEducationAudited(ctx context.Context, projectID, emgSeq int64, user model.User, input model.PatientHealthEducationInput, event model.PatientOperationAuditEvent) (model.PatientHealthEducation, error) {
	if err := model.ValidatePatientHealthEducationInput(input); err != nil {
		return model.PatientHealthEducation{}, err
	}
	educationAt, _ := model.NormalizePatientOperationTimestamp(input.EducationAt)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PatientHealthEducation{}, err
	}
	defer func() { _ = tx.Rollback() }()
	patient, err := lockedPatientOperation(ctx, tx, projectID, emgSeq, user)
	if err != nil {
		return model.PatientHealthEducation{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO patient_health_education_records(
		project_id, emg_seq, education_at, education_content, education_item,
		education_object, education_timing, education_method, education_result,
		remark, department_id, owner_user_id
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		projectID, emgSeq, educationAt, strings.TrimSpace(input.EducationContent), strings.TrimSpace(input.EducationItem),
		strings.TrimSpace(input.EducationObject), strings.TrimSpace(input.EducationTiming), strings.TrimSpace(input.EducationMethod),
		strings.TrimSpace(input.EducationResult), strings.TrimSpace(input.Remark), patient.DepartmentID, user.ID)
	if err != nil {
		return model.PatientHealthEducation{}, err
	}
	educationID, err := result.LastInsertId()
	if err != nil {
		return model.PatientHealthEducation{}, err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"emgSeq": emgSeq, "educationId": educationID, "version": 1,
	}); err != nil {
		return model.PatientHealthEducation{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PatientHealthEducation{}, err
	}
	return model.PatientHealthEducation{
		EducationID: educationID, ProjectID: projectID, EmgSeq: emgSeq, EducationAt: educationAt,
		EducationContent: strings.TrimSpace(input.EducationContent), EducationItem: strings.TrimSpace(input.EducationItem),
		EducationObject: strings.TrimSpace(input.EducationObject), EducationTiming: strings.TrimSpace(input.EducationTiming),
		EducationMethod: strings.TrimSpace(input.EducationMethod), EducationResult: strings.TrimSpace(input.EducationResult),
		Remark: strings.TrimSpace(input.Remark), DepartmentID: patient.DepartmentID, OwnerUserID: user.ID, Version: 1,
	}, nil
}

// DeletePatientHealthEducationAudited 删除患者健康宣教；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeletePatientHealthEducationAudited(ctx context.Context, projectID, emgSeq, educationID, version int64, user model.User, event model.PatientOperationAuditEvent) error {
	if err := model.ValidatePatientVersion(version); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := lockedPatientOperation(ctx, tx, projectID, emgSeq, user); err != nil {
		return err
	}
	var persistedVersion, departmentID, ownerUserID int64
	err = tx.QueryRowContext(ctx, `SELECT version, department_id, owner_user_id
		FROM patient_health_education_records
		WHERE education_id=? AND project_id=? AND emg_seq=? AND status='ACTIVE' FOR UPDATE`,
		educationID, projectID, emgSeq).Scan(&persistedVersion, &departmentID, &ownerUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !authz.CanAccessRow(user, projectID, departmentID, ownerUserID) {
		return ErrAccessDenied
	}
	if persistedVersion != version {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE patient_health_education_records
		SET status='DELETED', version=version+1
		WHERE education_id=? AND project_id=? AND emg_seq=? AND status='ACTIVE' AND version=?`,
		educationID, projectID, emgSeq, version)
	if err != nil {
		return err
	}
	if err := requirePatientOperationRow(result); err != nil {
		return err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"emgSeq": emgSeq, "educationId": educationID, "version": version + 1,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ListPatientVitalSigns 查询患者，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPatientVitalSigns(ctx context.Context, projectID, emgSeq int64, user model.User, startDate, endDate string) ([]model.PatientVitalSign, error) {
	patient, err := s.GetPatientByEmgSeq(ctx, projectID, emgSeq, user)
	if err != nil {
		return nil, err
	}
	result := make([]model.PatientVitalSign, 0)
	var detailFields []byte
	err = s.db.QueryRowContext(ctx, `SELECT fields FROM registration_edit_details WHERE project_id=? AND emg_seq=?`, projectID, emgSeq).Scan(&detailFields)
	if err == nil {
		var fields map[string]any
		if json.Unmarshal(detailFields, &fields) == nil {
			item := patientVitalSignFromFields(fields, patient.EmgDat, "PRE_TRIAGE")
			if patientVitalSignHasValue(item) && patientVitalSignInRange(item.RecordedAt, startDate, endDate) {
				result = append(result, item)
			}
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DATE_FORMAT(r.occurred_at, '%Y-%m-%d %H:%i:%s'), r.fields
		FROM nurse_workstation_records r
		WHERE r.project_id=? AND r.emg_seq=? AND r.status='ACTIVE'
		AND (r.record_type='nursing-condition' OR
			(r.record_type='documents' AND JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.nursingManagementType'))='condition-record'))
		AND (?='' OR r.occurred_at>=CONCAT(?, ' 00:00:00'))
		AND (?='' OR r.occurred_at<=CONCAT(?, ' 23:59:59'))
		ORDER BY r.occurred_at, r.record_id`, projectID, emgSeq, startDate, startDate, endDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var occurredAt string
		var raw []byte
		if err := rows.Scan(&occurredAt, &raw); err != nil {
			return nil, err
		}
		var fields map[string]any
		if json.Unmarshal(raw, &fields) != nil {
			continue
		}
		item := patientVitalSignFromFields(fields, occurredAt, "NURSING_CONDITION")
		if patientVitalSignHasValue(item) {
			result = append(result, item)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(result, func(i, j int) bool { return result[i].RecordedAt < result[j].RecordedAt })
	return result, nil
}

// ListPatientVisitHistory 查询患者就诊，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPatientVisitHistory(ctx context.Context, projectID, emgSeq int64, user model.User) ([]model.Patient, error) {
	current, err := s.GetPatientByEmgSeq(ctx, projectID, emgSeq, user)
	if err != nil {
		return nil, err
	}
	identityColumn, identityValue := "emg_seq", fmt.Sprint(emgSeq)
	for _, candidate := range []struct{ column, value string }{
		{"bingrenid", current.BingrenID}, {"id_nbr", current.IdNbr}, {"vst_cad", current.VstCad},
	} {
		if strings.TrimSpace(candidate.value) != "" {
			identityColumn, identityValue = candidate.column, strings.TrimSpace(candidate.value)
			break
		}
	}
	where := []string{"project_id=?", "deleted_at IS NULL", identityColumn + "=?"}
	args := []any{projectID, identityValue}
	if identityColumn == "emg_seq" {
		args[1] = emgSeq
	}
	if scope, scopeArgs := patientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	rows, err := s.db.QueryContext(ctx, patientSelect+" WHERE "+strings.Join(where, " AND ")+" ORDER BY emg_dat DESC, patient_id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.Patient, 0)
	for rows.Next() {
		patient, err := scanPatient(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, patient)
	}
	return result, rows.Err()
}

// CreatePatientPrintJobAudited 创建患者打印任务；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreatePatientPrintJobAudited(ctx context.Context, projectID, emgSeq int64, user model.User, printType string, event model.PatientOperationAuditEvent) (model.PatientPrintJob, error) {
	printType, err := model.NormalizePatientPrintType(printType)
	if err != nil {
		return model.PatientPrintJob{}, err
	}
	patient, err := s.GetPatientByEmgSeq(ctx, projectID, emgSeq, user)
	if err != nil {
		return model.PatientPrintJob{}, err
	}
	payload := map[string]any{"patient": patient}
	if printType == model.PatientPrintTypeMedicalOrder {
		orders, err := s.ListNurseRecords(ctx, projectID, user, model.NurseRecordQuery{
			Resource: model.NurseResourceOrders, EmgSeq: emgSeq, PageNum: 1, PageSize: 100,
		})
		if err != nil {
			return model.PatientPrintJob{}, err
		}
		payload["orders"] = orders.Rows
		payload["total"] = orders.Total
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return model.PatientPrintJob{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PatientPrintJob{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `INSERT INTO patient_print_jobs(
		project_id, emg_seq, print_type, payload, requested_by_user_id, status
	) VALUES(?,?,?,?,?,'READY')`, projectID, emgSeq, printType, encoded, user.ID)
	if err != nil {
		return model.PatientPrintJob{}, err
	}
	jobID, err := result.LastInsertId()
	if err != nil {
		return model.PatientPrintJob{}, err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"emgSeq": emgSeq, "printJobId": jobID, "printType": printType,
	}); err != nil {
		return model.PatientPrintJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PatientPrintJob{}, err
	}
	return model.PatientPrintJob{
		PrintJobID: jobID, ProjectID: projectID, EmgSeq: emgSeq, Type: printType,
		Payload: payload, Status: "READY", Version: 1,
	}, nil
}

// lockedPatientOperation 执行患者操作，并保持调用方约定的输入、输出和错误边界。
func lockedPatientOperation(ctx context.Context, tx *sql.Tx, projectID, emgSeq int64, user model.User) (patientOperationRecord, error) {
	var record patientOperationRecord
	err := tx.QueryRowContext(ctx, `SELECT patient_id, emg_seq, version, department_id,
		owner_user_id, CASE WHEN shenqian_status='1' OR signed_by_user_id>0 OR shenqianr_name<>'' THEN '1' ELSE '0' END,
		bingrenid, vst_cad, cst_nam, id_nbr, phe_nbr, bth_dat, cst_sex_cod
		FROM patients WHERE project_id=? AND emg_seq=? AND deleted_at IS NULL FOR UPDATE`,
		projectID, emgSeq).Scan(&record.PatientID, &record.EmgSeq, &record.Version,
		&record.DepartmentID, &record.OwnerUserID, &record.SignatureState, &record.BingrenID,
		&record.VisitCard, &record.PatientName, &record.IdentityNumber, &record.Phone,
		&record.BirthDate, &record.SexCode)
	if errors.Is(err, sql.ErrNoRows) {
		return patientOperationRecord{}, ErrNotFound
	}
	if err != nil {
		return patientOperationRecord{}, err
	}
	if !authz.CanAccessRow(user, projectID, record.DepartmentID, record.OwnerUserID) {
		return patientOperationRecord{}, ErrAccessDenied
	}
	return record, nil
}

// validatePatientGreenChannelProfile 校验患者绿色通道个人资料，并保持调用方约定的输入、输出和错误边界。
func validatePatientGreenChannelProfile(record patientOperationRecord, enabled bool) error {
	missing := make([]string, 0, 7)
	if strings.TrimSpace(record.BingrenID) == "" {
		missing = append(missing, "病人主索引")
	}
	if enabled {
		for _, field := range []struct {
			label string
			value string
		}{
			{label: "姓名", value: record.PatientName},
			{label: "身份证号", value: record.IdentityNumber},
			{label: "电话号码", value: record.Phone},
			{label: "出生日期", value: record.BirthDate},
			{label: "性别", value: record.SexCode},
			{label: "就诊卡号", value: record.VisitCard},
		} {
			if strings.TrimSpace(field.value) == "" {
				missing = append(missing, field.label)
			}
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("病人基本信息不全，缺少：%s", strings.Join(missing, "、"))
	}
	return nil
}

// applyPatientOutcomeBed 应用患者去向床位，并保持调用方约定的输入、输出和错误边界。
func applyPatientOutcomeBed(ctx context.Context, tx *sql.Tx, projectID, emgSeq int64, input model.PatientOutcomeCreateInput) (string, error) {
	expectedType, requiresBed := model.PatientOutcomeBedType(input.StatusCode)
	var currentBedID sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT bed_id FROM room_observation_beds
		WHERE project_id=? AND emg_seq=? AND status='ACTIVE' LIMIT 1`, projectID, emgSeq).Scan(&currentBedID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if input.BedID == 0 {
		// 实现说明：此处保留该处理步骤，用于维持当前业务结果和边界条件。
		return "", nil
	}
	ids := []int64{input.BedID}
	if currentBedID.Valid && currentBedID.Int64 != input.BedID {
		ids = append(ids, currentBedID.Int64)
	}
	beds, err := lockedRoomObservationBeds(ctx, tx, projectID, ids...)
	if err != nil {
		return "", err
	}
	target := beds[input.BedID]
	if !requiresBed || target.BedType != expectedType {
		return "", ErrRoomObservationBedTypeMismatch
	}
	if target.Version != input.BedVersion {
		return "", ErrConflict
	}
	if target.EmgSeq.Valid && target.EmgSeq.Int64 != emgSeq {
		return "", ErrRoomObservationBedOccupied
	}
	if currentBedID.Valid && currentBedID.Int64 != input.BedID {
		if err := updateRoomObservationBedAssignment(ctx, tx, beds[currentBedID.Int64], 0); err != nil {
			return "", err
		}
	}
	if !target.EmgSeq.Valid {
		if err := updateRoomObservationBedAssignment(ctx, tx, target, emgSeq); err != nil {
			return "", err
		}
	}
	if err := updateRoomObservationPatientBed(ctx, tx, projectID, emgSeq, target); err != nil {
		return "", err
	}
	if err := verifyPatientOutcomeBedAssignment(ctx, tx, projectID, emgSeq, input.BedID, currentBedID); err != nil {
		return "", err
	}
	return target.BedNum, nil
}

// verifyPatientOutcomeBedAssignment 验证患者去向床位，并保持调用方约定的输入、输出和错误边界。
func verifyPatientOutcomeBedAssignment(
	ctx context.Context,
	tx *sql.Tx,
	projectID, emgSeq, targetBedID int64,
	previousBedID sql.NullInt64,
) error {
	var assignedPatient sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT emg_seq FROM room_observation_beds
		WHERE project_id=? AND bed_id=? AND status='ACTIVE'`, projectID, targetBedID).Scan(&assignedPatient); err != nil {
		return err
	}
	if !assignedPatient.Valid || assignedPatient.Int64 != emgSeq {
		return ErrConflict
	}
	if !previousBedID.Valid || previousBedID.Int64 == targetBedID {
		return nil
	}
	var previousPatient sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT emg_seq FROM room_observation_beds
		WHERE project_id=? AND bed_id=? AND status='ACTIVE'`, projectID, previousBedID.Int64).Scan(&previousPatient); err != nil {
		return err
	}
	if previousPatient.Valid {
		return ErrConflict
	}
	return nil
}

// patientVitalSignFromFields 构建患者字段，并保持调用方约定的输入、输出和错误边界。
func patientVitalSignFromFields(fields map[string]any, fallbackTime, source string) model.PatientVitalSign {
	recordedAt := firstPatientOperationField(fields, "hlDate", "recordedAt", "emgDat", "createTime")
	if recordedAt == "" {
		recordedAt = fallbackTime
	}
	return model.PatientVitalSign{
		RecordedAt:        recordedAt,
		Temperature:       firstPatientOperationField(fields, "tmpNbr", "temperature", "tw"),
		Pulse:             firstPatientOperationField(fields, "plsRte", "pulse", "mb"),
		HeartRate:         firstPatientOperationField(fields, "hrtRte", "heartRate", "xl"),
		RespiratoryRate:   firstPatientOperationField(fields, "breNbr", "respiratoryRate", "hx"),
		SystolicPressure:  firstPatientOperationField(fields, "sbpupNbr", "sbpUpNbr", "systolicPressure"),
		DiastolicPressure: firstPatientOperationField(fields, "sbpdownNbr", "sbpDownNbr", "diastolicPressure"),
		OxygenSaturation:  firstPatientOperationField(fields, "oxyNbr", "oxygenSaturation", "xybhd"),
		PainScore:         firstPatientOperationField(fields, "nrsSco", "painScore"),
		Intake:            firstPatientOperationField(fields, "incoming", "intake", "zrl"),
		Output:            firstPatientOperationField(fields, "oncoming", "output", "zcl"),
		Weight:            firstPatientOperationField(fields, "weight", "tz"),
		Source:            source,
	}
}

// patientVitalSignHasValue 执行患者，并保持调用方约定的输入、输出和错误边界。
func patientVitalSignHasValue(item model.PatientVitalSign) bool {
	return item.Temperature != "" || item.Pulse != "" || item.HeartRate != "" ||
		item.RespiratoryRate != "" || item.SystolicPressure != "" || item.DiastolicPressure != "" ||
		item.OxygenSaturation != "" || item.PainScore != "" || item.Intake != "" || item.Output != "" || item.Weight != ""
}

// patientVitalSignInRange 执行患者，并保持调用方约定的输入、输出和错误边界。
func patientVitalSignInRange(recordedAt, startDate, endDate string) bool {
	date := recordedAt
	if len(date) > 10 {
		date = date[:10]
	}
	return (startDate == "" || date >= startDate) && (endDate == "" || date <= endDate)
}

// firstPatientOperationField 按兼容键名顺序读取患者操作字段，忽略 nil、空白和字符串形式的空值。
func firstPatientOperationField(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := fields[key]; ok && value != nil {
			text := strings.TrimSpace(fmt.Sprint(value))
			if text != "" && text != "<nil>" {
				return text
			}
		}
	}
	return ""
}

// requirePatientOperationRow 校验并取得患者操作，并保持调用方约定的输入、输出和错误边界。
func requirePatientOperationRow(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrConflict
	}
	return nil
}

// writePatientOperationAudit 写入患者操作审计，并保持调用方约定的输入、输出和错误边界。
func writePatientOperationAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.PatientOperationAuditEvent, metadata map[string]any) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" || strings.TrimSpace(event.Method) == "" || strings.TrimSpace(event.Path) == "" {
		return errors.New("patient operation audit metadata is required")
	}
	metadata["message"] = event.Detail
	detail, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}
