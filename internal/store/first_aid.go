package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/model"
)

var ErrFirstAidFormCodeConflict = errors.New("first aid form code conflict")

func (s *Store) ListFirstAidDynamicForms(ctx context.Context, projectID int64) ([]model.FirstAidDynamicFormDocument, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT form_id, project_id, form_code, form_name, status,
		definition_json, version,
		DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
		FROM first_aid_dynamic_forms
		WHERE project_id=?
		ORDER BY update_time DESC, form_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	forms := make([]model.FirstAidDynamicFormDocument, 0)
	for rows.Next() {
		var form model.FirstAidDynamicFormDocument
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

func (s *Store) GetFirstAidDynamicForm(ctx context.Context, projectID int64, formID string) (model.FirstAidDynamicFormDocument, error) {
	var form model.FirstAidDynamicFormDocument
	err := s.db.QueryRowContext(ctx, `SELECT form_id, project_id, form_code, form_name, status,
		definition_json, version,
		DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
		FROM first_aid_dynamic_forms
		WHERE project_id=? AND form_id=?`, projectID, formID).Scan(
		&form.ID, &form.ProjectID, &form.Code, &form.Name, &form.Status,
		&form.Definition, &form.StorageVersion, &form.CreatedAt, &form.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return model.FirstAidDynamicFormDocument{}, ErrNotFound
	}
	return form, err
}

func (s *Store) SaveFirstAidDynamicForm(
	ctx context.Context,
	projectID int64,
	actorID int64,
	form model.FirstAidDynamicFormDocument,
) (model.FirstAidDynamicFormDocument, error) {
	var currentVersion int64
	err := s.db.QueryRowContext(ctx, `SELECT version FROM first_aid_dynamic_forms WHERE project_id=? AND form_id=?`, projectID, form.ID).Scan(&currentVersion)
	if errors.Is(err, sql.ErrNoRows) {
		if form.StorageVersion != 0 {
			return model.FirstAidDynamicFormDocument{}, ErrConflict
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO first_aid_dynamic_forms (
			form_id, project_id, form_code, form_name, status, definition_json,
			version, created_by, updated_by
		) VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			form.ID, projectID, form.Code, form.Name, form.Status, form.Definition, actorID, actorID)
		if err != nil {
			return model.FirstAidDynamicFormDocument{}, firstAidFormWriteError(err)
		}
		return s.GetFirstAidDynamicForm(ctx, projectID, form.ID)
	}
	if err != nil {
		return model.FirstAidDynamicFormDocument{}, err
	}
	if form.StorageVersion <= 0 || form.StorageVersion != currentVersion {
		return model.FirstAidDynamicFormDocument{}, ErrConflict
	}
	result, err := s.db.ExecContext(ctx, `UPDATE first_aid_dynamic_forms
		SET form_code=?, form_name=?, status=?, definition_json=?, version=version+1, updated_by=?
		WHERE project_id=? AND form_id=? AND version=?`,
		form.Code, form.Name, form.Status, form.Definition, actorID,
		projectID, form.ID, form.StorageVersion)
	if err != nil {
		return model.FirstAidDynamicFormDocument{}, firstAidFormWriteError(err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return model.FirstAidDynamicFormDocument{}, err
	}
	if affected == 0 {
		return model.FirstAidDynamicFormDocument{}, ErrConflict
	}
	return s.GetFirstAidDynamicForm(ctx, projectID, form.ID)
}

func (s *Store) DeleteFirstAidDynamicForm(ctx context.Context, projectID int64, formID string, version int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM first_aid_dynamic_forms WHERE project_id=? AND form_id=? AND version=?`, projectID, formID, version)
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
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM first_aid_dynamic_forms WHERE project_id=? AND form_id=?`, projectID, formID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return ErrConflict
}

func (s *Store) ListFirstAidDynamicFormRecords(
	ctx context.Context,
	projectID int64,
	query model.FirstAidDynamicFormRecordQuery,
) ([]model.FirstAidDynamicFormRecord, int64, error) {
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
	records := make([]model.FirstAidDynamicFormRecord, 0)
	for rows.Next() {
		record, err := scanFirstAidDynamicFormRecord(rows)
		if err != nil {
			return nil, 0, err
		}
		records = append(records, record)
	}
	return records, total, rows.Err()
}

func (s *Store) GetFirstAidDynamicFormRecord(ctx context.Context, projectID, recordID int64) (model.FirstAidDynamicFormRecord, error) {
	row := s.db.QueryRowContext(ctx, `SELECT record_id, project_id, form_id, form_code,
		subject_type, subject_id, values_json, status, version, created_by, updated_by,
		DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
		FROM first_aid_dynamic_form_records WHERE project_id=? AND record_id=?`, projectID, recordID)
	record, err := scanFirstAidDynamicFormRecord(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.FirstAidDynamicFormRecord{}, ErrNotFound
	}
	return record, err
}

func (s *Store) CreateFirstAidDynamicFormRecord(
	ctx context.Context,
	projectID int64,
	actorID int64,
	record model.FirstAidDynamicFormRecord,
) (model.FirstAidDynamicFormRecord, error) {
	var formCode string
	if err := s.db.QueryRowContext(ctx, `SELECT form_code FROM first_aid_dynamic_forms WHERE project_id=? AND form_id=? AND status='published'`, projectID, record.FormID).Scan(&formCode); errors.Is(err, sql.ErrNoRows) {
		return model.FirstAidDynamicFormRecord{}, ErrNotFound
	} else if err != nil {
		return model.FirstAidDynamicFormRecord{}, err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO first_aid_dynamic_form_records (
		project_id, form_id, form_code, subject_type, subject_id, values_json,
		status, version, created_by, updated_by
	) VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		projectID, record.FormID, formCode, record.SubjectType, record.SubjectID,
		record.Values, record.Status, actorID, actorID)
	if err != nil {
		return model.FirstAidDynamicFormRecord{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return model.FirstAidDynamicFormRecord{}, err
	}
	return s.GetFirstAidDynamicFormRecord(ctx, projectID, id)
}

func (s *Store) UpdateFirstAidDynamicFormRecord(
	ctx context.Context,
	projectID int64,
	actorID int64,
	recordID int64,
	record model.FirstAidDynamicFormRecord,
) (model.FirstAidDynamicFormRecord, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE first_aid_dynamic_form_records
		SET values_json=?, status=?, version=version+1, updated_by=?
		WHERE project_id=? AND record_id=? AND version=?`,
		record.Values, record.Status, actorID, projectID, recordID, record.Version)
	if err != nil {
		return model.FirstAidDynamicFormRecord{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return model.FirstAidDynamicFormRecord{}, err
	}
	if affected == 0 {
		if _, err := s.GetFirstAidDynamicFormRecord(ctx, projectID, recordID); errors.Is(err, ErrNotFound) {
			return model.FirstAidDynamicFormRecord{}, ErrNotFound
		}
		return model.FirstAidDynamicFormRecord{}, ErrConflict
	}
	return s.GetFirstAidDynamicFormRecord(ctx, projectID, recordID)
}

func (s *Store) DeleteFirstAidDynamicFormRecord(ctx context.Context, projectID, recordID, version int64) error {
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

func scanFirstAidDynamicFormRecord(row firstAidRecordScanner) (model.FirstAidDynamicFormRecord, error) {
	var record model.FirstAidDynamicFormRecord
	err := row.Scan(
		&record.ID, &record.ProjectID, &record.FormID, &record.FormCode,
		&record.SubjectType, &record.SubjectID, &record.Values, &record.Status,
		&record.Version, &record.CreatedBy, &record.UpdatedBy, &record.CreatedAt, &record.UpdatedAt,
	)
	return record, err
}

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
