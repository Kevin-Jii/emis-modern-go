// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：gradeforms.go
// 功能说明：负责评分表相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package documentstore

import (
	"bytes"
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var (
	ErrGradeformPatientMismatch    = errors.New("gradeform patient cannot be changed")
	ErrGradeformAssessmentMismatch = errors.New("gradeform assessment kind cannot be changed")
)

const gradeformSelect = `
g.record_id, g.project_id, g.form_type, g.emg_seq, g.fields,
	g.department_id, g.owner_user_id, g.version,
	DATE_FORMAT(g.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(g.update_time, '%Y-%m-%d %H:%i:%s')`

type gradeformScanner interface{ Scan(...any) error }

// ListGradeforms 查询评分表，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListGradeforms(ctx context.Context, projectID int64, user model.User, query model.GradeformQuery) (model.GradeformPage, error) {
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 20
	}
	if query.PageSize > 100 {
		query.PageSize = 100
	}
	where, args := gradeformWhere(projectID, user, query)
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM gradeform_records g WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.GradeformPage{}, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+gradeformSelect+" FROM gradeform_records g WHERE "+whereSQL+" ORDER BY g.create_time DESC, g.record_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.GradeformPage{}, err
	}
	defer rows.Close()
	records := make([]model.GradeformRecord, 0)
	for rows.Next() {
		record, scanErr := scanGradeform(rows)
		if scanErr != nil {
			return model.GradeformPage{}, scanErr
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return model.GradeformPage{}, err
	}
	return model.GradeformPage{Rows: records, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// GetGradeform 读取评分表，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetGradeform(ctx context.Context, projectID int64, formType string, recordID int64, user model.User) (model.GradeformRecord, error) {
	where := []string{"g.project_id=?", "g.form_type=?", "g.record_id=?", "g.status='ACTIVE'"}
	args := []any{projectID, formType, recordID}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "g"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	record, err := scanGradeform(s.db.QueryRowContext(ctx, "SELECT "+gradeformSelect+" FROM gradeform_records g WHERE "+strings.Join(where, " AND "), args...))
	if errors.Is(err, sql.ErrNoRows) {
		return model.GradeformRecord{}, ErrNotFound
	}
	return record, err
}

// CreateGradeformAudited 创建评分表；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreateGradeformAudited(ctx context.Context, projectID int64, formType string, user model.User, input model.GradeformInput, event model.GradeformAuditEvent) (model.GradeformRecord, error) {
	if err := model.ValidateGradeformInput(formType, input, true); err != nil {
		return model.GradeformRecord{}, err
	}
	fields, err := json.Marshal(input.Fields)
	if err != nil {
		return model.GradeformRecord{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.GradeformRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()
	departmentID, err := visibleGradeformPatientDepartment(ctx, tx, projectID, input.EmgSeq, user)
	if err != nil {
		return model.GradeformRecord{}, err
	}
	if departmentID == 0 {
		departmentID, err = projectDepartmentID(ctx, tx, projectID, user.DeptID)
		if err != nil {
			return model.GradeformRecord{}, err
		}
	}
	if !authz.CanAccessRow(user, projectID, departmentID, user.ID) {
		return model.GradeformRecord{}, ErrAccessDenied
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO gradeform_records(
		project_id, form_type, emg_seq, fields, department_id, owner_user_id
	) VALUES(?,?,?,?,?,?)`, projectID, formType, input.EmgSeq, fields, departmentID, user.ID)
	if err != nil {
		return model.GradeformRecord{}, err
	}
	recordID, err := result.LastInsertId()
	if err != nil {
		return model.GradeformRecord{}, err
	}
	if err := writeGradeformAudit(ctx, tx, user, event, projectID, formType, recordID, input.EmgSeq, 1); err != nil {
		return model.GradeformRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.GradeformRecord{}, err
	}
	return s.GetGradeform(ctx, projectID, formType, recordID, user)
}

// UpdateGradeformAudited 更新评分表；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateGradeformAudited(ctx context.Context, projectID int64, formType string, recordID int64, user model.User, input model.GradeformInput, event model.GradeformAuditEvent) (model.GradeformRecord, error) {
	if err := model.ValidateGradeformInput(formType, input, false); err != nil {
		return model.GradeformRecord{}, err
	}
	fields, err := json.Marshal(input.Fields)
	if err != nil {
		return model.GradeformRecord{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.GradeformRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockedGradeform(ctx, tx, projectID, formType, recordID, user)
	if err != nil {
		return model.GradeformRecord{}, err
	}
	if current.Version != input.Version {
		return model.GradeformRecord{}, ErrConflict
	}
	if current.EmgSeq != input.EmgSeq {
		return model.GradeformRecord{}, ErrGradeformPatientMismatch
	}
	if gradeformAssessmentKindChanged(formType, current.Fields, input.Fields) {
		return model.GradeformRecord{}, ErrGradeformAssessmentMismatch
	}
	result, err := tx.ExecContext(ctx, `UPDATE gradeform_records
		SET fields=?, version=version+1
		WHERE project_id=? AND form_type=? AND record_id=? AND status='ACTIVE' AND version=?`,
		fields, projectID, formType, recordID, input.Version)
	if err != nil {
		return model.GradeformRecord{}, err
	}
	if err := requireGradeformRowsAffected(result); err != nil {
		return model.GradeformRecord{}, err
	}
	if err := writeGradeformAudit(ctx, tx, user, event, projectID, formType, recordID, current.EmgSeq, input.Version+1); err != nil {
		return model.GradeformRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.GradeformRecord{}, err
	}
	return s.GetGradeform(ctx, projectID, formType, recordID, user)
}

// DeleteGradeformAudited 删除评分表；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeleteGradeformAudited(ctx context.Context, projectID int64, formType string, recordID, version int64, user model.User, event model.GradeformAuditEvent) error {
	if version <= 0 {
		return errors.New("version must be positive")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockedGradeform(ctx, tx, projectID, formType, recordID, user)
	if err != nil {
		return err
	}
	if current.Version != version {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE gradeform_records
		SET status='DELETED', version=version+1
		WHERE project_id=? AND form_type=? AND record_id=? AND status='ACTIVE' AND version=?`,
		projectID, formType, recordID, version)
	if err != nil {
		return err
	}
	if err := requireGradeformRowsAffected(result); err != nil {
		return err
	}
	if err := writeGradeformAudit(ctx, tx, user, event, projectID, formType, recordID, current.EmgSeq, version+1); err != nil {
		return err
	}
	return tx.Commit()
}

// gradeformWhere 执行评分表筛选条件，并保持调用方约定的输入、输出和错误边界。
func gradeformWhere(projectID int64, user model.User, query model.GradeformQuery) ([]string, []any) {
	where := []string{"g.project_id=?", "g.form_type=?", "g.status='ACTIVE'"}
	args := []any{projectID, query.FormType}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "g"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if query.EmgSeq > 0 {
		where = append(where, "g.emg_seq=?")
		args = append(args, query.EmgSeq)
	}
	if query.FormType == model.GradeformSysAssess {
		if query.AssessmentKind != "" {
			where = append(where, "JSON_UNQUOTE(JSON_EXTRACT(g.fields, '$.assessmentKind'))=?")
			args = append(args, query.AssessmentKind)
		} else {
			where = append(where, "(JSON_EXTRACT(g.fields, '$.assessmentKind') IS NULL OR JSON_UNQUOTE(JSON_EXTRACT(g.fields, '$.assessmentKind'))=?)")
			args = append(args, "daily-system-assessment")
		}
	}
	return where, args
}

// scanGradeform 扫描并转换评分表，并保持调用方约定的输入、输出和错误边界。
func scanGradeform(scanner gradeformScanner) (model.GradeformRecord, error) {
	var record model.GradeformRecord
	var fields []byte
	if err := scanner.Scan(&record.RecordID, &record.ProjectID, &record.FormType, &record.EmgSeq,
		&fields, &record.DepartmentID, &record.OwnerUserID, &record.Version,
		&record.CreatedAt, &record.UpdatedAt); err != nil {
		return model.GradeformRecord{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(fields))
	decoder.UseNumber()
	if err := decoder.Decode(&record.Fields); err != nil {
		return model.GradeformRecord{}, fmt.Errorf("decode gradeform fields: %w", err)
	}
	if record.Fields == nil {
		record.Fields = map[string]any{}
	}
	return record, nil
}

// lockedGradeform 执行评分表，并保持调用方约定的输入、输出和错误边界。
func lockedGradeform(ctx context.Context, tx *sql.Tx, projectID int64, formType string, recordID int64, user model.User) (model.GradeformRecord, error) {
	where := []string{"g.project_id=?", "g.form_type=?", "g.record_id=?", "g.status='ACTIVE'"}
	args := []any{projectID, formType, recordID}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "g"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	record, err := scanGradeform(tx.QueryRowContext(ctx, "SELECT "+gradeformSelect+" FROM gradeform_records g WHERE "+strings.Join(where, " AND ")+" FOR UPDATE", args...))
	if errors.Is(err, sql.ErrNoRows) {
		return model.GradeformRecord{}, ErrNotFound
	}
	return record, err
}

// visibleGradeformPatientDepartment 执行可见评分表患者部门，并保持调用方约定的输入、输出和错误边界。
func visibleGradeformPatientDepartment(ctx context.Context, executor sqlExecutor, projectID, emgSeq int64, user model.User) (int64, error) {
	where := []string{"p.project_id=?", "p.emg_seq=?"}
	args := []any{projectID, emgSeq}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "p"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	var departmentID int64
	err := executor.QueryRowContext(ctx, "SELECT p.department_id FROM patients p WHERE "+strings.Join(where, " AND "), args...).Scan(&departmentID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return departmentID, err
}

// requireGradeformRowsAffected 校验并取得评分表，并保持调用方约定的输入、输出和错误边界。
func requireGradeformRowsAffected(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrConflict
	}
	return nil
}

// gradeformAssessmentKindChanged 执行评分表评估，并保持调用方约定的输入、输出和错误边界。
func gradeformAssessmentKindChanged(formType string, currentFields, nextFields map[string]any) bool {
	if formType != model.GradeformSysAssess {
		return false
	}
	current, _ := currentFields["assessmentKind"].(string)
	next, _ := nextFields["assessmentKind"].(string)
	if current == "" {
		return next != "" && next != "daily-system-assessment"
	}
	return current != next
}

// writeGradeformAudit 写入评分表审计，并保持调用方约定的输入、输出和错误边界。
func writeGradeformAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.GradeformAuditEvent, projectID int64, formType string, recordID, emgSeq, version int64) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return errors.New("gradeforms audit metadata is required")
	}
	detail, err := json.Marshal(map[string]any{
		"message": event.Detail, "projectId": projectID, "formType": formType,
		"recordId": recordID, "emgSeq": emgSeq, "version": version,
	})
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}
