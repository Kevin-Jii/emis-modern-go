// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：registration_edit.go
// 功能说明：负责登记编辑相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package registrationstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

var (
	ErrRegistrationEditOutcomePatientMismatch = errors.New("registration outcome patient cannot be changed")
	ErrRegistrationEditDictionaryType         = errors.New("registration edit dictionary type is invalid")
	ErrRegistrationEditBedType                = errors.New("registration edit bed type is invalid")
)

const registrationEditPatientSelect = `
	p.patient_id, p.project_id, p.emg_seq, p.vst_cad, p.binganhao,
	p.sql_inpatient_num, p.cst_nam, p.cst_sex_cod, p.id_nbr, p.phe_nbr,
	p.cst_adr, p.bth_dat, p.cst_age, p.cst_age_cod, p.emg_dat,
	p.emg_dep_cod, p.emg_fk_code, COALESCE(p.pre_dgn_cod, ''), COALESCE(p.his_ys_zd, ''),
	p.cst_dsp_cod, p.arv_chl_cod, p.grn_chl, p.sql_dat,
	p.lq_bed_nam, p.fss_bed_nam, p.lg_bed_nam, p.frlg_bed_nam,
	p.emg_bed, p.doctor_name, p.classification, p.department_id, p.owner_user_id`

const registrationEditOutcomeSelect = `
	o.sql_seq, o.project_id, o.emg_seq,
	DATE_FORMAT(o.outcome_at, '%Y-%m-%d %H:%i:%s'), o.status_code,
	o.department_code, o.bed_number, o.inpatient_number, o.description,
	o.nurse_name, o.outcome_remark, o.remark, o.fields,
	o.department_id, o.owner_user_id, o.version,
	DATE_FORMAT(o.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(o.update_time, '%Y-%m-%d %H:%i:%s')`

type registrationEditPatient struct {
	PatientID            int64
	ProjectID            int64
	EmgSeq               int64
	VisitCard            string
	MedicalRecordNumber  string
	InpatientNumber      string
	Name                 string
	SexCode              string
	IdentityNumber       string
	Phone                string
	Address              string
	BirthDate            string
	Age                  string
	AgeUnit              string
	RegisteredAt         string
	EmergencyDepartment  string
	TriageDepartment     string
	PreliminaryDiagnosis string
	HISDiagnosis         string
	DestinationCode      string
	ArrivalCode          string
	GreenChannel         string
	OutcomeAt            string
	RescueBed            string
	ResuscitationBed     string
	ObservationBed       string
	FeverObservationBed  string
	EmergencyBed         string
	DoctorName           string
	Classification       string
	DepartmentID         int64
	OwnerUserID          int64
}

type registrationEditScanner interface{ Scan(...any) error }

// GetRegistrationEditDetail 读取登记编辑详情，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetRegistrationEditDetail(ctx context.Context, projectID, emgSeq int64, user model.User) (model.RegistrationEditDetail, error) {
	patient, err := scanRegistrationEditPatient(s.db.QueryRowContext(ctx,
		"SELECT "+registrationEditPatientSelect+" FROM patients p WHERE p.project_id=? AND p.emg_seq=? AND p.deleted_at IS NULL",
		projectID, emgSeq))
	if errors.Is(err, sql.ErrNoRows) {
		return model.RegistrationEditDetail{}, ErrNotFound
	}
	if err != nil {
		return model.RegistrationEditDetail{}, err
	}
	if !authz.CanAccessRow(user, projectID, patient.DepartmentID, patient.OwnerUserID) {
		return model.RegistrationEditDetail{}, ErrAccessDenied
	}
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	if err := campusctx.EnsureVisible(ctx, s.db, ErrNotFound, "patients", campusID, narrowing,
		"project_id=? AND emg_seq=?", projectID, emgSeq); err != nil {
		return model.RegistrationEditDetail{}, err
	}

	detail := model.RegistrationEditDetail{
		PatientID: patient.PatientID, ProjectID: patient.ProjectID, EmgSeq: patient.EmgSeq,
		Fields: map[string]any{}, DepartmentID: patient.DepartmentID, OwnerUserID: patient.OwnerUserID,
		Version: 1,
	}
	var rawFields []byte
	err = s.db.QueryRowContext(ctx, `SELECT fields, version,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM registration_edit_details WHERE project_id=? AND emg_seq=?`, projectID, emgSeq).
		Scan(&rawFields, &detail.Version, &detail.CreatedAt, &detail.UpdatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return model.RegistrationEditDetail{}, err
	}
	if err == nil {
		if decodeErr := json.Unmarshal(rawFields, &detail.Fields); decodeErr != nil {
			return model.RegistrationEditDetail{}, fmt.Errorf("decode registration edit fields: %w", decodeErr)
		}
	}
	if detail.Fields == nil {
		detail.Fields = map[string]any{}
	}
	mergeRegistrationEditPatientFields(detail.Fields, patient)
	return detail, nil
}

// UpdateRegistrationEditAudited 更新登记编辑；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateRegistrationEditAudited(ctx context.Context, projectID int64, user model.User, input model.RegistrationEditInput, event model.RegistrationEditAuditEvent) (model.RegistrationEditDetail, error) {
	if err := model.ValidateRegistrationEditInput(input); err != nil {
		return model.RegistrationEditDetail{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.RegistrationEditDetail{}, err
	}
	defer func() { _ = tx.Rollback() }()

	patient, err := lockedRegistrationEditPatient(ctx, tx, projectID, input.EmgSeq, user)
	if err != nil {
		return model.RegistrationEditDetail{}, err
	}
	currentVersion, err := ensureLockedRegistrationEditDetail(ctx, tx, patient)
	if err != nil {
		return model.RegistrationEditDetail{}, err
	}
	if currentVersion != input.Version {
		return model.RegistrationEditDetail{}, ErrConflict
	}
	rawFields, err := json.Marshal(input.Fields)
	if err != nil {
		return model.RegistrationEditDetail{}, err
	}

	_, err = tx.ExecContext(ctx, `UPDATE patients SET
		vst_cad=?, binganhao=?, sql_inpatient_num=?, cst_nam=?, cst_sex_cod=?,
		id_nbr=?, phe_nbr=?, cst_adr=?, bth_dat=?, cst_age=?, cst_age_cod=?,
		emg_dat=?, emg_dep_cod=?, emg_fk_code=?, pre_dgn_cod=?, his_ys_zd=?,
		cst_dsp_cod=?, arv_chl_cod=?, grn_chl=?, sql_dat=?, lq_bed_nam=?,
		fss_bed_nam=?, lg_bed_nam=?, frlg_bed_nam=?, emg_bed=?, doctor_name=?, classification=?
		WHERE project_id=? AND emg_seq=?`,
		registrationEditString(input.Fields, "vstCad", patient.VisitCard),
		registrationEditString(input.Fields, "binganhao", patient.MedicalRecordNumber),
		registrationEditString(input.Fields, "sqlInpatientNum", patient.InpatientNumber),
		registrationEditString(input.Fields, "cstNam", patient.Name),
		registrationEditString(input.Fields, "cstSexCod", patient.SexCode),
		registrationEditString(input.Fields, "idNbr", patient.IdentityNumber),
		registrationEditString(input.Fields, "pheNbr", patient.Phone),
		registrationEditString(input.Fields, "cstAdr", patient.Address),
		registrationEditString(input.Fields, "bthDat", patient.BirthDate),
		registrationEditString(input.Fields, "cstAge", patient.Age),
		registrationEditString(input.Fields, "cstAgeCod", patient.AgeUnit),
		registrationEditString(input.Fields, "emgDat", patient.RegisteredAt),
		registrationEditString(input.Fields, "emgDepCod", patient.EmergencyDepartment),
		registrationEditString(input.Fields, "emgFkCod", patient.TriageDepartment),
		registrationEditString(input.Fields, "preDgnCod", patient.PreliminaryDiagnosis),
		registrationEditString(input.Fields, "hisYsZd", patient.HISDiagnosis),
		registrationEditString(input.Fields, "cstDspCod", patient.DestinationCode),
		registrationEditString(input.Fields, "arvChlCod", patient.ArrivalCode),
		registrationEditString(input.Fields, "grnChl", patient.GreenChannel),
		registrationEditString(input.Fields, "sqlDat", patient.OutcomeAt),
		registrationEditString(input.Fields, "lqBed", patient.RescueBed),
		registrationEditString(input.Fields, "fssBed", patient.ResuscitationBed),
		registrationEditString(input.Fields, "bedLgs", patient.ObservationBed),
		registrationEditString(input.Fields, "frlgBed", patient.FeverObservationBed),
		registrationEditString(input.Fields, "emgBed", patient.EmergencyBed),
		registrationEditString(input.Fields, "doctorName", patient.DoctorName),
		registrationEditString(input.Fields, "chkLvlCod", patient.Classification),
		projectID, input.EmgSeq)
	if err != nil {
		return model.RegistrationEditDetail{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE registration_edit_details
		SET fields=?, department_id=?, owner_user_id=?, version=version+1
		WHERE project_id=? AND emg_seq=? AND version=?`,
		rawFields, patient.DepartmentID, patient.OwnerUserID, projectID, input.EmgSeq, input.Version)
	if err != nil {
		return model.RegistrationEditDetail{}, err
	}
	if err := requireRegistrationEditRowsAffected(result); err != nil {
		return model.RegistrationEditDetail{}, err
	}
	if err := writeRegistrationEditAudit(ctx, tx, user, event, "registration", input.EmgSeq, input.Version+1); err != nil {
		return model.RegistrationEditDetail{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.RegistrationEditDetail{}, err
	}
	return s.GetRegistrationEditDetail(ctx, projectID, input.EmgSeq, user)
}

// ListRegistrationEditDepartments 查询登记编辑部门，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListRegistrationEditDepartments(ctx context.Context, projectID int64, condition string, pageNum, pageSize int) (model.RegistrationEditDepartmentPage, error) {
	empty := model.RegistrationEditDepartmentPage{Rows: []model.RegistrationEditDepartment{}, Total: 0, PageNum: pageNum, PageSize: pageSize}
	if projectID <= 0 {
		return empty, errors.New("project id must be positive")
	}
	condition = strings.TrimSpace(condition)
	where := []string{"project_id=?", "status='0'"}
	args := []any{projectID}
	if condition != "" {
		where = append(where, "(dept_name LIKE ? OR COALESCE(dept_code,'') LIKE ?)")
		like := "%" + condition + "%"
		args = append(args, like, like)
	}
	filter := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM departments WHERE "+filter, args...).Scan(&total); err != nil {
		if isMissingRelationError(err) {
			return empty, nil
		}
		return empty, err
	}
	offset := (pageNum - 1) * pageSize
	queryArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := s.db.QueryContext(ctx, `SELECT dept_id, COALESCE(dept_code,''), dept_name
		FROM departments WHERE `+filter+` ORDER BY order_num, dept_id LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		if isMissingRelationError(err) {
			return empty, nil
		}
		return empty, err
	}
	defer rows.Close()
	result := make([]model.RegistrationEditDepartment, 0)
	for rows.Next() {
		var department model.RegistrationEditDepartment
		if err := rows.Scan(&department.ID, &department.ComNo, &department.ComCName); err != nil {
			return empty, err
		}
		if strings.TrimSpace(department.ComNo) == "" {
			department.ComNo = strconv.FormatInt(department.ID, 10)
		}
		result = append(result, department)
	}
	if err := rows.Err(); err != nil {
		return empty, err
	}
	return model.RegistrationEditDepartmentPage{Rows: result, Total: total, PageNum: pageNum, PageSize: pageSize}, nil
}

// ListRegistrationEditDictionaries 查询登记编辑字典，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListRegistrationEditDictionaries(ctx context.Context, projectID int64, typeCode string) (map[string][]model.RegistrationEditDictionaryItem, error) {
	typeCode = strings.TrimSpace(typeCode)
	if len(typeCode) > 100 || !validRegistrationEditTypeCode(typeCode) {
		return nil, ErrRegistrationEditDictionaryType
	}
	result := make(map[string][]model.RegistrationEditDictionaryItem)
	if typeCode != "" {
		result[registrationEditDictionaryKey(typeCode)] = []model.RegistrationEditDictionaryItem{}
	}
	if projectID <= 0 {
		return nil, errors.New("project id must be positive")
	}
	query := `SELECT dictionary_item_id, type_code, info_code, info, COALESCE(remark, ''),
		parent_code, order_num, version
		FROM project_dictionary_items
		WHERE project_id=? AND status='0'`
	args := []any{projectID}
	if typeCode != "" {
		query += " AND type_code=?"
		args = append(args, typeCode)
	}
	query += " ORDER BY type_code, order_num, dictionary_item_id"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		if isMissingRelationError(err) {
			return result, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item model.RegistrationEditDictionaryItem
		if err := rows.Scan(&item.ID, &item.TypeCode, &item.InfoCode, &item.Info, &item.Remark,
			&item.ParentCode, &item.OrderNum, &item.Version); err != nil {
			return nil, err
		}
		key := registrationEditDictionaryKey(item.TypeCode)
		result[key] = append(result[key], item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func isMissingRelationError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "doesn't exist") ||
		strings.Contains(message, "no such table") ||
		strings.Contains(message, "unknown table")
}

// ListRegistrationEditBeds 查询登记编辑床位，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListRegistrationEditBeds(ctx context.Context, projectID, emgSeq int64, typeCode string, user model.User) ([]model.RegistrationEditBed, error) {
	if typeCode != "" && typeCode != "290" && typeCode != "291" && typeCode != "292" {
		return nil, ErrRegistrationEditBedType
	}
	if _, err := s.visibleRegistrationEditPatient(ctx, projectID, emgSeq, user); err != nil {
		return nil, err
	}
	where := []string{"p.project_id=?"}
	args := []any{projectID}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "p"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "patients", "p", campusID, narrowing, &where, &args)
	rows, err := s.db.QueryContext(ctx, `SELECT p.emg_seq, p.lg_bed_nam, p.lq_bed_nam,
		p.fss_bed_nam, p.frlg_bed_nam, p.emg_bed
		FROM patients p WHERE `+strings.Join(where, " AND "), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	beds := make(map[string]model.RegistrationEditBed)
	for rows.Next() {
		var rowEmgSeq int64
		var observation, rescue, resuscitation, feverObservation, emergency string
		if err := rows.Scan(&rowEmgSeq, &observation, &rescue, &resuscitation, &feverObservation, &emergency); err != nil {
			return nil, err
		}
		for _, value := range []struct{ place, number string }{
			{"290", observation}, {"290", feverObservation},
			{"291", rescue}, {"291", emergency}, {"292", resuscitation},
		} {
			number := strings.TrimSpace(value.number)
			if number == "" || (typeCode != "" && value.place != typeCode) {
				continue
			}
			key := value.place + "\x00" + number
			bed := beds[key]
			bed.BedID, bed.BedNum, bed.BedPlace = number, number, value.place
			bed.Selected = bed.Selected || rowEmgSeq == emgSeq
			bed.Occupied = bed.Occupied || rowEmgSeq != emgSeq
			beds[key] = bed
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	result := make([]model.RegistrationEditBed, 0, len(beds))
	for _, bed := range beds {
		result = append(result, bed)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].BedPlace == result[j].BedPlace {
			return result[i].BedNum < result[j].BedNum
		}
		return result[i].BedPlace < result[j].BedPlace
	})
	return result, nil
}

// ListRegistrationEditOutcomes 查询登记编辑去向，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListRegistrationEditOutcomes(ctx context.Context, projectID, emgSeq int64, user model.User) ([]model.RegistrationEditOutcome, error) {
	if _, err := s.visibleRegistrationEditPatient(ctx, projectID, emgSeq, user); err != nil {
		return nil, err
	}
	where := []string{"o.project_id=?", "o.emg_seq=?", "o.status='ACTIVE'"}
	args := []any{projectID, emgSeq}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "o"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+registrationEditOutcomeSelect+
		" FROM registration_outcomes o WHERE "+strings.Join(where, " AND ")+
		" ORDER BY o.outcome_at DESC, o.sql_seq DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.RegistrationEditOutcome, 0)
	for rows.Next() {
		outcome, scanErr := scanRegistrationEditOutcome(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		result = append(result, outcome)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// UpdateRegistrationEditOutcomeTimeAudited 更新登记编辑去向；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateRegistrationEditOutcomeTimeAudited(ctx context.Context, projectID int64, user model.User, input model.RegistrationEditOutcomeInput, event model.RegistrationEditAuditEvent) (model.RegistrationEditOutcome, error) {
	if err := model.ValidateRegistrationEditOutcomeInput(input); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	outcomeAt, err := model.NormalizeRegistrationEditTimestamp(input.SQLDat)
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockedRegistrationEditOutcome(ctx, tx, projectID, input.SQLSeq, user)
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if current.EmgSeq != input.EmgSeq {
		return model.RegistrationEditOutcome{}, ErrRegistrationEditOutcomePatientMismatch
	}
	if current.Version != input.Version {
		return model.RegistrationEditOutcome{}, ErrConflict
	}
	if _, err := lockedRegistrationEditPatient(ctx, tx, projectID, current.EmgSeq, user); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE registration_outcomes
		SET outcome_at=?, version=version+1
		WHERE project_id=? AND sql_seq=? AND status='ACTIVE' AND version=?`,
		outcomeAt, projectID, input.SQLSeq, input.Version)
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if err := requireRegistrationEditRowsAffected(result); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE patients SET sql_dat=?
		WHERE project_id=? AND emg_seq=? AND sql_dat=?`, outcomeAt, projectID, input.EmgSeq, current.SQLDat); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if err := writeRegistrationEditAudit(ctx, tx, user, event, "outcome", input.SQLSeq, input.Version+1); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	return s.getRegistrationEditOutcome(ctx, projectID, input.SQLSeq, user)
}

// DeleteRegistrationEditOutcomeAudited 删除登记编辑去向；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeleteRegistrationEditOutcomeAudited(ctx context.Context, projectID, sqlSeq, version int64, user model.User, event model.RegistrationEditAuditEvent) error {
	if projectID <= 0 || sqlSeq <= 0 || version <= 0 {
		return errors.New("project, sqlSeq and version must be positive")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockedRegistrationEditOutcome(ctx, tx, projectID, sqlSeq, user)
	if err != nil {
		return err
	}
	if current.Version != version {
		return ErrConflict
	}
	if _, err := lockedRegistrationEditPatient(ctx, tx, projectID, current.EmgSeq, user); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE registration_outcomes
		SET status='DELETED', version=version+1
		WHERE project_id=? AND sql_seq=? AND status='ACTIVE' AND version=?`, projectID, sqlSeq, version)
	if err != nil {
		return err
	}
	if err := requireRegistrationEditRowsAffected(result); err != nil {
		return err
	}
	var latest string
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(DATE_FORMAT(MAX(outcome_at), '%Y-%m-%d %H:%i:%s'), '')
		FROM registration_outcomes WHERE project_id=? AND emg_seq=? AND status='ACTIVE'`,
		projectID, current.EmgSeq).Scan(&latest)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE patients SET sql_dat=?
		WHERE project_id=? AND emg_seq=? AND sql_dat=?`, latest, projectID, current.EmgSeq, current.SQLDat); err != nil {
		return err
	}
	if err := writeRegistrationEditAudit(ctx, tx, user, event, "outcome", sqlSeq, version+1); err != nil {
		return err
	}
	return tx.Commit()
}

// visibleRegistrationEditPatient 执行可见登记编辑患者，并保持调用方约定的输入、输出和错误边界。
func (s *Store) visibleRegistrationEditPatient(ctx context.Context, projectID, emgSeq int64, user model.User) (registrationEditPatient, error) {
	patient, err := scanRegistrationEditPatient(s.db.QueryRowContext(ctx,
		"SELECT "+registrationEditPatientSelect+" FROM patients p WHERE p.project_id=? AND p.emg_seq=?",
		projectID, emgSeq))
	if errors.Is(err, sql.ErrNoRows) {
		return registrationEditPatient{}, ErrNotFound
	}
	if err != nil {
		return registrationEditPatient{}, err
	}
	if !authz.CanAccessRow(user, projectID, patient.DepartmentID, patient.OwnerUserID) {
		return registrationEditPatient{}, ErrAccessDenied
	}
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	if err := campusctx.EnsureVisible(ctx, s.db, ErrNotFound, "patients", campusID, narrowing,
		"project_id=? AND emg_seq=?", projectID, emgSeq); err != nil {
		return registrationEditPatient{}, err
	}
	return patient, nil
}

// lockedRegistrationEditPatient 执行登记编辑患者，并保持调用方约定的输入、输出和错误边界。
func lockedRegistrationEditPatient(ctx context.Context, tx *sql.Tx, projectID, emgSeq int64, user model.User) (registrationEditPatient, error) {
	patient, err := scanRegistrationEditPatient(tx.QueryRowContext(ctx,
		"SELECT "+registrationEditPatientSelect+" FROM patients p WHERE p.project_id=? AND p.emg_seq=? AND p.deleted_at IS NULL FOR UPDATE",
		projectID, emgSeq))
	if errors.Is(err, sql.ErrNoRows) {
		return registrationEditPatient{}, ErrNotFound
	}
	if err != nil {
		return registrationEditPatient{}, err
	}
	if !authz.CanAccessRow(user, projectID, patient.DepartmentID, patient.OwnerUserID) {
		return registrationEditPatient{}, ErrAccessDenied
	}
	// 三期防串院区：登记编辑更新、去向时间更新/删除统一经此锁定入口。
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	if err := campusctx.EnsureVisible(ctx, tx, ErrNotFound, "patients", campusID, narrowing,
		"project_id=? AND emg_seq=?", projectID, emgSeq); err != nil {
		return registrationEditPatient{}, err
	}
	return patient, nil
}

// scanRegistrationEditPatient 扫描并转换登记编辑患者，并保持调用方约定的输入、输出和错误边界。
func scanRegistrationEditPatient(scanner registrationEditScanner) (registrationEditPatient, error) {
	var patient registrationEditPatient
	err := scanner.Scan(
		&patient.PatientID, &patient.ProjectID, &patient.EmgSeq, &patient.VisitCard,
		&patient.MedicalRecordNumber, &patient.InpatientNumber, &patient.Name, &patient.SexCode,
		&patient.IdentityNumber, &patient.Phone, &patient.Address, &patient.BirthDate,
		&patient.Age, &patient.AgeUnit, &patient.RegisteredAt, &patient.EmergencyDepartment,
		&patient.TriageDepartment, &patient.PreliminaryDiagnosis, &patient.HISDiagnosis,
		&patient.DestinationCode, &patient.ArrivalCode, &patient.GreenChannel, &patient.OutcomeAt,
		&patient.RescueBed, &patient.ResuscitationBed, &patient.ObservationBed,
		&patient.FeverObservationBed, &patient.EmergencyBed, &patient.DoctorName,
		&patient.Classification, &patient.DepartmentID, &patient.OwnerUserID,
	)
	return patient, err
}

// ensureLockedRegistrationEditDetail 确保登记编辑详情，并保持调用方约定的输入、输出和错误边界。
func ensureLockedRegistrationEditDetail(ctx context.Context, tx *sql.Tx, patient registrationEditPatient) (int64, error) {
	var version int64
	err := tx.QueryRowContext(ctx, `SELECT version FROM registration_edit_details
		WHERE project_id=? AND emg_seq=? FOR UPDATE`, patient.ProjectID, patient.EmgSeq).Scan(&version)
	if err == nil {
		return version, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO registration_edit_details(
		project_id, emg_seq, fields, department_id, owner_user_id, version
	) VALUES(?,?,?,?,?,1)`, patient.ProjectID, patient.EmgSeq, []byte(`{}`), patient.DepartmentID, patient.OwnerUserID)
	if err != nil {
		return 0, err
	}
	return 1, nil
}

// mergeRegistrationEditPatientFields 合并登记编辑患者字段，并保持调用方约定的输入、输出和错误边界。
func mergeRegistrationEditPatientFields(fields map[string]any, patient registrationEditPatient) {
	values := map[string]string{
		"vstCad": patient.VisitCard, "binganhao": patient.MedicalRecordNumber,
		"sqlInpatientNum": patient.InpatientNumber, "cstNam": patient.Name,
		"cstSexCod": patient.SexCode, "idNbr": patient.IdentityNumber,
		"pheNbr": patient.Phone, "cstAdr": patient.Address, "bthDat": patient.BirthDate,
		"cstAge": patient.Age, "cstAgeCod": patient.AgeUnit, "emgDat": patient.RegisteredAt,
		"emgDepCod": patient.EmergencyDepartment, "emgFkCod": patient.TriageDepartment,
		"preDgnCod": patient.PreliminaryDiagnosis, "hisYsZd": patient.HISDiagnosis,
		"cstDspCod": patient.DestinationCode, "arvChlCod": patient.ArrivalCode,
		"grnChl": patient.GreenChannel, "sqlDat": patient.OutcomeAt,
		"lqBed": patient.RescueBed, "fssBed": patient.ResuscitationBed,
		"bedLgs": patient.ObservationBed, "frlgBed": patient.FeverObservationBed,
		"emgBed": patient.EmergencyBed, "doctorName": patient.DoctorName,
		"chkLvlCod": patient.Classification,
	}
	for key, value := range values {
		fields[key] = value
	}
}

// registrationEditString 执行登记编辑，并保持调用方约定的输入、输出和错误边界。
func registrationEditString(fields map[string]any, key, fallback string) string {
	value, ok := fields[key]
	if !ok {
		return fallback
	}
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	default:
		return fallback
	}
}

// registrationEditDictionaryKey 生成登记编辑字典，并保持调用方约定的输入、输出和错误边界。
func registrationEditDictionaryKey(typeCode string) string {
	upper := strings.ToUpper(strings.TrimSpace(typeCode))
	aliases := map[string]string{
		"QXCD": "qxcd", "SEN_RCT_COD": "qxcd",
		"SENRCTCOD": "qxcd",
		"YSZT":      "yszt", "SEN_STU_COD": "yszt",
		"SENSTUCOD": "yszt",
		"BRQX":      "brqx", "CST_DSP_COD": "brqx",
		"CSTDSPCOD": "brqx",
		"FZBRQX":    "fzbrqx", "FENKE": "fenke", "EMG_FK_COD": "fenke",
		"EMGFKCOD": "fenke",
		"GMYW":     "gmyw", "NXYJS": "nxyjs", "YCX": "ycx", "JWS": "jws",
		"KSFZ": "ksfz", "PSRY": "psry", "CMP_PSN_COD": "psry",
		"DYFS": "dyfs", "ARV_CHL_COD": "dyfs",
		"ARVCHLCOD": "dyfs",
		"NRS_TTBW":  "nrs_ttbw", "NRS_TTXZ": "nrs_ttxz", "NRS_TTSJ": "nrs_ttsj",
		"NRS_TTKZ": "nrs_ttkz", "GCS_ZYFY": "gcs_zyfy", "NRS_YYFY": "nrs_yyfy",
		"NRS_ZTYD": "nrs_ztyd", "CRAMS_XHJB": "crams_xhjb", "CRAMS_HXJB": "crams_hxjb",
		"CRAMS_XFBJB": "crams_xfbjb", "CRAMS_YDJB": "crams_ydjb", "CRAMS_YYJB": "crams_yyjb",
	}
	if key := aliases[upper]; key != "" {
		return key
	}
	var builder strings.Builder
	for _, character := range strings.ToLower(strings.TrimSpace(typeCode)) {
		if character >= 'a' && character <= 'z' || character >= '0' && character <= '9' {
			builder.WriteRune(character)
		} else if builder.Len() > 0 && !strings.HasSuffix(builder.String(), "_") {
			builder.WriteByte('_')
		}
	}
	return strings.Trim(builder.String(), "_")
}

// validRegistrationEditTypeCode 生成登记编辑编码，并保持调用方约定的输入、输出和错误边界。
func validRegistrationEditTypeCode(value string) bool {
	for _, character := range value {
		if character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || strings.ContainsRune("_.:-", character) {
			continue
		}
		return false
	}
	return true
}

// scanRegistrationEditOutcome 扫描并转换登记编辑去向，并保持调用方约定的输入、输出和错误边界。
func scanRegistrationEditOutcome(scanner registrationEditScanner) (model.RegistrationEditOutcome, error) {
	var outcome model.RegistrationEditOutcome
	var fields []byte
	if err := scanner.Scan(
		&outcome.SQLSeq, &outcome.ProjectID, &outcome.EmgSeq, &outcome.SQLDat,
		&outcome.SQLStaCod, &outcome.SQLDepCod, &outcome.SQLBed, &outcome.SQLInpatientNum,
		&outcome.SQLDes, &outcome.SQLNurNam, &outcome.SQLRemark, &outcome.Remark,
		&fields, &outcome.DepartmentID, &outcome.OwnerUserID, &outcome.Version,
		&outcome.CreatedAt, &outcome.UpdatedAt,
	); err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if err := json.Unmarshal(fields, &outcome.Fields); err != nil {
		return model.RegistrationEditOutcome{}, fmt.Errorf("decode registration outcome fields: %w", err)
	}
	if outcome.Fields == nil {
		outcome.Fields = map[string]any{}
	}
	return outcome, nil
}

// lockedRegistrationEditOutcome 执行登记编辑去向，并保持调用方约定的输入、输出和错误边界。
func lockedRegistrationEditOutcome(ctx context.Context, tx *sql.Tx, projectID, sqlSeq int64, user model.User) (model.RegistrationEditOutcome, error) {
	outcome, err := scanRegistrationEditOutcome(tx.QueryRowContext(ctx,
		"SELECT "+registrationEditOutcomeSelect+" FROM registration_outcomes o WHERE o.project_id=? AND o.sql_seq=? AND o.status='ACTIVE' FOR UPDATE",
		projectID, sqlSeq))
	if errors.Is(err, sql.ErrNoRows) {
		return model.RegistrationEditOutcome{}, ErrNotFound
	}
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if !authz.CanAccessRow(user, projectID, outcome.DepartmentID, outcome.OwnerUserID) {
		return model.RegistrationEditOutcome{}, ErrAccessDenied
	}
	return outcome, nil
}

// getRegistrationEditOutcome 读取登记编辑去向，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getRegistrationEditOutcome(ctx context.Context, projectID, sqlSeq int64, user model.User) (model.RegistrationEditOutcome, error) {
	outcome, err := scanRegistrationEditOutcome(s.db.QueryRowContext(ctx,
		"SELECT "+registrationEditOutcomeSelect+" FROM registration_outcomes o WHERE o.project_id=? AND o.sql_seq=? AND o.status='ACTIVE'",
		projectID, sqlSeq))
	if errors.Is(err, sql.ErrNoRows) {
		return model.RegistrationEditOutcome{}, ErrNotFound
	}
	if err != nil {
		return model.RegistrationEditOutcome{}, err
	}
	if !authz.CanAccessRow(user, projectID, outcome.DepartmentID, outcome.OwnerUserID) {
		return model.RegistrationEditOutcome{}, ErrAccessDenied
	}
	return outcome, nil
}

// requireRegistrationEditRowsAffected 校验并取得登记编辑，并保持调用方约定的输入、输出和错误边界。
func requireRegistrationEditRowsAffected(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrConflict
	}
	return nil
}

// writeRegistrationEditAudit 写入登记编辑审计，并保持调用方约定的输入、输出和错误边界。
func writeRegistrationEditAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.RegistrationEditAuditEvent, resource string, resourceID, version int64) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return errors.New("registration edit audit metadata is required")
	}
	detail, err := json.Marshal(map[string]any{
		"message": event.Detail, "resource": resource, "resourceId": resourceID, "version": version,
	})
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(
		user_id, username, module, action, method, path, ip, detail
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}
