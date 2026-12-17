// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：nurse_workstation.go
// 功能说明：负责护士工作站相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package workstationstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nurseworkstation"
	"emis-unified-go/internal/storehelper"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const nurseRecordSelect = `
r.record_id, r.project_id, r.record_type, r.emg_seq, r.patient_id,
	r.visit_card, r.patient_name, r.business_no,
	DATE_FORMAT(r.occurred_at, '%Y-%m-%d %H:%i:%s'), r.record_state, r.fields,
	r.department_id, r.owner_user_id, r.version,
	DATE_FORMAT(r.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(r.update_time, '%Y-%m-%d %H:%i:%s')`

type nurseRecordScanner interface{ Scan(...any) error }

// ListNurseRecords 查询护士记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListNurseRecords(ctx context.Context, projectID int64, user model.User, query model.NurseRecordQuery) (model.NurseRecordPage, error) {
	where, args := nurseRecordWhere(projectID, user, query)
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM nurse_workstation_records r WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.NurseRecordPage{}, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+nurseRecordSelect+" FROM nurse_workstation_records r WHERE "+whereSQL+" ORDER BY r.occurred_at DESC, r.record_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.NurseRecordPage{}, err
	}
	defer rows.Close()
	result := make([]model.NurseRecord, 0)
	for rows.Next() {
		record, scanErr := scanNurseRecord(rows)
		if scanErr != nil {
			return model.NurseRecordPage{}, scanErr
		}
		result = append(result, record)
	}
	if err := rows.Err(); err != nil {
		return model.NurseRecordPage{}, err
	}
	return model.NurseRecordPage{Rows: result, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// GetNurseRecord 读取护士记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetNurseRecord(ctx context.Context, projectID int64, resource string, recordID int64, user model.User) (model.NurseRecord, error) {
	where := []string{"r.project_id=?", "r.record_type=?", "r.record_id=?", "r.status='ACTIVE'"}
	args := []any{projectID, resource, recordID}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	record, err := scanNurseRecord(s.db.QueryRowContext(ctx, "SELECT "+nurseRecordSelect+" FROM nurse_workstation_records r WHERE "+strings.Join(where, " AND "), args...))
	if errors.Is(err, sql.ErrNoRows) {
		return model.NurseRecord{}, nurseworkstation.ErrNotFound
	}
	return record, err
}

// CreateNurseRecordAudited 创建护士记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreateNurseRecordAudited(ctx context.Context, projectID int64, resource string, user model.User, input model.NurseRecordInput, state string, event nurseworkstation.AuditEvent) (model.NurseRecord, error) {
	fields, err := json.Marshal(input.Fields)
	if err != nil {
		return model.NurseRecord{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.NurseRecord{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO nurse_workstation_records(
		project_id, record_type, emg_seq, patient_id, visit_card, patient_name,
		business_no, occurred_at, record_state, fields, department_id, owner_user_id
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, projectID, resource, input.EmgSeq, input.PatientID,
		input.VstCad, input.PatientName, input.BusinessNo, input.OccurredAt, state, fields, user.DeptID, user.ID)
	if err != nil {
		return model.NurseRecord{}, err
	}
	recordID, err := result.LastInsertId()
	if err != nil {
		return model.NurseRecord{}, err
	}
	if err := writeNurseAudit(ctx, tx, user, event, resource, recordID, 1, state); err != nil {
		return model.NurseRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.NurseRecord{}, err
	}
	return s.GetNurseRecord(ctx, projectID, resource, recordID, user)
}

// UpdateNurseRecordAudited 更新护士记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateNurseRecordAudited(ctx context.Context, projectID int64, resource string, recordID int64, user model.User, input model.NurseRecordInput, event nurseworkstation.AuditEvent) (model.NurseRecord, error) {
	fields, err := json.Marshal(input.Fields)
	if err != nil {
		return model.NurseRecord{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.NurseRecord{}, err
	}
	defer tx.Rollback()
	current, err := lockedNurseRecord(ctx, tx, projectID, resource, recordID, user)
	if err != nil {
		return model.NurseRecord{}, err
	}
	if current.Version != input.Version {
		return model.NurseRecord{}, nurseworkstation.ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE nurse_workstation_records SET
		emg_seq=?, patient_id=?, visit_card=?, patient_name=?, business_no=?, occurred_at=?, fields=?, version=version+1
		WHERE project_id=? AND record_type=? AND record_id=? AND status='ACTIVE' AND version=?`,
		input.EmgSeq, input.PatientID, input.VstCad, input.PatientName, input.BusinessNo,
		input.OccurredAt, fields, projectID, resource, recordID, input.Version)
	if err != nil {
		return model.NurseRecord{}, err
	}
	if err := requireNurseRowsAffected(result); err != nil {
		return model.NurseRecord{}, err
	}
	if err := writeNurseAudit(ctx, tx, user, event, resource, recordID, input.Version+1, current.State); err != nil {
		return model.NurseRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.NurseRecord{}, err
	}
	return s.GetNurseRecord(ctx, projectID, resource, recordID, user)
}

// DeleteNurseRecordAudited 删除护士记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeleteNurseRecordAudited(ctx context.Context, projectID int64, resource string, recordID, version int64, user model.User, event nurseworkstation.AuditEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := lockedNurseRecord(ctx, tx, projectID, resource, recordID, user)
	if err != nil {
		return err
	}
	if current.Version != version {
		return nurseworkstation.ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE nurse_workstation_records SET status='DELETED', version=version+1
		WHERE project_id=? AND record_type=? AND record_id=? AND status='ACTIVE' AND version=?`, projectID, resource, recordID, version)
	if err != nil {
		return err
	}
	if err := requireNurseRowsAffected(result); err != nil {
		return err
	}
	if err := writeNurseAudit(ctx, tx, user, event, resource, recordID, version+1, "DELETED"); err != nil {
		return err
	}
	return tx.Commit()
}

// TransitionNurseRecordAudited 流转护士记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) TransitionNurseRecordAudited(ctx context.Context, projectID int64, resource string, recordID, version int64, user model.User, nextState string, allowedCurrent []string, patch map[string]any, event nurseworkstation.AuditEvent) (model.NurseRecord, error) {
	encodedPatch, err := json.Marshal(patch)
	if err != nil {
		return model.NurseRecord{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.NurseRecord{}, err
	}
	defer tx.Rollback()
	current, err := lockedNurseRecord(ctx, tx, projectID, resource, recordID, user)
	if err != nil {
		return model.NurseRecord{}, err
	}
	if current.Version != version {
		return model.NurseRecord{}, nurseworkstation.ErrConflict
	}
	if !containsNurseState(allowedCurrent, current.State) {
		return model.NurseRecord{}, nurseworkstation.ErrTransition
	}
	result, err := tx.ExecContext(ctx, `UPDATE nurse_workstation_records
		SET record_state=?, fields=JSON_MERGE_PATCH(fields, CAST(? AS JSON)), version=version+1
		WHERE project_id=? AND record_type=? AND record_id=? AND status='ACTIVE' AND version=?`,
		nextState, string(encodedPatch), projectID, resource, recordID, version)
	if err != nil {
		return model.NurseRecord{}, err
	}
	if err := requireNurseRowsAffected(result); err != nil {
		return model.NurseRecord{}, err
	}
	if resource == model.NurseResourceOrders && nextState == "EXECUTED" {
		executionFields := nurseExecutionFields(current.Fields, user, time.Now())
		encodedExecution, marshalErr := json.Marshal(executionFields)
		if marshalErr != nil {
			return model.NurseRecord{}, marshalErr
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO nurse_workstation_records(
			project_id, record_type, emg_seq, patient_id, visit_card, patient_name,
			business_no, occurred_at, record_state, fields, department_id, owner_user_id
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, projectID, model.NurseResourceExecutions,
			current.EmgSeq, current.PatientID, current.VstCad, current.PatientName,
			current.BusinessNo, time.Now(), "COMPLETED", encodedExecution, current.DepartmentID, user.ID); err != nil {
			return model.NurseRecord{}, err
		}
	}
	if err := writeNurseAudit(ctx, tx, user, event, resource, recordID, version+1, nextState); err != nil {
		return model.NurseRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.NurseRecord{}, err
	}
	return s.GetNurseRecord(ctx, projectID, resource, recordID, user)
}

// nurseExecutionFields 构建护士字段，并保持调用方约定的输入、输出和错误边界。
func nurseExecutionFields(orderFields map[string]any, user model.User, executedAt time.Time) map[string]any {
	result := make(map[string]any)
	for _, key := range []string{"orderNo", "orderName", "drugQuan", "zxdw", "frequName", "supplyName", "startTime", "bzxx", "typeRoot", "yzlx"} {
		if value, exists := orderFields[key]; exists {
			result[key] = value
		}
	}
	result["performanceTime"] = executedAt.Format("2006-01-02 15:04:05")
	result["performanceOperCode"] = user.EmployeeNo
	result["performanceOperName"] = storehelper.DisplayUserName(user)
	return result
}

// ListNurseDepartmentStatistics 查询护士部门统计，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListNurseDepartmentStatistics(ctx context.Context, projectID int64, user model.User, startDate, endDate string) ([]model.NurseDepartmentStatistic, error) {
	where := []string{"project_id=?"}
	args := []any{projectID}
	if scope, scopeArgs := storehelper.PatientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if startDate != "" {
		where = append(where, "emg_dat>=?")
		args = append(args, startDate+" 00:00:00")
	}
	if endDate != "" {
		where = append(where, "emg_dat<=?")
		args = append(args, endDate+" 23:59:59")
	}
	grade := "UPPER(COALESCE(NULLIF(classification,''), NULLIF(emg_dep_cod,'')))"
	query := `SELECT COALESCE(NULLIF(emg_fk_code,''),'UNKNOWN'), COALESCE(NULLIF(emg_fk_cod_name,''),'未设置'),
		SUM(CASE WHEN ` + grade + ` IN ('0','1','I','Ⅰ') THEN 1 ELSE 0 END),
		SUM(CASE WHEN ` + grade + ` IN ('2','II','Ⅱ') THEN 1 ELSE 0 END),
		SUM(CASE WHEN ` + grade + ` IN ('3','III','Ⅲ') THEN 1 ELSE 0 END),
		SUM(CASE WHEN ` + grade + ` IN ('4','4A','IVA','ⅣA') THEN 1 ELSE 0 END),
		SUM(CASE WHEN ` + grade + ` IN ('5','4B','IVB','ⅣB') THEN 1 ELSE 0 END), COUNT(*)
		FROM patients WHERE ` + strings.Join(where, " AND ") + ` GROUP BY emg_fk_code, emg_fk_cod_name ORDER BY emg_fk_cod_name`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.NurseDepartmentStatistic, 0)
	total := model.NurseDepartmentStatistic{FkName: "合计"}
	for rows.Next() {
		var item model.NurseDepartmentStatistic
		if err := rows.Scan(&item.FkCode, &item.FkName, &item.OneJNum, &item.TwoJNum, &item.ThreeJNum, &item.FourJNum, &item.FiveJNum, &item.SumNum); err != nil {
			return nil, err
		}
		total.OneJNum += item.OneJNum
		total.TwoJNum += item.TwoJNum
		total.ThreeJNum += item.ThreeJNum
		total.FourJNum += item.FourJNum
		total.FiveJNum += item.FiveJNum
		total.SumNum += item.SumNum
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(result) > 0 {
		result = append(result, total)
	}
	return result, nil
}

// nurseRecordWhere 执行护士记录筛选条件，并保持调用方约定的输入、输出和错误边界。
func nurseRecordWhere(projectID int64, user model.User, query model.NurseRecordQuery) ([]string, []any) {
	where := []string{"r.project_id=?", "r.record_type=?", "r.status='ACTIVE'"}
	args := []any{projectID, query.Resource}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if query.Condition != "" {
		value := "%" + query.Condition + "%"
		search := []string{"r.patient_name LIKE ?", "r.visit_card LIKE ?", "r.business_no LIKE ?"}
		args = append(args, value, value, value)
		switch query.Resource {
		case model.NurseResourceOrders:
			search = append(search, "JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.orderName')) LIKE ?")
			args = append(args, value)
		case model.NurseResourceCharges:
			search = append(search,
				"JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.fymc')) LIKE ?",
				"JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.xmmc')) LIKE ?",
				"JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.chargeName')) LIKE ?",
			)
			args = append(args, value, value, value)
		}
		where = append(where, "("+strings.Join(search, " OR ")+")")
	}
	if query.EmgSeq > 0 {
		where = append(where, "r.emg_seq=?")
		args = append(args, query.EmgSeq)
	}
	for _, filter := range []struct{ value, column string }{
		{query.VstCad, "r.visit_card"}, {query.PatientName, "r.patient_name"},
		{query.BusinessNo, "r.business_no"}, {query.State, "r.record_state"},
	} {
		if filter.value != "" {
			where = append(where, filter.column+" LIKE ?")
			args = append(args, "%"+filter.value+"%")
		}
	}
	if query.StartDate != "" {
		where = append(where, "r.occurred_at>=?")
		args = append(args, query.StartDate+" 00:00:00")
	}
	if query.EndDate != "" {
		where = append(where, "r.occurred_at<=?")
		args = append(args, query.EndDate+" 23:59:59")
	}
	if query.Resource == model.NurseResourceOrders && query.OrderType != "" {
		where = append(where, "JSON_UNQUOTE(JSON_EXTRACT(r.fields, '$.yzlx'))=?")
		args = append(args, query.OrderType)
	}
	return where, args
}

// scanNurseRecord 扫描并转换护士记录，并保持调用方约定的输入、输出和错误边界。
func scanNurseRecord(scanner nurseRecordScanner) (model.NurseRecord, error) {
	var record model.NurseRecord
	var fields []byte
	if err := scanner.Scan(&record.RecordID, &record.ProjectID, &record.Resource, &record.EmgSeq, &record.PatientID,
		&record.VstCad, &record.PatientName, &record.BusinessNo, &record.OccurredAt, &record.State, &fields,
		&record.DepartmentID, &record.OwnerUserID, &record.Version, &record.CreatedAt, &record.UpdatedAt); err != nil {
		return model.NurseRecord{}, err
	}
	if err := json.Unmarshal(fields, &record.Fields); err != nil {
		return model.NurseRecord{}, fmt.Errorf("decode nurse workstation fields: %w", err)
	}
	if record.Fields == nil {
		record.Fields = map[string]any{}
	}
	return record, nil
}

// lockedNurseRecord 执行护士记录，并保持调用方约定的输入、输出和错误边界。
func lockedNurseRecord(ctx context.Context, tx *sql.Tx, projectID int64, resource string, recordID int64, user model.User) (model.NurseRecord, error) {
	where := []string{"r.project_id=?", "r.record_type=?", "r.record_id=?", "r.status='ACTIVE'"}
	args := []any{projectID, resource, recordID}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	record, err := scanNurseRecord(tx.QueryRowContext(ctx, "SELECT "+nurseRecordSelect+" FROM nurse_workstation_records r WHERE "+strings.Join(where, " AND ")+" FOR UPDATE", args...))
	if errors.Is(err, sql.ErrNoRows) {
		return model.NurseRecord{}, nurseworkstation.ErrNotFound
	}
	return record, err
}

// requireNurseRowsAffected 校验并取得护士，并保持调用方约定的输入、输出和错误边界。
func requireNurseRowsAffected(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return nurseworkstation.ErrConflict
	}
	return nil
}

// containsNurseState 执行护士状态，并保持调用方约定的输入、输出和错误边界。
func containsNurseState(states []string, value string) bool {
	for _, state := range states {
		if state == value {
			return true
		}
	}
	return false
}

// writeNurseAudit 写入护士审计，并保持调用方约定的输入、输出和错误边界。
func writeNurseAudit(ctx context.Context, executor sqlExecutor, user model.User, event nurseworkstation.AuditEvent, resource string, recordID, version int64, state string) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return errors.New("nurse workstation audit metadata is required")
	}
	detail, err := json.Marshal(map[string]any{
		"message": event.Detail, "resource": resource, "recordId": recordID,
		"version": version, "state": state,
	})
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}
