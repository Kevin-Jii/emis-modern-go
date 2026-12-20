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
	"fmt"
	"sort"
	"strings"
)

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
	if scope, scopeArgs := storehelper.PatientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "patients", "", campusID, narrowing, &where, &args)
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
		orders, err := s.nurseRecords.ListNurseRecords(ctx, projectID, user, model.NurseRecordQuery{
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
