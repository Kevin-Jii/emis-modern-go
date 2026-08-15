package aestheticstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"emis-unified-go/internal/aesthetic"
)

func (s *Store) PreviewImport(ctx context.Context, actor aesthetic.Actor, input aesthetic.ImportJobInput) (aesthetic.ImportJob, error) {
	importType, supported := normalizeImportType(input.ImportType)
	if err := validateActor(actor); err != nil || !supported || strings.TrimSpace(input.FileName) == "" || strings.TrimSpace(input.ObjectKey) == "" || !isDigest(input.Checksum) || len(input.Rows) == 0 {
		return aesthetic.ImportJob{}, aesthetic.ErrInvalidInput
	}

	rows, failed, err := validateImportRows(importType, input.Rows)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	defer tx.Rollback()
	if err := validateImportReferences(ctx, tx, actor.ProjectID, importType, rows); err != nil {
		return aesthetic.ImportJob{}, err
	}
	failed = countImportFailures(rows)
	total := int64(len(rows))

	hash, err := requestHash(input)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	checkpoint, err := json.Marshal(map[string]any{
		"fileId":      input.FileID,
		"objectKey":   input.ObjectKey,
		"requestHash": hash,
	})
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	now := s.now()
	previewKey := "preview:" + newEventID()
	operation := "IMPORT_" + importType
	result, err := tx.ExecContext(ctx, `
		INSERT INTO import_jobs(project_id,operation_type,idempotency_key,source_type,source_file_name,source_digest,status,total_rows,processed_rows,succeeded_rows,failed_rows,checkpoint_json,error_summary,previewed_at,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,'PENDING',?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, operation, previewKey, importType, strings.TrimSpace(input.FileName), strings.ToLower(input.Checksum), total, total, total-failed, failed, checkpoint, importErrorSummary(failed), now, actor.UserID, actor.UserID, now, now)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	importID, _ := result.LastInsertId()
	for _, row := range rows {
		status, errorCode, errorMessage := "VALID", "", ""
		if row.issue != nil {
			status, errorCode, errorMessage = row.issue.status, row.issue.code, row.issue.message
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO import_job_rows(project_id,import_job_id,`+"`row_number`"+`,raw_json,validation_status,error_code,error_message,version,created_at)
			VALUES(?,?,?,?,?,?,?,1,?)`, actor.ProjectID, importID, row.number, row.raw, status, errorCode, errorMessage, now); err != nil {
			return aesthetic.ImportJob{}, err
		}
	}
	value := aesthetic.ImportJob{
		ID:            importID,
		ProjectID:     actor.ProjectID,
		ImportType:    importType,
		FileName:      strings.TrimSpace(input.FileName),
		ObjectKey:     input.ObjectKey,
		Checksum:      strings.ToLower(input.Checksum),
		Status:        "PENDING",
		TotalRows:     total,
		SucceededRows: total - failed,
		FailedRows:    failed,
		ErrorSummary:  importErrorSummary(failed),
		Version:       1,
	}
	if err := s.writeChange(ctx, tx, actor, "import_job", importID, "previewed", nil, value); err != nil {
		return aesthetic.ImportJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.ImportJob{}, err
	}
	return value, nil
}

func (s *Store) CommitImport(ctx context.Context, actor aesthetic.Actor, importID, version int64, idempotencyKey string) (aesthetic.ImportJob, error) {
	if err := validateActor(actor); err != nil || importID <= 0 || version <= 0 {
		return aesthetic.ImportJob{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.RequireIdempotencyKey(idempotencyKey); err != nil {
		return aesthetic.ImportJob{}, err
	}
	hash, err := requestHash(map[string]int64{"importJobId": importID, "version": version})
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	defer tx.Rollback()

	if existing, existingHash, found, err := findCommittedImport(ctx, tx, actor.ProjectID, idempotencyKey); err != nil {
		return aesthetic.ImportJob{}, err
	} else if found {
		if existing.ID != importID || existingHash != hash {
			return aesthetic.ImportJob{}, aesthetic.ErrIdempotencyConflict
		}
		existing.IdempotentReplay = true
		return existing, nil
	}

	before, err := loadImportForUpdate(ctx, tx, actor.ProjectID, importID)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	if before.Version != version {
		return aesthetic.ImportJob{}, aesthetic.ErrVersionConflict
	}
	if before.Status != "PENDING" {
		return aesthetic.ImportJob{}, aesthetic.ErrInvalidTransition
	}
	if before.FailedRows > 0 {
		return aesthetic.ImportJob{}, aesthetic.ErrConflict
	}
	if before.TotalRows <= 0 {
		return aesthetic.ImportJob{}, fmt.Errorf("%w: import contains no previewed rows", aesthetic.ErrConflict)
	}
	importType, supported := normalizeImportType(before.ImportType)
	if !supported {
		return aesthetic.ImportJob{}, aesthetic.ErrInvalidInput
	}
	inputRows, err := loadImportRowsForCommit(ctx, tx, actor.ProjectID, importID)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	if int64(len(inputRows)) != before.TotalRows {
		return aesthetic.ImportJob{}, fmt.Errorf("%w: import row count changed after preview", aesthetic.ErrConflict)
	}
	rows, failed, err := validateImportRows(importType, inputRows)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	if err := validateImportReferences(ctx, tx, actor.ProjectID, importType, rows); err != nil {
		return aesthetic.ImportJob{}, err
	}
	if failed = countImportFailures(rows); failed > 0 {
		return aesthetic.ImportJob{}, fmt.Errorf("%w: import data no longer passes validation", aesthetic.ErrConflict)
	}

	now := s.now()
	if err := s.applyImportRows(ctx, tx, actor, importID, importType, rows, now); err != nil {
		return aesthetic.ImportJob{}, err
	}
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE import_jobs
		SET status='COMPLETED',processed_rows=total_rows,succeeded_rows=total_rows,failed_rows=0,
			commit_idempotency_key=?,commit_request_hash=?,committed_at=?,completed_at=?,version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND import_job_id=? AND status='PENDING' AND version=?`, idempotencyKey, hash, now, now, actor.UserID, now, actor.ProjectID, importID, version)); err != nil {
		if isDuplicate(err) {
			return aesthetic.ImportJob{}, aesthetic.ErrIdempotencyConflict
		}
		return aesthetic.ImportJob{}, err
	}
	after := before
	after.Status = "COMPLETED"
	after.SucceededRows = after.TotalRows
	after.FailedRows = 0
	after.Version++
	after.CompletedAt = &now
	if err := s.writeChange(ctx, tx, actor, "import_job", importID, "committed", before, after); err != nil {
		return aesthetic.ImportJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.ImportJob{}, err
	}
	return after, nil
}

func (s *Store) ListImportErrors(ctx context.Context, projectID, importID int64, query aesthetic.PageQuery) (aesthetic.Page, error) {
	if projectID <= 0 || importID <= 0 {
		return aesthetic.Page{}, aesthetic.ErrInvalidInput
	}
	if query.Page <= 0 {
		query.Page = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 20
	}
	if query.PageSize > 1000 {
		query.PageSize = 1000
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM import_jobs WHERE project_id=? AND import_job_id=?`, projectID, importID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return aesthetic.Page{}, aesthetic.ErrNotFound
	} else if err != nil {
		return aesthetic.Page{}, err
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM import_job_rows WHERE project_id=? AND import_job_id=? AND validation_status<>'VALID'`, projectID, importID).Scan(&total); err != nil {
		return aesthetic.Page{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+"`row_number`"+`,raw_json,error_code,error_message
		FROM import_job_rows
		WHERE project_id=? AND import_job_id=? AND validation_status<>'VALID'
		ORDER BY `+"`row_number`"+`
		LIMIT ? OFFSET ?`, projectID, importID, query.PageSize, (query.Page-1)*query.PageSize)
	if err != nil {
		return aesthetic.Page{}, err
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	for rows.Next() {
		var rowNumber int64
		var raw []byte
		var code, message string
		if err := rows.Scan(&rowNumber, &raw, &code, &message); err != nil {
			return aesthetic.Page{}, err
		}
		var data map[string]any
		if err := json.Unmarshal(raw, &data); err != nil {
			return aesthetic.Page{}, err
		}
		items = append(items, map[string]any{"rowNumber": rowNumber, "data": data, "errorCode": code, "errorMessage": message})
	}
	if err := rows.Err(); err != nil {
		return aesthetic.Page{}, err
	}
	return aesthetic.Page{Items: items, Total: total, Page: query.Page, PageSize: query.PageSize}, nil
}

func loadImportForUpdate(ctx context.Context, tx *sql.Tx, projectID, importID int64) (aesthetic.ImportJob, error) {
	var value aesthetic.ImportJob
	var completedAt sql.NullTime
	err := tx.QueryRowContext(ctx, `
		SELECT import_job_id,project_id,source_type,source_file_name,source_digest,status,total_rows,succeeded_rows,failed_rows,error_summary,version,completed_at
		FROM import_jobs WHERE project_id=? AND import_job_id=? FOR UPDATE`, projectID, importID).Scan(&value.ID, &value.ProjectID, &value.ImportType, &value.FileName, &value.Checksum, &value.Status, &value.TotalRows, &value.SucceededRows, &value.FailedRows, &value.ErrorSummary, &value.Version, &completedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ImportJob{}, aesthetic.ErrNotFound
	}
	if completedAt.Valid {
		value.CompletedAt = &completedAt.Time
	}
	return value, err
}

func findCommittedImport(ctx context.Context, queryer rowQueryer, projectID int64, key string) (aesthetic.ImportJob, string, bool, error) {
	var value aesthetic.ImportJob
	var hash string
	var completedAt sql.NullTime
	err := queryer.QueryRowContext(ctx, `
		SELECT import_job_id,project_id,source_type,source_file_name,source_digest,status,total_rows,succeeded_rows,failed_rows,error_summary,version,completed_at,commit_request_hash
		FROM import_jobs WHERE project_id=? AND commit_idempotency_key=?`, projectID, key).Scan(&value.ID, &value.ProjectID, &value.ImportType, &value.FileName, &value.Checksum, &value.Status, &value.TotalRows, &value.SucceededRows, &value.FailedRows, &value.ErrorSummary, &value.Version, &completedAt, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ImportJob{}, "", false, nil
	}
	if err != nil {
		return aesthetic.ImportJob{}, "", false, err
	}
	if completedAt.Valid {
		value.CompletedAt = &completedAt.Time
	}
	return value, hash, true, nil
}

func importErrorSummary(failed int64) string {
	if failed == 0 {
		return ""
	}
	return fmt.Sprintf("%d row(s) failed validation", failed)
}

func countImportFailures(rows []importValidatedRow) int64 {
	var failed int64
	for index := range rows {
		if rows[index].issue != nil {
			failed++
		}
	}
	return failed
}

func loadImportRowsForCommit(ctx context.Context, tx *sql.Tx, projectID, importID int64) ([]aesthetic.ImportRowInput, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT `+"`row_number`"+`,raw_json
		FROM import_job_rows
		WHERE project_id=? AND import_job_id=? AND validation_status='VALID'
		ORDER BY `+"`row_number`"+` FOR UPDATE`, projectID, importID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]aesthetic.ImportRowInput, 0)
	for rows.Next() {
		var item aesthetic.ImportRowInput
		var raw []byte
		if err := rows.Scan(&item.RowNumber, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &item.Data); err != nil {
			return nil, fmt.Errorf("decode import row %d: %w", item.RowNumber, err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
