// Package formsstore 是平台动态表单的持久化实现（动态表单平台化
// 第 1 步自 internal/firstaidstore 迁入），实现 forms.Repository，
// 数据落在独立库 emis_forms。表名沿用 first_aid_dynamic_forms /
// first_aid_dynamic_form_records 以便整表复制迁移、接口不变。
package formsstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/forms"
)

var ErrFormCodeConflict = forms.ErrFormCodeConflict

// ListDynamicForms 查询动态表单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDynamicForms(ctx context.Context) ([]forms.Document, error) {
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
	documents := make([]forms.Document, 0)
	for rows.Next() {
		var form forms.Document
		if err := rows.Scan(
			&form.ID, &form.ProjectID, &form.Code, &form.Name, &form.Status,
			&form.Definition, &form.StorageVersion, &form.CreatedAt, &form.UpdatedAt,
		); err != nil {
			return nil, err
		}
		documents = append(documents, form)
	}
	return documents, rows.Err()
}

// GetDynamicForm 读取动态表单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetDynamicForm(ctx context.Context, formID string) (forms.Document, error) {
	var form forms.Document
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
		return forms.Document{}, ErrNotFound
	}
	return form, err
}

// SaveDynamicForm 保存动态表单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) SaveDynamicForm(
	ctx context.Context,
	projectID int64,
	actorID int64,
	form forms.Document,
) (forms.Document, error) {
	var currentVersion int64
	err := s.db.QueryRowContext(ctx, `SELECT version FROM first_aid_dynamic_forms WHERE form_id=?`, form.ID).Scan(&currentVersion)
	if errors.Is(err, sql.ErrNoRows) {
		if form.StorageVersion != 0 {
			return forms.Document{}, ErrConflict
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO first_aid_dynamic_forms (
			form_id, project_id, form_code, form_name, status, definition_json,
			version, created_by, updated_by
		) VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			form.ID, projectID, form.Code, form.Name, form.Status, form.Definition, actorID, actorID)
		if err != nil {
			return forms.Document{}, formWriteError(err)
		}
		return s.GetDynamicForm(ctx, form.ID)
	}
	if err != nil {
		return forms.Document{}, err
	}
	if form.StorageVersion <= 0 || form.StorageVersion != currentVersion {
		return forms.Document{}, ErrConflict
	}
	result, err := s.db.ExecContext(ctx, `UPDATE first_aid_dynamic_forms
		SET form_code=?, form_name=?, status=?, definition_json=?, version=version+1, updated_by=?
		WHERE form_id=? AND version=?`,
		form.Code, form.Name, form.Status, form.Definition, actorID,
		form.ID, form.StorageVersion)
	if err != nil {
		return forms.Document{}, formWriteError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return forms.Document{}, err
	}
	if affected == 0 {
		return forms.Document{}, ErrConflict
	}
	return s.GetDynamicForm(ctx, form.ID)
}

// DeleteDynamicForm 删除动态表单，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteDynamicForm(ctx context.Context, formID string, version int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM first_aid_dynamic_forms WHERE form_id=? AND version=?`, formID, version)
	if err != nil {
		return formWriteError(err)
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

// ListDynamicFormRecords 查询动态表单记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDynamicFormRecords(
	ctx context.Context,
	projectID int64,
	query forms.RecordQuery,
) ([]forms.Record, int64, error) {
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
	records := make([]forms.Record, 0)
	for rows.Next() {
		record, err := scanDynamicFormRecord(rows)
		if err != nil {
			return nil, 0, err
		}
		records = append(records, record)
	}
	return records, total, rows.Err()
}

// GetDynamicFormRecord 读取动态表单记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetDynamicFormRecord(ctx context.Context, projectID, recordID int64) (forms.Record, error) {
	row := s.db.QueryRowContext(ctx, `SELECT record_id, project_id, form_id, form_code,
		subject_type, subject_id, values_json, status, version, created_by, updated_by,
		DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
		FROM first_aid_dynamic_form_records WHERE project_id=? AND record_id=?`, projectID, recordID)
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if err := campusctx.EnsureVisible(ctx, s.db, ErrNotFound, "first_aid_dynamic_form_records", campusID, narrowing,
		"project_id=? AND record_id=?", projectID, recordID); err != nil {
		return forms.Record{}, err
	}
	record, err := scanDynamicFormRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return forms.Record{}, ErrNotFound
	}
	return record, err
}

// CreateDynamicFormRecord 创建动态表单记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateDynamicFormRecord(
	ctx context.Context,
	projectID int64,
	actorID int64,
	record forms.Record,
) (forms.Record, error) {
	var formCode string
	if err := s.db.QueryRowContext(ctx, `SELECT form_code FROM first_aid_dynamic_forms WHERE form_id=? AND status='published'`, record.FormID).Scan(&formCode); errors.Is(err, sql.ErrNoRows) {
		return forms.Record{}, ErrNotFound
	} else if err != nil {
		return forms.Record{}, err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO first_aid_dynamic_form_records (
		project_id, form_id, form_code, subject_type, subject_id, values_json,
		status, version, created_by, updated_by
	) VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		projectID, record.FormID, formCode, record.SubjectType, record.SubjectID,
		record.Values, record.Status, actorID, actorID)
	if err != nil {
		return forms.Record{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return forms.Record{}, err
	}
	if err := campusctx.Stamp(ctx, s.db, "first_aid_dynamic_form_records",
		"record_id=? AND project_id=?", id, projectID); err != nil {
		return forms.Record{}, err
	}
	return s.GetDynamicFormRecord(ctx, projectID, id)
}

// UpdateDynamicFormRecord 更新动态表单记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateDynamicFormRecord(
	ctx context.Context,
	projectID int64,
	actorID int64,
	recordID int64,
	record forms.Record,
) (forms.Record, error) {
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if err := campusctx.EnsureVisible(ctx, s.db, ErrNotFound, "first_aid_dynamic_form_records", campusID, narrowing,
		"project_id=? AND record_id=?", projectID, recordID); err != nil {
		return forms.Record{}, err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE first_aid_dynamic_form_records
		SET values_json=?, status=?, version=version+1, updated_by=?
		WHERE project_id=? AND record_id=? AND version=?`,
		record.Values, record.Status, actorID, projectID, recordID, record.Version)
	if err != nil {
		return forms.Record{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return forms.Record{}, err
	}
	if affected == 0 {
		if _, err := s.GetDynamicFormRecord(ctx, projectID, recordID); errors.Is(err, ErrNotFound) {
			return forms.Record{}, ErrNotFound
		}
		return forms.Record{}, ErrConflict
	}
	return s.GetDynamicFormRecord(ctx, projectID, recordID)
}

// DeleteDynamicFormRecord 删除动态表单记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteDynamicFormRecord(ctx context.Context, projectID, recordID, version int64) error {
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
	if _, err := s.GetDynamicFormRecord(ctx, projectID, recordID); errors.Is(err, ErrNotFound) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return ErrConflict
}

type recordScanner interface {
	Scan(...any) error
}

// scanDynamicFormRecord 扫描并转换动态表单记录，并保持调用方约定的输入、输出和错误边界。
func scanDynamicFormRecord(row recordScanner) (forms.Record, error) {
	var record forms.Record
	err := row.Scan(
		&record.ID, &record.ProjectID, &record.FormID, &record.FormCode,
		&record.SubjectType, &record.SubjectID, &record.Values, &record.Status,
		&record.Version, &record.CreatedBy, &record.UpdatedBy, &record.CreatedAt, &record.UpdatedAt,
	)
	return record, err
}

// formWriteError 把表单编码重复和已发布表单被记录引用的 MySQL 错误转换为稳定业务错误。
func formWriteError(err error) error {
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
		return fmt.Errorf("%w: %s", ErrFormCodeConflict, mysqlError.Message)
	}
	if errors.As(err, &mysqlError) && mysqlError.Number == 1451 {
		return fmt.Errorf("%w: published form has records", ErrConflict)
	}
	return err
}
