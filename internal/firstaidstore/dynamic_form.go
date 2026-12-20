// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：first_aid.go
// 功能说明：负责院前急救相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package firstaidstore

// Deprecated: 动态表单已平台化（internal/formsstore，独立库
// emis_forms）。本文件保留至数据迁移完成以便回滚，勿新增引用。

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/firstaid"
)

var ErrFirstAidFormCodeConflict = firstaid.ErrFormCodeConflict

// ListFirstAidDynamicForms 查询院前急救动态表单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListFirstAidDynamicForms(ctx context.Context) ([]firstaid.FirstAidDynamicFormDocument, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT form_id, project_id, form_code, form_name, status,
		definition_json, version,
		DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
		FROM first_aid_dynamic_forms
		ORDER BY update_time DESC, form_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	forms := make([]firstaid.FirstAidDynamicFormDocument, 0)
	for rows.Next() {
		var form firstaid.FirstAidDynamicFormDocument
		if err := rows.Scan(
			&form.ID, &form.ProjectID, &form.Code, &form.Name, &form.Status,
			&form.Definition, &form.StorageVersion, &form.CreatedAt, &form.UpdatedAt,
		); err != nil {
			return nil, err
		}
		forms = append(forms, form)
	}
	return forms, rows.Err()
}

// GetFirstAidDynamicForm 读取院前急救动态表单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetFirstAidDynamicForm(ctx context.Context, formID string) (firstaid.FirstAidDynamicFormDocument, error) {
	var form firstaid.FirstAidDynamicFormDocument
	err := s.db.QueryRowContext(ctx, `SELECT form_id, project_id, form_code, form_name, status,
		definition_json, version,
		DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
		FROM first_aid_dynamic_forms
		WHERE form_id=?`, formID).Scan(
		&form.ID, &form.ProjectID, &form.Code, &form.Name, &form.Status,
		&form.Definition, &form.StorageVersion, &form.CreatedAt, &form.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return firstaid.FirstAidDynamicFormDocument{}, ErrNotFound
	}
	return form, err
}

// SaveFirstAidDynamicForm 保存院前急救动态表单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) SaveFirstAidDynamicForm(
	ctx context.Context,
	projectID int64,
	actorID int64,
	form firstaid.FirstAidDynamicFormDocument,
) (firstaid.FirstAidDynamicFormDocument, error) {
	var currentVersion int64
	err := s.db.QueryRowContext(ctx, `SELECT version FROM first_aid_dynamic_forms WHERE form_id=?`, form.ID).Scan(&currentVersion)
	if errors.Is(err, sql.ErrNoRows) {
		if form.StorageVersion != 0 {
			return firstaid.FirstAidDynamicFormDocument{}, ErrConflict
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO first_aid_dynamic_forms (
			form_id, project_id, form_code, form_name, status, definition_json,
			version, created_by, updated_by
		) VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			form.ID, projectID, form.Code, form.Name, form.Status, form.Definition, actorID, actorID)
		if err != nil {
			return firstaid.FirstAidDynamicFormDocument{}, firstAidFormWriteError(err)
		}
		return s.GetFirstAidDynamicForm(ctx, form.ID)
	}
	if err != nil {
		return firstaid.FirstAidDynamicFormDocument{}, err
	}
	if form.StorageVersion <= 0 || form.StorageVersion != currentVersion {
		return firstaid.FirstAidDynamicFormDocument{}, ErrConflict
	}
	result, err := s.db.ExecContext(ctx, `UPDATE first_aid_dynamic_forms
		SET form_code=?, form_name=?, status=?, definition_json=?, version=version+1, updated_by=?
		WHERE form_id=? AND version=?`,
		form.Code, form.Name, form.Status, form.Definition, actorID,
		form.ID, form.StorageVersion)
	if err != nil {
		return firstaid.FirstAidDynamicFormDocument{}, firstAidFormWriteError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return firstaid.FirstAidDynamicFormDocument{}, err
	}
	if affected == 0 {
		return firstaid.FirstAidDynamicFormDocument{}, ErrConflict
	}
	return s.GetFirstAidDynamicForm(ctx, form.ID)
}

// DeleteFirstAidDynamicForm 删除院前急救动态表单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteFirstAidDynamicForm(ctx context.Context, formID string, version int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM first_aid_dynamic_forms WHERE form_id=? AND version=?`, formID, version)
	if err != nil {
		return firstAidFormWriteError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM first_aid_dynamic_forms WHERE form_id=?`, formID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return ErrConflict
}

// ListFirstAidDynamicFormRecords 查询院前急救动态表单记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListFirstAidDynamicFormRecords(
	ctx context.Context,
	projectID int64,
	query firstaid.FirstAidDynamicFormRecordQuery,
) ([]firstaid.FirstAidDynamicFormRecord, int64, error) {
	where := []string{"project_id=?"}
	args := []any{projectID}
	if query.FormCode != "" {
		where = append(where, "form_code=?")
		args = append(args, query.FormCode)
	}
	if query.SubjectType != "" {
		where = append(where, "subject_type=?")
		args = append(args, query.SubjectType)
	}
	if query.SubjectID != "" {
		where = append(where, "subject_id=?")
		args = append(args, query.SubjectID)
	}
	// 三期：records 无 user 上下文，汇总声明不放行（campusctx.FilterWithoutUser）。
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	campusctx.AppendWhere(ctx, s.db, "first_aid_dynamic_form_records", "", campusID, narrowing, &where, &args)
	clause := strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM first_aid_dynamic_form_records WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (query.PageNum - 1) * query.PageSize
	rows, err := s.db.QueryContext(ctx, `SELECT record_id, project_id, form_id, form_code,
		subject_type, subject_id, values_json, status, version, created_by, updated_by,
		DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
		FROM first_aid_dynamic_form_records WHERE `+clause+`
		ORDER BY update_time DESC, record_id DESC LIMIT ? OFFSET ?`, append(args, query.PageSize, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	records := make([]firstaid.FirstAidDynamicFormRecord, 0)
	for rows.Next() {
		record, err := scanFirstAidDynamicFormRecord(rows)
		if err != nil {
			return nil, 0, err
		}
		records = append(records, record)
	}
	return records, total, rows.Err()
}

// GetFirstAidDynamicFormRecord 读取院前急救动态表单记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetFirstAidDynamicFormRecord(ctx context.Context, projectID, recordID int64) (firstaid.FirstAidDynamicFormRecord, error) {
	row := s.db.QueryRowContext(ctx, `SELECT record_id, project_id, form_id, form_code,
		subject_type, subject_id, values_json, status, version, created_by, updated_by,
		DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
		FROM first_aid_dynamic_form_records WHERE project_id=? AND record_id=?`, projectID, recordID)
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if err := campusctx.EnsureVisible(ctx, s.db, ErrNotFound, "first_aid_dynamic_form_records", campusID, narrowing,
		"project_id=? AND record_id=?", projectID, recordID); err != nil {
		return firstaid.FirstAidDynamicFormRecord{}, err
	}
	record, err := scanFirstAidDynamicFormRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return firstaid.FirstAidDynamicFormRecord{}, ErrNotFound
	}
	return record, err
}

// CreateFirstAidDynamicFormRecord 创建院前急救动态表单记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateFirstAidDynamicFormRecord(
	ctx context.Context,
	projectID int64,
	actorID int64,
	record firstaid.FirstAidDynamicFormRecord,
) (firstaid.FirstAidDynamicFormRecord, error) {
	var formCode string
	if err := s.db.QueryRowContext(ctx, `SELECT form_code FROM first_aid_dynamic_forms WHERE form_id=? AND status='published'`, record.FormID).Scan(&formCode); errors.Is(err, sql.ErrNoRows) {
		return firstaid.FirstAidDynamicFormRecord{}, ErrNotFound
	} else if err != nil {
		return firstaid.FirstAidDynamicFormRecord{}, err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO first_aid_dynamic_form_records (
		project_id, form_id, form_code, subject_type, subject_id, values_json,
		status, version, created_by, updated_by
	) VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		projectID, record.FormID, formCode, record.SubjectType, record.SubjectID,
		record.Values, record.Status, actorID, actorID)
	if err != nil {
		return firstaid.FirstAidDynamicFormRecord{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return firstaid.FirstAidDynamicFormRecord{}, err
	}
	if err := campusctx.Stamp(ctx, s.db, "first_aid_dynamic_form_records",
		"record_id=? AND project_id=?", id, projectID); err != nil {
		return firstaid.FirstAidDynamicFormRecord{}, err
	}
	return s.GetFirstAidDynamicFormRecord(ctx, projectID, id)
}

// UpdateFirstAidDynamicFormRecord 更新院前急救动态表单记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateFirstAidDynamicFormRecord(
	ctx context.Context,
	projectID int64,
	actorID int64,
	recordID int64,
	record firstaid.FirstAidDynamicFormRecord,
) (firstaid.FirstAidDynamicFormRecord, error) {
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if err := campusctx.EnsureVisible(ctx, s.db, ErrNotFound, "first_aid_dynamic_form_records", campusID, narrowing,
		"project_id=? AND record_id=?", projectID, recordID); err != nil {
		return firstaid.FirstAidDynamicFormRecord{}, err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE first_aid_dynamic_form_records
		SET values_json=?, status=?, version=version+1, updated_by=?
		WHERE project_id=? AND record_id=? AND version=?`,
		record.Values, record.Status, actorID, projectID, recordID, record.Version)
	if err != nil {
		return firstaid.FirstAidDynamicFormRecord{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return firstaid.FirstAidDynamicFormRecord{}, err
	}
	if affected == 0 {
		if _, err := s.GetFirstAidDynamicFormRecord(ctx, projectID, recordID); errors.Is(err, ErrNotFound) {
			return firstaid.FirstAidDynamicFormRecord{}, ErrNotFound
		}
		return firstaid.FirstAidDynamicFormRecord{}, ErrConflict
	}
	return s.GetFirstAidDynamicFormRecord(ctx, projectID, recordID)
}

// DeleteFirstAidDynamicFormRecord 删除院前急救动态表单记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteFirstAidDynamicFormRecord(ctx context.Context, projectID, recordID, version int64) error {
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if err := campusctx.EnsureVisible(ctx, s.db, ErrNotFound, "first_aid_dynamic_form_records", campusID, narrowing,
		"project_id=? AND record_id=?", projectID, recordID); err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM first_aid_dynamic_form_records WHERE project_id=? AND record_id=? AND version=?`, projectID, recordID, version)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected > 0 {
		return nil
	}
	if _, err := s.GetFirstAidDynamicFormRecord(ctx, projectID, recordID); errors.Is(err, ErrNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return ErrConflict
}

type firstAidRecordScanner interface {
	Scan(...any) error
}

// scanFirstAidDynamicFormRecord 扫描并转换院前急救动态表单记录，并保持调用方约定的输入、输出和错误边界。
func scanFirstAidDynamicFormRecord(row firstAidRecordScanner) (firstaid.FirstAidDynamicFormRecord, error) {
	var record firstaid.FirstAidDynamicFormRecord
	err := row.Scan(
		&record.ID, &record.ProjectID, &record.FormID, &record.FormCode,
		&record.SubjectType, &record.SubjectID, &record.Values, &record.Status,
		&record.Version, &record.CreatedBy, &record.UpdatedBy, &record.CreatedAt, &record.UpdatedAt,
	)
	return record, err
}

// firstAidFormWriteError 把表单编码重复和已发布表单被记录引用的 MySQL 错误转换为稳定业务错误。
func firstAidFormWriteError(err error) error {
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
		return fmt.Errorf("%w: %s", ErrFirstAidFormCodeConflict, mysqlError.Message)
	}
	if errors.As(err, &mysqlError) && mysqlError.Number == 1451 {
		return fmt.Errorf("%w: published form has records", ErrConflict)
	}
	return err
}
