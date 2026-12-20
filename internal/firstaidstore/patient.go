package firstaidstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/firstaid"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
)

var ErrFirstAidPatientIdentityConflict = firstaid.ErrPatientIdentityConflict
var ErrFirstAidInvalidTransition = firstaid.ErrInvalidTransition

const firstAidPatientRecordSelect = `
SELECT
  p.patient_id, p.project_id, COALESCE(p.mpi_patient_id, ''), p.medical_record_no,
  p.patient_name, p.gender, COALESCE(DATE_FORMAT(p.birth_date, '%Y-%m-%d'), ''),
  p.identity_number, p.phone, p.address, p.version,
  DATE_FORMAT(p.create_time, '%Y-%m-%dT%H:%i:%s'),
  DATE_FORMAT(p.update_time, '%Y-%m-%dT%H:%i:%s'),
  e.encounter_id, e.project_id, e.patient_id, e.center_type,
  COALESCE(e.legacy_emg_seq, ''), e.visit_no,
  DATE_FORMAT(e.arrived_at, '%Y-%m-%dT%H:%i:%s'), e.diagnosis,
  e.status, e.remark, e.department_id, e.owner_user_id, e.version,
  DATE_FORMAT(e.create_time, '%Y-%m-%dT%H:%i:%s'),
  DATE_FORMAT(e.update_time, '%Y-%m-%dT%H:%i:%s')
FROM first_aid_patients p
JOIN first_aid_encounters e
  ON e.project_id=p.project_id AND e.patient_id=p.patient_id`

type firstAidPatientRecordScanner interface {
	Scan(dest ...any) error
}

func (s *Store) ListFirstAidPatients(
	ctx context.Context,
	projectID int64,
	user model.User,
	query firstaid.FirstAidPatientQuery,
) (firstaid.FirstAidPatientPage, error) {
	where := []string{"p.project_id=?", "p.deleted_at IS NULL", "e.deleted_at IS NULL"}
	args := []any{projectID}
	appendFirstAidPatientScope(&where, &args, user, projectID, "e")
	// 三期：以就诊（encounter）院区收窄，患者主档院区为首诊归属不参与过滤，
	// 跨院区复诊在本院区可见、本院区就诊不被他院主档挡住。
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "first_aid_encounters", "e", campusID, narrowing, &where, &args)
	if query.CenterType != "" {
		where = append(where, "e.center_type=?")
		args = append(args, query.CenterType)
	}
	if query.Keyword != "" {
		value := "%" + query.Keyword + "%"
		where = append(where, `(p.patient_name LIKE ? OR p.medical_record_no LIKE ? OR
			COALESCE(p.mpi_patient_id, '') LIKE ? OR e.visit_no LIKE ? OR e.diagnosis LIKE ?)`)
		args = append(args, value, value, value, value, value)
	}
	if query.Status != "" {
		where = append(where, "e.status=?")
		args = append(args, query.Status)
	}
	if query.StartTime != "" {
		where = append(where, "e.arrived_at>=?")
		args = append(args, query.StartTime)
	}
	if query.EndTime != "" {
		where = append(where, "e.arrived_at<=?")
		args = append(args, query.EndTime)
	}

	whereSQL := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM first_aid_patients p
		JOIN first_aid_encounters e ON e.project_id=p.project_id AND e.patient_id=p.patient_id
		WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return firstaid.FirstAidPatientPage{}, err
	}

	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, firstAidPatientRecordSelect+` WHERE `+whereSQL+`
		ORDER BY e.arrived_at DESC, e.encounter_id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return firstaid.FirstAidPatientPage{}, err
	}
	defer rows.Close()
	records := make([]firstaid.FirstAidPatientRecord, 0)
	for rows.Next() {
		record, scanErr := scanFirstAidPatientRecord(rows)
		if scanErr != nil {
			return firstaid.FirstAidPatientPage{}, scanErr
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return firstaid.FirstAidPatientPage{}, err
	}
	return firstaid.FirstAidPatientPage{
		Rows: records, Total: total, PageNum: query.PageNum, PageSize: query.PageSize,
	}, nil
}

func (s *Store) GetFirstAidPatient(
	ctx context.Context,
	projectID int64,
	user model.User,
	patientID int64,
	centerType string,
) (firstaid.FirstAidPatientDetail, error) {
	where := []string{"p.project_id=?", "p.patient_id=?", "p.deleted_at IS NULL", "e.deleted_at IS NULL"}
	args := []any{projectID, patientID}
	appendFirstAidPatientScope(&where, &args, user, projectID, "e")
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "first_aid_encounters", "e", campusID, narrowing, &where, &args)
	if centerType != "" {
		where = append(where, "e.center_type=?")
		args = append(args, centerType)
	}
	rows, err := s.db.QueryContext(ctx, firstAidPatientRecordSelect+` WHERE `+strings.Join(where, " AND ")+`
		ORDER BY e.arrived_at DESC, e.encounter_id DESC`, args...)
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	defer rows.Close()
	detail := firstaid.FirstAidPatientDetail{Encounters: make([]firstaid.FirstAidEncounter, 0), Events: make([]firstaid.FirstAidEncounterEvent, 0)}
	encounterIDs := make([]int64, 0)
	for rows.Next() {
		record, scanErr := scanFirstAidPatientRecord(rows)
		if scanErr != nil {
			return firstaid.FirstAidPatientDetail{}, scanErr
		}
		if detail.Patient.ID == 0 {
			detail.Patient = record.Patient
		}
		detail.Encounters = append(detail.Encounters, record.Encounter)
		encounterIDs = append(encounterIDs, record.Encounter.ID)
	}
	if err := rows.Err(); err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	if detail.Patient.ID == 0 {
		return firstaid.FirstAidPatientDetail{}, ErrNotFound
	}
	events, err := s.listFirstAidEncounterEvents(ctx, projectID, encounterIDs)
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	detail.Events = events
	return detail, nil
}

func (s *Store) CreateFirstAidPatient(
	ctx context.Context,
	projectID int64,
	user model.User,
	input firstaid.FirstAidPatientCreateInput,
) (firstaid.FirstAidPatientDetail, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	defer tx.Rollback()
	departmentID, err := projectDepartmentID(ctx, tx, projectID, user.DeptID)
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	if !authz.CanAccessRow(user, projectID, departmentID, user.ID) {
		return firstaid.FirstAidPatientDetail{}, ErrAccessDenied
	}
	patientResult, err := tx.ExecContext(ctx, `INSERT INTO first_aid_patients(
		project_id, mpi_patient_id, medical_record_no, patient_name, gender, birth_date,
		identity_number, phone, address, created_by, updated_by
	) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		projectID, storehelper.NullableString(input.MPIPatientID), input.MedicalRecordNo, input.PatientName,
		input.Gender, storehelper.NullableString(input.BirthDate), input.IdentityNumber, input.Phone,
		input.Address, user.ID, user.ID,
	)
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, firstAidPatientWriteError(err)
	}
	patientID, err := patientResult.LastInsertId()
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	if err := campusctx.Stamp(ctx, tx, "first_aid_patients",
		"patient_id=? AND project_id=?", patientID, projectID); err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	encounterID, err := insertFirstAidEncounter(ctx, tx, projectID, patientID, departmentID, user.ID, firstaid.FirstAidEncounterCreateInput{
		CenterType: input.CenterType, LegacyEmgSeq: input.LegacyEmgSeq, VisitNo: input.VisitNo,
		ArrivedAt: input.ArrivedAt, Diagnosis: input.Diagnosis, Remark: input.Remark,
	})
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	if err := insertFirstAidEncounterEvent(ctx, tx, encounterID, "CREATED", "", firstaid.FirstAidEncounterRegistered, "", user); err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	if err := tx.Commit(); err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	return s.GetFirstAidPatient(ctx, projectID, user, patientID, input.CenterType)
}

func (s *Store) UpdateFirstAidPatient(
	ctx context.Context,
	projectID int64,
	user model.User,
	patientID int64,
	input firstaid.FirstAidPatientUpdateInput,
) (firstaid.FirstAidPatientDetail, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	defer tx.Rollback()
	encounter, err := lockedFirstAidEncounter(ctx, tx, projectID, input.EncounterID, user)
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	if encounter.PatientID != patientID {
		return firstaid.FirstAidPatientDetail{}, ErrNotFound
	}
	if !authz.CanAccessRow(user, projectID, encounter.DepartmentID, encounter.OwnerUserID) {
		return firstaid.FirstAidPatientDetail{}, ErrAccessDenied
	}
	patientResult, err := tx.ExecContext(ctx, `UPDATE first_aid_patients SET
		mpi_patient_id=?, medical_record_no=?, patient_name=?, gender=?, birth_date=?,
		identity_number=?, phone=?, address=?, version=version+1, updated_by=?
		WHERE project_id=? AND patient_id=? AND version=? AND deleted_at IS NULL`,
		storehelper.NullableString(input.MPIPatientID), input.MedicalRecordNo, input.PatientName, input.Gender,
		storehelper.NullableString(input.BirthDate), input.IdentityNumber, input.Phone, input.Address,
		user.ID, projectID, patientID, input.PatientVersion,
	)
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, firstAidPatientWriteError(err)
	}
	if err := requireFirstAidRowsAffected(patientResult); err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	encounterResult, err := tx.ExecContext(ctx, `UPDATE first_aid_encounters SET
		visit_no=?, arrived_at=?, diagnosis=?, remark=?, version=version+1, updated_by=?
		WHERE project_id=? AND encounter_id=? AND version=? AND deleted_at IS NULL`,
		input.VisitNo, input.ArrivedAt, input.Diagnosis, input.Remark, user.ID,
		projectID, input.EncounterID, input.EncounterVersion,
	)
	if err != nil {
		return firstaid.FirstAidPatientDetail{}, firstAidPatientWriteError(err)
	}
	if err := requireFirstAidRowsAffected(encounterResult); err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	if err := insertFirstAidEncounterEvent(ctx, tx, input.EncounterID, "UPDATED", encounter.Status, encounter.Status, "", user); err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	if err := tx.Commit(); err != nil {
		return firstaid.FirstAidPatientDetail{}, err
	}
	return s.GetFirstAidPatient(ctx, projectID, user, patientID, encounter.CenterType)
}

func (s *Store) ListFirstAidPatientEncounters(
	ctx context.Context,
	projectID int64,
	user model.User,
	patientID int64,
	centerType string,
) ([]firstaid.FirstAidEncounter, error) {
	detail, err := s.GetFirstAidPatient(ctx, projectID, user, patientID, centerType)
	if err != nil {
		return nil, err
	}
	return detail.Encounters, nil
}

func (s *Store) CreateFirstAidPatientEncounter(
	ctx context.Context,
	projectID int64,
	user model.User,
	patientID int64,
	input firstaid.FirstAidEncounterCreateInput,
) (firstaid.FirstAidEncounter, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	defer tx.Rollback()
	where := []string{"p.project_id=?", "p.patient_id=?", "p.deleted_at IS NULL", "e.deleted_at IS NULL"}
	args := []any{projectID, patientID}
	appendFirstAidPatientScope(&where, &args, user, projectID, "e")
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM first_aid_patients p
		JOIN first_aid_encounters e ON e.project_id=p.project_id AND e.patient_id=p.patient_id
		WHERE `+strings.Join(where, " AND ")+` LIMIT 1 FOR UPDATE`, args...).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return firstaid.FirstAidEncounter{}, ErrNotFound
	} else if err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	departmentID, err := projectDepartmentID(ctx, tx, projectID, user.DeptID)
	if err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	if !authz.CanAccessRow(user, projectID, departmentID, user.ID) {
		return firstaid.FirstAidEncounter{}, ErrAccessDenied
	}
	encounterID, err := insertFirstAidEncounter(ctx, tx, projectID, patientID, departmentID, user.ID, input)
	if err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	if err := insertFirstAidEncounterEvent(ctx, tx, encounterID, "CREATED", "", firstaid.FirstAidEncounterRegistered, "", user); err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	if err := tx.Commit(); err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	detail, err := s.GetFirstAidPatient(ctx, projectID, user, patientID, input.CenterType)
	if err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	for _, encounter := range detail.Encounters {
		if encounter.ID == encounterID {
			return encounter, nil
		}
	}
	return firstaid.FirstAidEncounter{}, ErrNotFound
}

func (s *Store) TransitionFirstAidEncounter(
	ctx context.Context,
	projectID int64,
	user model.User,
	encounterID int64,
	input firstaid.FirstAidEncounterTransitionInput,
) (firstaid.FirstAidEncounter, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	defer tx.Rollback()
	encounter, err := lockedFirstAidEncounter(ctx, tx, projectID, encounterID, user)
	if err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	if !authz.CanAccessRow(user, projectID, encounter.DepartmentID, encounter.OwnerUserID) {
		return firstaid.FirstAidEncounter{}, ErrAccessDenied
	}
	if encounter.Version != input.Version {
		return firstaid.FirstAidEncounter{}, ErrConflict
	}
	if err := firstaid.ValidateFirstAidEncounterTransition(encounter.Status, &input); err != nil {
		return firstaid.FirstAidEncounter{}, fmt.Errorf("%w: %v", ErrFirstAidInvalidTransition, err)
	}
	result, err := tx.ExecContext(ctx, `UPDATE first_aid_encounters
		SET status=?, version=version+1, updated_by=?
		WHERE project_id=? AND encounter_id=? AND version=? AND deleted_at IS NULL`,
		input.TargetStatus, user.ID, projectID, encounterID, input.Version)
	if err != nil {
		return firstaid.FirstAidEncounter{}, firstAidPatientWriteError(err)
	}
	if err := requireFirstAidRowsAffected(result); err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	if err := insertFirstAidEncounterEvent(ctx, tx, encounterID, "STATUS_CHANGED", encounter.Status, input.TargetStatus, input.Note, user); err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	if err := tx.Commit(); err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	detail, err := s.GetFirstAidPatient(ctx, projectID, user, encounter.PatientID, encounter.CenterType)
	if err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	for _, updated := range detail.Encounters {
		if updated.ID == encounterID {
			return updated, nil
		}
	}
	return firstaid.FirstAidEncounter{}, ErrNotFound
}

func insertFirstAidEncounter(
	ctx context.Context,
	tx *sql.Tx,
	projectID, patientID, departmentID, ownerUserID int64,
	input firstaid.FirstAidEncounterCreateInput,
) (int64, error) {
	result, err := tx.ExecContext(ctx, `INSERT INTO first_aid_encounters(
		project_id, patient_id, center_type, legacy_emg_seq, visit_no, arrived_at,
		diagnosis, status, remark, department_id, owner_user_id, created_by, updated_by
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		projectID, patientID, input.CenterType, storehelper.NullableString(input.LegacyEmgSeq), input.VisitNo,
		input.ArrivedAt, input.Diagnosis, firstaid.FirstAidEncounterRegistered, input.Remark,
		departmentID, ownerUserID, ownerUserID, ownerUserID,
	)
	if err != nil {
		return 0, firstAidPatientWriteError(err)
	}
	encounterID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := campusctx.Stamp(ctx, tx, "first_aid_encounters",
		"encounter_id=? AND project_id=?", encounterID, projectID); err != nil {
		return 0, err
	}
	return encounterID, nil
}

func lockedFirstAidEncounter(ctx context.Context, tx *sql.Tx, projectID, encounterID int64, user model.User) (firstaid.FirstAidEncounter, error) {
	var encounter firstaid.FirstAidEncounter
	err := tx.QueryRowContext(ctx, `SELECT encounter_id, project_id, patient_id, center_type,
		COALESCE(legacy_emg_seq, ''), visit_no, DATE_FORMAT(arrived_at, '%Y-%m-%dT%H:%i:%s'),
		diagnosis, status, remark, department_id, owner_user_id, version,
		DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'), DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
		FROM first_aid_encounters
		WHERE project_id=? AND encounter_id=? AND deleted_at IS NULL FOR UPDATE`, projectID, encounterID).Scan(
		&encounter.ID, &encounter.ProjectID, &encounter.PatientID, &encounter.CenterType,
		&encounter.LegacyEmgSeq, &encounter.VisitNo, &encounter.ArrivedAt, &encounter.Diagnosis,
		&encounter.Status, &encounter.Remark, &encounter.DepartmentID, &encounter.OwnerUserID,
		&encounter.Version, &encounter.CreatedAt, &encounter.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return firstaid.FirstAidEncounter{}, ErrNotFound
	}
	if err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	// 三期防串院区：患者/就诊更新与状态流转统一经此锁定入口。
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	if err := campusctx.EnsureVisible(ctx, tx, ErrNotFound, "first_aid_encounters", campusID, narrowing,
		"project_id=? AND encounter_id=?", projectID, encounterID); err != nil {
		return firstaid.FirstAidEncounter{}, err
	}
	return encounter, nil
}

func insertFirstAidEncounterEvent(
	ctx context.Context,
	tx *sql.Tx,
	encounterID int64,
	eventType, fromStatus, toStatus, note string,
	user model.User,
) error {
	actorName := strings.TrimSpace(user.RealName)
	if actorName == "" {
		actorName = user.Username
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO first_aid_encounter_events(
		encounter_id, event_type, from_status, to_status, note, actor_id, actor_name
	) VALUES(?,?,?,?,?,?,?)`, encounterID, eventType, fromStatus, toStatus, note, user.ID, actorName)
	return err
}

func (s *Store) ListFirstAidEncounterEvents(
	ctx context.Context,
	projectID int64,
	user model.User,
	encounterID int64,
) ([]firstaid.FirstAidEncounterEvent, error) {
	where := []string{"e.project_id=?", "e.encounter_id=?", "e.deleted_at IS NULL", "p.deleted_at IS NULL"}
	args := []any{projectID, encounterID}
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "first_aid_encounters", "e", campusID, narrowing, &where, &args)
	var departmentID, ownerUserID int64
	err := s.db.QueryRowContext(ctx, `SELECT e.department_id, e.owner_user_id
		FROM first_aid_encounters e
		JOIN first_aid_patients p ON p.project_id=e.project_id AND p.patient_id=e.patient_id
		WHERE `+strings.Join(where, " AND "), args...).Scan(&departmentID, &ownerUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !authz.CanAccessRow(user, projectID, departmentID, ownerUserID) {
		return nil, ErrAccessDenied
	}
	return s.listFirstAidEncounterEvents(ctx, projectID, []int64{encounterID})
}

func (s *Store) listFirstAidEncounterEvents(ctx context.Context, projectID int64, encounterIDs []int64) ([]firstaid.FirstAidEncounterEvent, error) {
	if len(encounterIDs) == 0 {
		return []firstaid.FirstAidEncounterEvent{}, nil
	}
	placeholders := make([]string, len(encounterIDs))
	args := make([]any, 0, len(encounterIDs)+1)
	args = append(args, projectID)
	for index, encounterID := range encounterIDs {
		placeholders[index] = "?"
		args = append(args, encounterID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT event.event_id, event.encounter_id, event.event_type,
		event.from_status, event.to_status, event.note, event.actor_id, event.actor_name,
		DATE_FORMAT(event.occurred_at, '%Y-%m-%dT%H:%i:%s'),
		DATE_FORMAT(event.create_time, '%Y-%m-%dT%H:%i:%s')
		FROM first_aid_encounter_events event
		JOIN first_aid_encounters encounter ON encounter.encounter_id=event.encounter_id
		WHERE encounter.project_id=? AND event.encounter_id IN (`+strings.Join(placeholders, ",")+`)
		ORDER BY event.occurred_at DESC, event.event_id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]firstaid.FirstAidEncounterEvent, 0)
	for rows.Next() {
		var event firstaid.FirstAidEncounterEvent
		if err := rows.Scan(
			&event.ID, &event.EncounterID, &event.EventType, &event.FromStatus, &event.ToStatus,
			&event.Note, &event.ActorID, &event.ActorName, &event.OccurredAt, &event.CreatedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func scanFirstAidPatientRecord(scanner firstAidPatientRecordScanner) (firstaid.FirstAidPatientRecord, error) {
	var record firstaid.FirstAidPatientRecord
	err := scanner.Scan(
		&record.Patient.ID, &record.Patient.ProjectID, &record.Patient.MPIPatientID,
		&record.Patient.MedicalRecordNo, &record.Patient.Name, &record.Patient.Gender,
		&record.Patient.BirthDate, &record.Patient.IdentityNumber, &record.Patient.Phone,
		&record.Patient.Address, &record.Patient.Version, &record.Patient.CreatedAt,
		&record.Patient.UpdatedAt,
		&record.Encounter.ID, &record.Encounter.ProjectID, &record.Encounter.PatientID,
		&record.Encounter.CenterType, &record.Encounter.LegacyEmgSeq, &record.Encounter.VisitNo,
		&record.Encounter.ArrivedAt, &record.Encounter.Diagnosis, &record.Encounter.Status,
		&record.Encounter.Remark, &record.Encounter.DepartmentID, &record.Encounter.OwnerUserID,
		&record.Encounter.Version, &record.Encounter.CreatedAt, &record.Encounter.UpdatedAt,
	)
	return record, err
}

func appendFirstAidPatientScope(where *[]string, args *[]any, user model.User, projectID int64, alias string) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return
	}
	clauses := make([]string, 0)
	for _, grant := range user.ProjectDataScopes[projectID] {
		switch grant.Scope {
		case "ALL":
			return
		case "SELF":
			clauses = append(clauses, alias+".owner_user_id=?")
			*args = append(*args, user.ID)
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			if len(grant.DepartmentIDs) == 0 {
				continue
			}
			placeholders := make([]string, len(grant.DepartmentIDs))
			for index, departmentID := range grant.DepartmentIDs {
				placeholders[index] = "?"
				*args = append(*args, departmentID)
			}
			clauses = append(clauses, alias+".department_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		*where = append(*where, "1=0")
		return
	}
	*where = append(*where, "("+strings.Join(clauses, " OR ")+")")
}

func firstAidPatientWriteError(err error) error {
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
		return ErrFirstAidPatientIdentityConflict
	}
	return err
}

func requireFirstAidRowsAffected(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrConflict
	}
	return nil
}
