// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：room_observation.go
// 功能说明：负责抢救留观相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package roomstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

var (
	ErrRoomObservationBedExists       = errors.New("room observation bed already exists")
	ErrRoomObservationBedOccupied     = errors.New("room observation bed is occupied")
	ErrRoomObservationBedTypeMismatch = errors.New("room observation beds have different types")
	ErrRoomObservationPatientMismatch = errors.New("room observation bed patient changed")
)

type roomObservationBedRecord struct {
	BedID      int64
	ProjectID  int64
	BedNum     string
	BedPlace   string
	BedType    string
	OrderNum   int
	EmgSeq     sql.NullInt64
	AssignedAt sql.NullString
	Version    int64
}

// CreateRoomObservationBedAudited 创建抢救留观床位；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreateRoomObservationBedAudited(ctx context.Context, projectID int64, user model.User, input model.RoomObservationBedInput, event model.RoomObservationAuditEvent) (model.RoomObservationBed, error) {
	if projectID <= 0 {
		return model.RoomObservationBed{}, errors.New("project is required")
	}
	input.Normalize()
	if err := model.ValidateRoomObservationBedInput(input, false); err != nil {
		return model.RoomObservationBed{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return model.RoomObservationBed{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var bedID, version int64
	var status string
	err = tx.QueryRowContext(ctx, `SELECT bed_id, status, version FROM room_observation_beds
		WHERE project_id=? AND bed_type=? AND bed_num=? FOR UPDATE`, projectID, input.Type, input.BedNum).
		Scan(&bedID, &status, &version)
	switch {
	case err == nil && status == "ACTIVE":
		return model.RoomObservationBed{}, ErrRoomObservationBedExists
	case err == nil:
		result, updateErr := tx.ExecContext(ctx, `UPDATE room_observation_beds
			SET bed_place=?, order_num=?, emg_seq=NULL, assigned_at=NULL, status='ACTIVE', version=version+1
			WHERE bed_id=? AND project_id=? AND status='DELETED' AND version=?`,
			input.BedPlace, input.OrderNum, bedID, projectID, version)
		if updateErr != nil {
			return model.RoomObservationBed{}, updateErr
		}
		if err := requireRoomObservationRow(result); err != nil {
			return model.RoomObservationBed{}, err
		}
		version++
	case errors.Is(err, sql.ErrNoRows):
		result, insertErr := tx.ExecContext(ctx, `INSERT INTO room_observation_beds(
			project_id, bed_num, bed_place, bed_type, order_num, status, version
		) VALUES(?,?,?,?,?,'ACTIVE',1)`, projectID, input.BedNum, input.BedPlace, input.Type, input.OrderNum)
		if storehelper.IsDuplicateKey(insertErr) {
			return model.RoomObservationBed{}, ErrRoomObservationBedExists
		}
		if insertErr != nil {
			return model.RoomObservationBed{}, insertErr
		}
		bedID, err = result.LastInsertId()
		if err != nil {
			return model.RoomObservationBed{}, err
		}
		version = 1
	default:
		return model.RoomObservationBed{}, err
	}

	if err := writeRoomObservationAudit(ctx, tx, user, event, map[string]any{
		"bedId": bedID, "bedNum": input.BedNum, "bedType": input.Type, "version": version,
	}); err != nil {
		return model.RoomObservationBed{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.RoomObservationBed{}, err
	}
	return roomObservationBedFromInput(projectID, bedID, version, input), nil
}

// UpdateRoomObservationBedAudited 更新抢救留观床位；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateRoomObservationBedAudited(ctx context.Context, projectID, bedID int64, user model.User, input model.RoomObservationBedInput, event model.RoomObservationAuditEvent) (model.RoomObservationBed, error) {
	if projectID <= 0 || bedID <= 0 {
		return model.RoomObservationBed{}, errors.New("project and bed are required")
	}
	input.Normalize()
	if err := model.ValidateRoomObservationBedInput(input, true); err != nil {
		return model.RoomObservationBed{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return model.RoomObservationBed{}, err
	}
	defer func() { _ = tx.Rollback() }()

	beds, err := lockedRoomObservationBeds(ctx, tx, projectID, bedID)
	if err != nil {
		return model.RoomObservationBed{}, err
	}
	current := beds[bedID]
	if current.Version != input.Version {
		return model.RoomObservationBed{}, ErrConflict
	}
	if current.EmgSeq.Valid && (current.BedNum != input.BedNum || current.BedType != input.Type) {
		return model.RoomObservationBed{}, ErrRoomObservationBedOccupied
	}
	result, err := tx.ExecContext(ctx, `UPDATE room_observation_beds
		SET bed_num=?, bed_place=?, bed_type=?, order_num=?, version=version+1
		WHERE bed_id=? AND project_id=? AND status='ACTIVE' AND version=?`,
		input.BedNum, input.BedPlace, input.Type, input.OrderNum, bedID, projectID, input.Version)
	if storehelper.IsDuplicateKey(err) {
		return model.RoomObservationBed{}, ErrRoomObservationBedExists
	}
	if err != nil {
		return model.RoomObservationBed{}, err
	}
	if err := requireRoomObservationRow(result); err != nil {
		return model.RoomObservationBed{}, err
	}
	nextVersion := input.Version + 1
	if err := writeRoomObservationAudit(ctx, tx, user, event, map[string]any{
		"bedId": bedID, "bedNum": input.BedNum, "bedType": input.Type, "version": nextVersion,
	}); err != nil {
		return model.RoomObservationBed{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.RoomObservationBed{}, err
	}
	bed := roomObservationBedFromInput(projectID, bedID, nextVersion, input)
	if current.EmgSeq.Valid {
		patients, patientErr := s.roomObservationPatientsBySequence(ctx, projectID, user, []int64{current.EmgSeq.Int64})
		if patientErr != nil {
			return model.RoomObservationBed{}, patientErr
		}
		if patient, ok := patients[current.EmgSeq.Int64]; ok {
			bed.Patient = &patient
			bed.PatientVersion = patient.Version
			bed.AssignedAt = current.AssignedAt.String
		}
	}
	return bed, nil
}

// DeleteRoomObservationBedAudited 删除抢救留观床位；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeleteRoomObservationBedAudited(ctx context.Context, projectID, bedID, version int64, user model.User, event model.RoomObservationAuditEvent) error {
	if projectID <= 0 || bedID <= 0 || version <= 0 {
		return errors.New("project, bed and version are required")
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	beds, err := lockedRoomObservationBeds(ctx, tx, projectID, bedID)
	if err != nil {
		return err
	}
	bed := beds[bedID]
	if bed.Version != version {
		return ErrConflict
	}
	if bed.EmgSeq.Valid {
		return ErrRoomObservationBedOccupied
	}
	result, err := tx.ExecContext(ctx, `UPDATE room_observation_beds
		SET status='DELETED', version=version+1
		WHERE bed_id=? AND project_id=? AND status='ACTIVE' AND version=?`, bedID, projectID, version)
	if err != nil {
		return err
	}
	if err := requireRoomObservationRow(result); err != nil {
		return err
	}
	if err := writeRoomObservationAudit(ctx, tx, user, event, map[string]any{
		"bedId": bedID, "bedNum": bed.BedNum, "bedType": bed.BedType, "version": version + 1,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// roomObservationBedFromInput 执行抢救留观床位输入，并保持调用方约定的输入、输出和错误边界。
func roomObservationBedFromInput(projectID, bedID, version int64, input model.RoomObservationBedInput) model.RoomObservationBed {
	return model.RoomObservationBed{
		BedID: bedID, ProjectID: projectID, BedNum: input.BedNum, BedPlace: input.BedPlace,
		Type: input.Type, OrderNum: input.OrderNum, Version: version,
	}
}

// ListRoomObservationBeds 查询抢救留观床位，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListRoomObservationBeds(ctx context.Context, projectID int64, user model.User, query model.RoomObservationBedListQuery) ([]model.RoomObservationBed, error) {
	if projectID <= 0 {
		return nil, errors.New("project is required")
	}
	where := "project_id=? AND status='ACTIVE'"
	if query.InBed {
		where += " AND emg_seq IS NOT NULL"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT bed_id, project_id, bed_num, bed_place, bed_type, order_num,
		emg_seq, COALESCE(DATE_FORMAT(assigned_at, '%Y-%m-%d %H:%i:%s'), ''), version
		FROM room_observation_beds WHERE `+where+` ORDER BY bed_type, order_num, bed_id`, projectID)
	if err != nil {
		return nil, err
	}
	records := make([]roomObservationBedRecord, 0)
	sequences := make([]int64, 0)
	for rows.Next() {
		var record roomObservationBedRecord
		if err := rows.Scan(&record.BedID, &record.ProjectID, &record.BedNum, &record.BedPlace,
			&record.BedType, &record.OrderNum, &record.EmgSeq, &record.AssignedAt, &record.Version); err != nil {
			_ = rows.Close()
			return nil, err
		}
		records = append(records, record)
		if record.EmgSeq.Valid {
			sequences = append(sequences, record.EmgSeq.Int64)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	patients, err := s.roomObservationPatientsBySequence(ctx, projectID, user, sequences)
	if err != nil {
		return nil, err
	}
	beds := make([]model.RoomObservationBed, 0, len(records))
	for _, record := range records {
		bed := model.RoomObservationBed{
			BedID: record.BedID, ProjectID: record.ProjectID, BedNum: record.BedNum,
			BedPlace: record.BedPlace, Type: record.BedType, OrderNum: record.OrderNum,
			AssignedAt: record.AssignedAt.String, Version: record.Version,
		}
		if record.EmgSeq.Valid {
			patient, visible := patients[record.EmgSeq.Int64]
			if !visible {
				continue
			}
			bed.Patient = &patient
			bed.PatientVersion = patient.Version
		}
		beds = append(beds, bed)
	}
	return beds, nil
}

// ListRoomObservationWaitingPatients 查询抢救留观患者，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListRoomObservationWaitingPatients(ctx context.Context, projectID int64, user model.User, query model.PatientListQuery) (model.PatientPage, error) {
	if projectID <= 0 {
		return model.PatientPage{}, errors.New("project is required")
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
	where, args := roomObservationWaitingWhere(user, projectID, query)
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM patients WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.PatientPage{}, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, patientSelect+" WHERE "+whereSQL+" ORDER BY emg_dat DESC, patient_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.PatientPage{}, err
	}
	defer rows.Close()
	patients := make([]model.Patient, 0)
	for rows.Next() {
		patient, err := scanPatient(rows)
		if err != nil {
			return model.PatientPage{}, err
		}
		patients = append(patients, patient)
	}
	if err := rows.Err(); err != nil {
		return model.PatientPage{}, err
	}
	return model.PatientPage{Rows: patients, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// MoveRoomObservationPatient 执行抢救留观患者，并保持调用方约定的输入、输出和错误边界。
func (s *Store) MoveRoomObservationPatient(ctx context.Context, projectID int64, user model.User, input model.RoomObservationMoveInput, event model.RoomObservationAuditEvent) (model.RoomObservationMoveResult, error) {
	if projectID <= 0 {
		return model.RoomObservationMoveResult{}, errors.New("project is required")
	}
	if err := model.ValidateRoomObservationMove(input); err != nil {
		return model.RoomObservationMoveResult{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return model.RoomObservationMoveResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	beds, err := lockedRoomObservationBeds(ctx, tx, projectID, input.OldBedID, input.NewBedID)
	if err != nil {
		return model.RoomObservationMoveResult{}, err
	}
	oldBed := beds[input.OldBedID]
	newBed := beds[input.NewBedID]
	if oldBed.Version != input.OldVersion || newBed.Version != input.NewVersion {
		return model.RoomObservationMoveResult{}, ErrConflict
	}
	if oldBed.BedType != newBed.BedType {
		return model.RoomObservationMoveResult{}, ErrRoomObservationBedTypeMismatch
	}
	if !oldBed.EmgSeq.Valid || oldBed.EmgSeq.Int64 != input.EmgSeq {
		return model.RoomObservationMoveResult{}, ErrRoomObservationPatientMismatch
	}
	patientSequences := []int64{input.EmgSeq}
	if newBed.EmgSeq.Valid {
		patientSequences = append(patientSequences, newBed.EmgSeq.Int64)
	}
	if err := lockVisibleRoomObservationPatients(ctx, tx, projectID, user, patientSequences); err != nil {
		return model.RoomObservationMoveResult{}, err
	}

	if newBed.EmgSeq.Valid {
		if err := temporarilyClearRoomObservationBed(ctx, tx, oldBed, input.EmgSeq); err != nil {
			return model.RoomObservationMoveResult{}, err
		}
		if err := updateRoomObservationBedAssignment(ctx, tx, newBed, input.EmgSeq); err != nil {
			return model.RoomObservationMoveResult{}, err
		}
		if err := updateRoomObservationBedAssignment(ctx, tx, oldBed, newBed.EmgSeq.Int64); err != nil {
			return model.RoomObservationMoveResult{}, err
		}
		if err := updateRoomObservationPatientBed(ctx, tx, projectID, newBed.EmgSeq.Int64, oldBed); err != nil {
			return model.RoomObservationMoveResult{}, err
		}
	} else {
		if err := updateRoomObservationBedAssignment(ctx, tx, oldBed, 0); err != nil {
			return model.RoomObservationMoveResult{}, err
		}
		if err := updateRoomObservationBedAssignment(ctx, tx, newBed, input.EmgSeq); err != nil {
			return model.RoomObservationMoveResult{}, err
		}
	}
	if err := updateRoomObservationPatientBed(ctx, tx, projectID, input.EmgSeq, newBed); err != nil {
		return model.RoomObservationMoveResult{}, err
	}
	result := model.RoomObservationMoveResult{
		OldBedID: input.OldBedID, NewBedID: input.NewBedID, EmgSeq: input.EmgSeq,
		OldVersion: input.OldVersion + 1, NewVersion: input.NewVersion + 1,
	}
	if err := writeRoomObservationAudit(ctx, tx, user, event, map[string]any{
		"oldBedId": input.OldBedID, "newBedId": input.NewBedID, "emgSeq": input.EmgSeq,
		"oldBedVersion": result.OldVersion, "newBedVersion": result.NewVersion,
	}); err != nil {
		return model.RoomObservationMoveResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.RoomObservationMoveResult{}, err
	}
	return result, nil
}

// ClearRoomObservationBed 执行抢救留观床位，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ClearRoomObservationBed(ctx context.Context, projectID int64, user model.User, input model.RoomObservationClearInput, event model.RoomObservationAuditEvent) (model.RoomObservationClearResult, error) {
	if projectID <= 0 {
		return model.RoomObservationClearResult{}, errors.New("project is required")
	}
	if err := model.ValidateRoomObservationClear(input); err != nil {
		return model.RoomObservationClearResult{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return model.RoomObservationClearResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	beds, err := lockedRoomObservationBeds(ctx, tx, projectID, input.BedID)
	if err != nil {
		return model.RoomObservationClearResult{}, err
	}
	bed := beds[input.BedID]
	if bed.Version != input.Version {
		return model.RoomObservationClearResult{}, ErrConflict
	}
	if !bed.EmgSeq.Valid || bed.EmgSeq.Int64 != input.EmgSeq {
		return model.RoomObservationClearResult{}, ErrRoomObservationPatientMismatch
	}
	if err := lockVisibleRoomObservationPatients(ctx, tx, projectID, user, []int64{input.EmgSeq}); err != nil {
		return model.RoomObservationClearResult{}, err
	}
	if err := updateRoomObservationBedAssignment(ctx, tx, bed, 0); err != nil {
		return model.RoomObservationClearResult{}, err
	}
	if err := clearRoomObservationPatientBed(ctx, tx, projectID, input.EmgSeq); err != nil {
		return model.RoomObservationClearResult{}, err
	}
	result := model.RoomObservationClearResult{BedID: input.BedID, EmgSeq: input.EmgSeq, Version: input.Version + 1}
	if err := writeRoomObservationAudit(ctx, tx, user, event, map[string]any{
		"bedId": input.BedID, "emgSeq": input.EmgSeq, "version": result.Version,
	}); err != nil {
		return model.RoomObservationClearResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.RoomObservationClearResult{}, err
	}
	return result, nil
}

// roomObservationWaitingWhere 执行抢救留观筛选条件，并保持调用方约定的输入、输出和错误边界。
func roomObservationWaitingWhere(user model.User, projectID int64, query model.PatientListQuery) ([]string, []any) {
	where, args := storehelper.PatientWhere(user, projectID, query)
	where = append(where,
		"cst_dsp_cod IN ('6','11')",
		"NOT EXISTS (SELECT 1 FROM room_observation_beds b WHERE b.project_id=patients.project_id AND b.emg_seq=patients.emg_seq AND b.status='ACTIVE')",
		// TRIAGED 是迁移后预检页创建的待入区状态。兼容仅写入旧床位字段、尚未建立正式占床关系的历史登记。
		"(state='TRIAGED' OR (lq_bed_nam='' AND fss_bed_nam='' AND lg_bed_nam='' AND frlg_bed_nam='' AND cy_bed='' AND bed_num='' AND emg_bed=''))",
	)
	return where, args
}

// roomObservationPatientsBySequence 执行抢救留观患者，并保持调用方约定的输入、输出和错误边界。
func (s *Store) roomObservationPatientsBySequence(ctx context.Context, projectID int64, user model.User, sequences []int64) (map[int64]model.Patient, error) {
	result := make(map[int64]model.Patient)
	sequences = uniquePositiveRoomObservationSequences(sequences)
	if len(sequences) == 0 {
		return result, nil
	}
	where, args := roomObservationPatientSequenceWhere(user, projectID, sequences)
	rows, err := s.db.QueryContext(ctx, patientSelect+" WHERE "+strings.Join(where, " AND "), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		patient, err := scanPatient(rows)
		if err != nil {
			return nil, err
		}
		result[patient.EmgSeq] = patient
	}
	return result, rows.Err()
}

// roomObservationPatientSequenceWhere 执行抢救留观患者筛选条件，并保持调用方约定的输入、输出和错误边界。
func roomObservationPatientSequenceWhere(user model.User, projectID int64, sequences []int64) ([]string, []any) {
	placeholders := make([]string, len(sequences))
	args := make([]any, 0, len(sequences)+1)
	args = append(args, projectID)
	for index, sequence := range sequences {
		placeholders[index] = "?"
		args = append(args, sequence)
	}
	where := []string{"project_id=?", "deleted_at IS NULL", "emg_seq IN (" + strings.Join(placeholders, ",") + ")"}
	if scope, scopeArgs := storehelper.PatientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	return where, args
}

// lockedRoomObservationBeds 执行抢救留观床位，并保持调用方约定的输入、输出和错误边界。
func lockedRoomObservationBeds(ctx context.Context, tx *sql.Tx, projectID int64, bedIDs ...int64) (map[int64]roomObservationBedRecord, error) {
	bedIDs = uniquePositiveRoomObservationSequences(bedIDs)
	if len(bedIDs) == 0 {
		return nil, ErrNotFound
	}
	placeholders := make([]string, len(bedIDs))
	args := make([]any, 0, len(bedIDs)+1)
	args = append(args, projectID)
	for index, bedID := range bedIDs {
		placeholders[index] = "?"
		args = append(args, bedID)
	}
	rows, err := tx.QueryContext(ctx, `SELECT bed_id, project_id, bed_num, bed_place, bed_type, order_num,
		emg_seq, COALESCE(DATE_FORMAT(assigned_at, '%Y-%m-%d %H:%i:%s'), ''), version
		FROM room_observation_beds
		WHERE project_id=? AND status='ACTIVE' AND bed_id IN (`+strings.Join(placeholders, ",")+`)
		ORDER BY bed_id FOR UPDATE`, args...)
	if err != nil {
		return nil, err
	}
	result := make(map[int64]roomObservationBedRecord, len(bedIDs))
	for rows.Next() {
		var bed roomObservationBedRecord
		if err := rows.Scan(&bed.BedID, &bed.ProjectID, &bed.BedNum, &bed.BedPlace, &bed.BedType,
			&bed.OrderNum, &bed.EmgSeq, &bed.AssignedAt, &bed.Version); err != nil {
			_ = rows.Close()
			return nil, err
		}
		result[bed.BedID] = bed
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if len(result) != len(bedIDs) {
		return nil, ErrNotFound
	}
	return result, nil
}

// lockVisibleRoomObservationPatients 锁定可见抢救留观患者，并保持调用方约定的输入、输出和错误边界。
func lockVisibleRoomObservationPatients(ctx context.Context, tx *sql.Tx, projectID int64, user model.User, sequences []int64) error {
	sequences = uniquePositiveRoomObservationSequences(sequences)
	where, args := roomObservationPatientSequenceWhere(user, projectID, sequences)
	rows, err := tx.QueryContext(ctx, "SELECT emg_seq FROM patients WHERE "+strings.Join(where, " AND ")+" ORDER BY emg_seq FOR UPDATE", args...)
	if err != nil {
		return err
	}
	count := 0
	for rows.Next() {
		var sequence int64
		if err := rows.Scan(&sequence); err != nil {
			_ = rows.Close()
			return err
		}
		count++
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if count != len(sequences) {
		return ErrNotFound
	}
	return nil
}

// temporarilyClearRoomObservationBed 执行抢救留观床位，并保持调用方约定的输入、输出和错误边界。
func temporarilyClearRoomObservationBed(ctx context.Context, tx *sql.Tx, bed roomObservationBedRecord, emgSeq int64) error {
	result, err := tx.ExecContext(ctx, `UPDATE room_observation_beds SET emg_seq=NULL, assigned_at=NULL
		WHERE bed_id=? AND project_id=? AND status='ACTIVE' AND version=? AND emg_seq=?`,
		bed.BedID, bed.ProjectID, bed.Version, emgSeq)
	if err != nil {
		return err
	}
	return requireRoomObservationRow(result)
}

// updateRoomObservationBedAssignment 更新抢救留观床位，并保持调用方约定的输入、输出和错误边界。
func updateRoomObservationBedAssignment(ctx context.Context, tx *sql.Tx, bed roomObservationBedRecord, emgSeq int64) error {
	var result sql.Result
	var err error
	if emgSeq > 0 {
		result, err = tx.ExecContext(ctx, `UPDATE room_observation_beds
			SET emg_seq=?, assigned_at=CURRENT_TIMESTAMP, version=version+1
			WHERE bed_id=? AND project_id=? AND status='ACTIVE' AND version=?`,
			emgSeq, bed.BedID, bed.ProjectID, bed.Version)
	} else {
		result, err = tx.ExecContext(ctx, `UPDATE room_observation_beds
			SET emg_seq=NULL, assigned_at=NULL, version=version+1
			WHERE bed_id=? AND project_id=? AND status='ACTIVE' AND version=?`,
			bed.BedID, bed.ProjectID, bed.Version)
	}
	if err != nil {
		return err
	}
	return requireRoomObservationRow(result)
}

// updateRoomObservationPatientBed 更新抢救留观患者床位，并保持调用方约定的输入、输出和错误边界。
func updateRoomObservationPatientBed(ctx context.Context, tx *sql.Tx, projectID, emgSeq int64, bed roomObservationBedRecord) error {
	column, ok := model.RoomObservationPatientBedColumn(bed.BedType)
	if !ok {
		return ErrRoomObservationBedTypeMismatch
	}
	var lqBedName, fssBedName, lgBedName, frlgBedName string
	switch column {
	case "lq_bed_nam":
		lqBedName = bed.BedNum
	case "fss_bed_nam":
		fssBedName = bed.BedNum
	case "lg_bed_nam":
		lgBedName = bed.BedNum
	case "frlg_bed_nam":
		frlgBedName = bed.BedNum
	}
	result, err := tx.ExecContext(ctx, `UPDATE patients
		SET lq_bed_nam=?, fss_bed_nam=?, lg_bed_nam=?, frlg_bed_nam=?, cy_bed='', bed_num=?, emg_bed=?
		WHERE project_id=? AND emg_seq=?`,
		lqBedName, fssBedName, lgBedName, frlgBedName, bed.BedNum, bed.BedNum, projectID, emgSeq)
	if err != nil {
		return err
	}
	return requireRoomObservationRow(result)
}

// clearRoomObservationPatientBed 执行抢救留观患者床位，并保持调用方约定的输入、输出和错误边界。
func clearRoomObservationPatientBed(ctx context.Context, tx *sql.Tx, projectID, emgSeq int64) error {
	result, err := tx.ExecContext(ctx, `UPDATE patients
		SET lq_bed_nam='', fss_bed_nam='', lg_bed_nam='', frlg_bed_nam='', cy_bed='', bed_num='', emg_bed=''
		WHERE project_id=? AND emg_seq=?`, projectID, emgSeq)
	if err != nil {
		return err
	}
	return requireRoomObservationRow(result)
}

// requireRoomObservationRow 校验并取得抢救留观，并保持调用方约定的输入、输出和错误边界。
func requireRoomObservationRow(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrConflict
	}
	return nil
}

// writeRoomObservationAudit 写入抢救留观审计，并保持调用方约定的输入、输出和错误边界。
func writeRoomObservationAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.RoomObservationAuditEvent, metadata map[string]any) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" || strings.TrimSpace(event.Method) == "" || strings.TrimSpace(event.Path) == "" {
		return errors.New("room observation audit metadata is required")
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

// uniquePositiveRoomObservationSequences 执行抢救留观，并保持调用方约定的输入、输出和错误边界。
func uniquePositiveRoomObservationSequences(values []int64) []int64 {
	seen := make(map[int64]bool, len(values))
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if value > 0 && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}
