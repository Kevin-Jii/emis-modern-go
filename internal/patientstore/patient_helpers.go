package patientstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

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
	// 三期防串院区：签名/绿通/删除/去向/宣教等患者写操作统一经此锁定入口。
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	if err := campusctx.EnsureVisible(ctx, tx, ErrNotFound, "patients", campusID, narrowing,
		"project_id=? AND emg_seq=?", projectID, emgSeq); err != nil {
		return patientOperationRecord{}, err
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
