// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：nursing_management.go
// 功能说明：负责护理管理相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package nursingstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nurseworkstation"
	"emis-unified-go/internal/storehelper"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var ErrNursingManagementRecordNotFound = errors.New("nursing management record not found")

const nursingManagementRecordSelect = `
r.record_id, r.project_id, r.record_type, r.emg_seq, r.patient_id,
	r.visit_card, r.patient_name, r.business_no,
	DATE_FORMAT(r.occurred_at, '%Y-%m-%d %H:%i:%s'), r.record_state, r.fields,
	r.department_id, r.owner_user_id, r.version,
	DATE_FORMAT(r.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(r.update_time, '%Y-%m-%d %H:%i:%s')`

type nursingManagementRecord struct {
	RecordID     int64
	ProjectID    int64
	RecordType   string
	EmgSeq       int64
	PatientID    int64
	VisitCard    string
	PatientName  string
	BusinessNo   string
	OccurredAt   string
	State        string
	Fields       map[string]any
	DepartmentID int64
	OwnerUserID  int64
	Version      int64
	CreatedAt    string
	UpdatedAt    string
}

// ListNursingManagementRecords 查询护理管理记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListNursingManagementRecords(ctx context.Context, projectID int64, user model.User, kind model.NursingManagementRecordKind, query model.NursingManagementQuery) (model.NursingManagementPage, error) {
	if projectID <= 0 || query.EmgSeq <= 0 {
		return model.NursingManagementPage{}, errors.New("project and emgSeq are required")
	}
	normalizeNursingManagementPage(&query)
	where, args, err := nursingManagementWhere(projectID, user, kind, query, 0)
	if err != nil {
		return model.NursingManagementPage{}, err
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM nurse_workstation_records r WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.NursingManagementPage{}, err
	}

	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+nursingManagementRecordSelect+" FROM nurse_workstation_records r WHERE "+whereSQL+" ORDER BY r.occurred_at DESC, r.record_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.NursingManagementPage{}, err
	}
	defer rows.Close()

	result := make([]map[string]any, 0)
	for rows.Next() {
		record, scanErr := scanNursingManagementRecord(rows)
		if scanErr != nil {
			return model.NursingManagementPage{}, scanErr
		}
		result = append(result, nursingManagementResponse(kind, record))
	}
	if err := rows.Err(); err != nil {
		return model.NursingManagementPage{}, err
	}
	return model.NursingManagementPage{Rows: result, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// GetNursingAdmissionAssessment 读取护理入院评估，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetNursingAdmissionAssessment(ctx context.Context, projectID int64, user model.User, emgSeq int64) (map[string]any, error) {
	page, err := s.ListNursingManagementRecords(ctx, projectID, user, model.NursingKindAdmissionAssessment, model.NursingManagementQuery{
		EmgSeq: emgSeq, PageNum: 1, PageSize: 1,
	})
	if err != nil {
		return nil, err
	}
	if len(page.Rows) == 0 {
		return map[string]any{}, nil
	}
	return page.Rows[0], nil
}

// CreateNursingAdmissionAssessment 创建护理入院评估，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateNursingAdmissionAssessment(
	ctx context.Context,
	projectID int64,
	user model.User,
	input model.NursingAdmissionAssessmentInput,
	event model.NursingManagementAuditEvent,
) (map[string]any, error) {
	return s.CreateNursingManagementRecord(ctx, projectID, user, model.NursingKindAdmissionAssessment, input, event)
}

// CreateNursingManagementRecord 创建护理管理记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateNursingManagementRecord(
	ctx context.Context,
	projectID int64,
	user model.User,
	kind model.NursingManagementRecordKind,
	input model.NursingManagementRecordInput,
	event model.NursingManagementAuditEvent,
) (map[string]any, error) {
	if projectID <= 0 || input.EmgSeq <= 0 || input.Fields == nil {
		return nil, errors.New("project, emgSeq and fields are required")
	}
	if s.nurseRecords == nil {
		return nil, errors.New("nursing record store is unavailable")
	}
	recordType, err := nursingManagementRecordType(kind)
	if err != nil {
		return nil, err
	}
	if err := validateNursingManagementCreateFields(kind, input.Fields); err != nil {
		return nil, err
	}
	fields := make(map[string]any, len(input.Fields)+1)
	for key, value := range input.Fields {
		fields[key] = value
	}
	fields["nursingManagementType"] = string(kind)
	occurredAt, err := normalizeNursingAssessmentTime(firstNursingOccurredAt(input.OccurredAt, fields, kind))
	if err != nil {
		return nil, err
	}
	record, err := s.nurseRecords.CreateNurseRecordAudited(ctx, projectID, recordType, user, model.NurseRecordInput{
		EmgSeq: input.EmgSeq, PatientID: input.PatientID, VstCad: input.VstCad,
		PatientName: input.PatientName, BusinessNo: input.BusinessNo,
		OccurredAt: occurredAt, Fields: fields,
	}, "COMPLETED", nurseworkstation.AuditEvent{
		Module: event.Module, Action: event.Action, Method: event.Method,
		Path: event.Path, IP: event.IP, Detail: event.Detail,
	})
	if err != nil {
		return nil, err
	}
	return nursingManagementResponse(kind, nursingManagementRecord{
		RecordID: record.RecordID, ProjectID: record.ProjectID, RecordType: record.Resource,
		EmgSeq: record.EmgSeq, PatientID: record.PatientID, VisitCard: record.VstCad,
		PatientName: record.PatientName, BusinessNo: record.BusinessNo,
		OccurredAt: record.OccurredAt, State: record.State, Fields: record.Fields,
		DepartmentID: record.DepartmentID, OwnerUserID: record.OwnerUserID,
		Version: record.Version, CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt,
	}), nil
}

// UpdateNursingManagementRecord 更新护理管理记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateNursingManagementRecord(
	ctx context.Context,
	projectID int64,
	user model.User,
	kind model.NursingManagementRecordKind,
	recordID int64,
	input model.NursingManagementRecordInput,
	event model.NursingManagementAuditEvent,
) (map[string]any, error) {
	if projectID <= 0 || recordID <= 0 || input.Version <= 0 || input.Fields == nil {
		return nil, errors.New("project, record ID, version and fields are required")
	}
	where, args, err := nursingManagementWhere(projectID, user, kind, model.NursingManagementQuery{}, recordID)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var persistedRecordID, currentVersion int64
	var recordType, state string
	var existingFields []byte
	err = tx.QueryRowContext(ctx, "SELECT r.record_id, r.record_type, r.record_state, r.version, r.fields FROM nurse_workstation_records r WHERE "+strings.Join(where, " AND ")+" FOR UPDATE", args...).Scan(&persistedRecordID, &recordType, &state, &currentVersion, &existingFields)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNursingManagementRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	if currentVersion != input.Version {
		return nil, ErrConflict
	}
	fields, err := mergeNursingManagementFields(existingFields, input.Fields, kind)
	if err != nil {
		return nil, err
	}
	if err := validateNursingManagementCreateFields(kind, fields); err != nil {
		return nil, err
	}
	occurredAt, err := normalizeNursingAssessmentTime(firstNursingOccurredAt(input.OccurredAt, fields, kind))
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE nurse_workstation_records
		SET occurred_at=?, fields=?, version=version+1
		WHERE project_id=? AND record_id=? AND status='ACTIVE' AND version=?`,
		occurredAt, encoded, projectID, persistedRecordID, input.Version)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected != 1 {
		return nil, ErrConflict
	}
	if err := writeNursingManagementAudit(ctx, tx, user, event, recordType, persistedRecordID, input.Version+1, state); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	record, err := scanNursingManagementRecord(s.db.QueryRowContext(ctx, "SELECT "+nursingManagementRecordSelect+" FROM nurse_workstation_records r WHERE r.project_id=? AND r.record_id=? AND r.status='ACTIVE'", projectID, persistedRecordID))
	if err != nil {
		return nil, err
	}
	return nursingManagementResponse(kind, record), nil
}

func mergeNursingManagementFields(existingJSON []byte, incoming map[string]any, kind model.NursingManagementRecordKind) (map[string]any, error) {
	fields := map[string]any{}
	if len(existingJSON) > 0 {
		if err := json.Unmarshal(existingJSON, &fields); err != nil {
			return nil, fmt.Errorf("decode nursing management fields: %w", err)
		}
	}
	if fields == nil {
		fields = map[string]any{}
	}
	for key, value := range incoming {
		fields[key] = value
	}
	fields["nursingManagementType"] = string(kind)
	return fields, nil
}

func nursingManagementRecordType(kind model.NursingManagementRecordKind) (string, error) {
	switch kind {
	case model.NursingKindCondition:
		return model.NursingRecordCondition, nil
	case model.NursingKindHandover:
		return model.NursingRecordHandover, nil
	case model.NursingKindDrugRegistration:
		return model.NursingRecordDrugRegistration, nil
	case model.NursingKindAdmissionAssessment:
		return model.NursingRecordAdmissionAssessment, nil
	case model.NursingKindSystemAssessment:
		return model.NursingRecordSystemAssessment, nil
	default:
		return "", fmt.Errorf("unsupported nursing management record kind %q", kind)
	}
}

func firstNursingOccurredAt(occurredAt string, fields map[string]any, kind model.NursingManagementRecordKind) string {
	if strings.TrimSpace(occurredAt) != "" {
		return occurredAt
	}
	keys := []string{"hlDate", "fillDate", "homeDate", "assessmentTime"}
	if kind == model.NursingKindDrugRegistration {
		keys = []string{"fillDate", "hlDate", "homeDate"}
	}
	for _, key := range keys {
		if value := strings.TrimSpace(fmt.Sprint(fields[key])); value != "" && value != "<nil>" {
			return value
		}
	}
	return ""
}

func validateNursingManagementCreateFields(kind model.NursingManagementRecordKind, fields map[string]any) error {
	switch kind {
	case model.NursingKindAdmissionAssessment:
		return nil
	case model.NursingKindCondition:
		if nursingFieldPresent(fields, "tmpNbr", "hrtRte", "breNbr", "sbpupNbr", "sbpdownNbr", "sbpUpNbr", "sbpDownNbr", "xy", "senRctCod", "bqgc") {
			return nil
		}
		return errors.New("病情护理记录至少需要一项生命体征或护理观察")
	case model.NursingKindHandover:
		if nursingFieldPresent(fields, "tempname", "deptname") {
			return nil
		}
		return errors.New("交接单至少需要表单名称或转入科室")
	case model.NursingKindDrugRegistration:
		if nursingFieldPresent(fields, "ypmc", "orderName") {
			return nil
		}
		return errors.New("毒麻药品登记必须填写药品名称")
	case model.NursingKindSystemAssessment:
		if nursingFieldPresent(fields, "xtpgJlhz") {
			return nil
		}
		return errors.New("系统评估必须填写评估情况")
	default:
		return fmt.Errorf("unsupported nursing management record kind %q", kind)
	}
}

func nursingFieldPresent(fields map[string]any, keys ...string) bool {
	for _, key := range keys {
		value, exists := fields[key]
		if !exists || value == nil {
			continue
		}
		if strings.TrimSpace(fmt.Sprint(value)) != "" {
			return true
		}
	}
	return false
}

// normalizeNursingAssessmentTime 归一化护理评估，并保持调用方约定的输入、输出和错误边界。
func normalizeNursingAssessmentTime(value string) (string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return time.Now().Format("2006-01-02 15:04:05"), nil
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", time.RFC3339} {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed.Format("2006-01-02 15:04:05"), nil
		}
	}
	return "", errors.New("occurredAt must use YYYY-MM-DD HH:mm:ss")
}

// DeleteNursingManagementRecord 删除护理管理记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteNursingManagementRecord(ctx context.Context, projectID int64, user model.User, kind model.NursingManagementRecordKind, recordID int64, event model.NursingManagementAuditEvent) error {
	if projectID <= 0 || recordID <= 0 {
		return errors.New("project and record ID are required")
	}
	where, args, err := nursingManagementWhere(projectID, user, kind, model.NursingManagementQuery{}, recordID)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var persistedRecordID, version int64
	var recordType, state string
	err = tx.QueryRowContext(ctx, "SELECT r.record_id, r.record_type, r.record_state, r.version FROM nurse_workstation_records r WHERE "+strings.Join(where, " AND ")+" FOR UPDATE", args...).Scan(&persistedRecordID, &recordType, &state, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNursingManagementRecordNotFound
	}
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE nurse_workstation_records
		SET status='DELETED', version=version+1
		WHERE project_id=? AND record_id=? AND status='ACTIVE' AND version=?`, projectID, persistedRecordID, version)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrNursingManagementRecordNotFound
	}
	if err := writeNursingManagementAudit(ctx, tx, user, event, recordType, persistedRecordID, version+1, "DELETED"); err != nil {
		return err
	}
	return tx.Commit()
}

// nursingManagementWhere 执行护理管理筛选条件，并保持调用方约定的输入、输出和错误边界。
func nursingManagementWhere(projectID int64, user model.User, kind model.NursingManagementRecordKind, query model.NursingManagementQuery, recordID int64) ([]string, []any, error) {
	predicate, predicateArgs, err := nursingManagementResourcePredicate(kind)
	if err != nil {
		return nil, nil, err
	}
	where := []string{"r.project_id=?", "r.status='ACTIVE'", predicate}
	args := []any{projectID}
	args = append(args, predicateArgs...)
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if recordID > 0 {
		idPredicate, idArgs := nursingManagementIDPredicate(kind, recordID)
		where = append(where, idPredicate)
		args = append(args, idArgs...)
		return where, args, nil
	}
	where = append(where, "r.emg_seq=?")
	args = append(args, query.EmgSeq)
	if query.TempNo != "" {
		where = append(where, "JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.tempno'))=?")
		args = append(args, query.TempNo)
	}
	if query.StartTime != "" {
		where = append(where, "r.occurred_at>=?")
		args = append(args, query.StartTime+" 00:00:00")
	}
	if query.EndTime != "" {
		where = append(where, "r.occurred_at<=?")
		args = append(args, query.EndTime+" 23:59:59")
	}
	if query.PatientName != "" {
		where = append(where, "(r.patient_name LIKE ? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.cstNam')) LIKE ?)")
		value := "%" + query.PatientName + "%"
		args = append(args, value, value)
	}
	if query.DrugName != "" {
		where = append(where, "(JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.ypmc')) LIKE ? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.orderName')) LIKE ?)")
		value := "%" + query.DrugName + "%"
		args = append(args, value, value)
	}
	return where, args, nil
}

// nursingManagementIDPredicate 执行护理管理标识查询条件，并保持调用方约定的输入、输出和错误边界。
func nursingManagementIDPredicate(kind model.NursingManagementRecordKind, recordID int64) (string, []any) {
	legacyID := strconv.FormatInt(recordID, 10)
	switch kind {
	case model.NursingKindCondition:
		return "(r.record_id=? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.bqhiSeq'))=? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.hljldSeq'))=?)", []any{recordID, legacyID, legacyID}
	case model.NursingKindHandover:
		return "(r.record_id=? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.seqno'))=? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.nrsConsentId'))=?)", []any{recordID, legacyID, legacyID}
	case model.NursingKindDrugRegistration:
		return "(r.record_id=? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.drugId'))=?)", []any{recordID, legacyID}
	case model.NursingKindSystemAssessment:
		return "(r.record_id=? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.xtpgSeq'))=?)", []any{recordID, legacyID}
	default:
		return "r.record_id=?", []any{recordID}
	}
}

// nursingManagementResourcePredicate 执行护理管理资源查询条件，并保持调用方约定的输入、输出和错误边界。
func nursingManagementResourcePredicate(kind model.NursingManagementRecordKind) (string, []any, error) {
	markedDocument := `(r.record_type=? AND (JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.nursingManagementType'))=? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.legacyContract'))=?))`
	switch kind {
	case model.NursingKindCondition:
		return "(r.record_type=? OR " + markedDocument + ")", []any{model.NursingRecordCondition, model.NurseResourceDocuments, string(kind), "/emis/hlpg/getEmisHljldList.json"}, nil
	case model.NursingKindHandover:
		return "(r.record_type=? OR r.record_type=?)", []any{model.NursingRecordHandover, model.NurseResourceHandovers}, nil
	case model.NursingKindDrugRegistration:
		markedExecution := `(r.record_type=? AND (JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.nursingManagementType'))=? OR JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.legacyContract'))=?))`
		return "(r.record_type=? OR " + markedExecution + ")", []any{model.NursingRecordDrugRegistration, model.NurseResourceExecutions, string(kind), "/emis/burlap/burlapDrugList"}, nil
	case model.NursingKindAdmissionAssessment:
		return "(r.record_type=? OR " + markedDocument + ")", []any{model.NursingRecordAdmissionAssessment, model.NurseResourceDocuments, string(kind), "/emis/hlpg/selectRuYuanHlpgByEmgSeq.json"}, nil
	case model.NursingKindSystemAssessment:
		return "(r.record_type=? OR " + markedDocument + ")", []any{model.NursingRecordSystemAssessment, model.NurseResourceDocuments, string(kind), "/emis/xtpg/getEmisXtpgListByEmgSeq.json"}, nil
	default:
		return "", nil, fmt.Errorf("unsupported nursing management record kind %q", kind)
	}
}

type nursingManagementScanner interface{ Scan(...any) error }

// scanNursingManagementRecord 扫描并转换护理管理记录，并保持调用方约定的输入、输出和错误边界。
func scanNursingManagementRecord(scanner nursingManagementScanner) (nursingManagementRecord, error) {
	var record nursingManagementRecord
	var fields []byte
	if err := scanner.Scan(
		&record.RecordID, &record.ProjectID, &record.RecordType, &record.EmgSeq, &record.PatientID,
		&record.VisitCard, &record.PatientName, &record.BusinessNo, &record.OccurredAt, &record.State,
		&fields, &record.DepartmentID, &record.OwnerUserID, &record.Version, &record.CreatedAt, &record.UpdatedAt,
	); err != nil {
		return nursingManagementRecord{}, err
	}
	if err := json.Unmarshal(fields, &record.Fields); err != nil {
		return nursingManagementRecord{}, fmt.Errorf("decode nursing management fields: %w", err)
	}
	if record.Fields == nil {
		record.Fields = map[string]any{}
	}
	return record, nil
}

// nursingManagementResponse 构建护理管理响应，并保持调用方约定的输入、输出和错误边界。
func nursingManagementResponse(kind model.NursingManagementRecordKind, source nursingManagementRecord) map[string]any {
	result := make(map[string]any, len(source.Fields)+12)
	for key, value := range source.Fields {
		result[key] = value
	}
	delete(result, "nursingManagementType")
	delete(result, "legacyContract")
	setNursingField(result, "recordId", source.RecordID)
	setNursingField(result, "projectId", source.ProjectID)
	setNursingField(result, "emgSeq", source.EmgSeq)
	setNursingField(result, "patientId", source.PatientID)
	setNursingField(result, "version", source.Version)
	setNursingField(result, "createTime", source.CreatedAt)
	setNursingField(result, "updateTime", source.UpdatedAt)
	switch kind {
	case model.NursingKindAdmissionAssessment:
		setNursingField(result, "assessmentId", source.RecordID)
		setNursingField(result, "assessmentTime", source.OccurredAt)
	case model.NursingKindCondition:
		setNursingField(result, "bqhiSeq", source.RecordID)
		setNursingField(result, "hljldSeq", source.RecordID)
		setNursingField(result, "hlDate", source.OccurredAt)
		copyNursingField(result, "sbpupNbr", "sbpUpNbr")
		copyNursingField(result, "sbpdownNbr", "sbpDownNbr")
	case model.NursingKindHandover:
		setNursingField(result, "seqno", source.RecordID)
		setNursingField(result, "nrsConsentId", source.RecordID)
		setNursingField(result, "hlDate", source.OccurredAt)
		setNursingField(result, "statusName", source.State)
	case model.NursingKindDrugRegistration:
		setNursingField(result, "drugId", source.RecordID)
		setNursingField(result, "fillDate", source.OccurredAt)
		setNursingField(result, "cstNam", source.PatientName)
		if source.BusinessNo != "" {
			setNursingField(result, "mzh", source.BusinessNo)
		} else {
			setNursingField(result, "mzh", source.VisitCard)
		}
		copyNursingField(result, "ypmc", "orderName")
		copyNursingField(result, "ypNum", "drugQuan")
	case model.NursingKindSystemAssessment:
		setNursingField(result, "xtpgSeq", source.RecordID)
		setNursingField(result, "hlDate", source.OccurredAt)
	}
	return result
}

// setNursingField 设置护理字段，并保持调用方约定的输入、输出和错误边界。
func setNursingField(fields map[string]any, key string, value any) {
	current, exists := fields[key]
	if !exists || current == nil || current == "" {
		fields[key] = value
	}
}

// copyNursingField 复制护理字段，并保持调用方约定的输入、输出和错误边界。
func copyNursingField(fields map[string]any, target, source string) {
	if value, exists := fields[source]; exists {
		setNursingField(fields, target, value)
	}
}

// normalizeNursingManagementPage 归一化护理管理页面，并保持调用方约定的输入、输出和错误边界。
func normalizeNursingManagementPage(query *model.NursingManagementQuery) {
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 50
	}
	if query.PageSize > 100 {
		query.PageSize = 100
	}
}

// writeNursingManagementAudit 写入护理管理审计，并保持调用方约定的输入、输出和错误边界。
func writeNursingManagementAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.NursingManagementAuditEvent, recordType string, recordID, version int64, state string) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return errors.New("nursing management audit metadata is required")
	}
	detail, err := json.Marshal(map[string]any{
		"message": event.Detail, "recordType": recordType, "recordId": recordID,
		"version": version, "state": state,
	})
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}
