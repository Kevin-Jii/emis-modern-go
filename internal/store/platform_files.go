package store

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/platformfiles"
	"emis-unified-go/internal/storehelper"
	"errors"
	"strings"
)

func (s *Store) CreatePlatformFileIntent(ctx context.Context, file platformfiles.File) (platformfiles.File, error) {
	if s == nil || s.db == nil {
		return platformfiles.File{}, platformfiles.ErrNotAvailable
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO files(
		project_id, original_name, object_key, url, content_type, declared_size_bytes,
		size_bytes, sha256, purpose, business_type, business_id, file_status,
		uploaded_by, upload_token_hash, upload_expires_at, version
	) VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?, ?, ?, 1)`,
		file.ProjectID, file.OriginalName, file.ObjectKey, "", file.ContentType, file.DeclaredSizeBytes,
		file.SHA256, file.Purpose, storehelper.NullableString(file.BusinessType), storehelper.NullableString(file.BusinessID),
		platformfiles.StatusPending, file.UploadedBy, file.UploadTokenHash, file.UploadExpiresAt)
	if err != nil {
		return platformfiles.File{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return platformfiles.File{}, err
	}
	if err := stampPlatformRow(ctx, s.db, "files", id, file.ProjectID); err != nil {
		return platformfiles.File{}, err
	}
	return s.GetPlatformFile(ctx, file.ProjectID, id)
}

func (s *Store) GetPlatformFile(ctx context.Context, projectID, fileID int64) (platformfiles.File, error) {
	if s == nil || s.db == nil {
		return platformfiles.File{}, platformfiles.ErrNotAvailable
	}
	// 三期：他院区文件不可见（通用文件 campus_id=0 各院区可见）。
	if err := ensurePlatformRowVisible(ctx, s.db, "files", fileID, projectID, true); err != nil {
		if err == ErrNotFound {
			return platformfiles.File{}, platformfiles.ErrNotFound
		}
		return platformfiles.File{}, err
	}
	row := s.db.QueryRowContext(ctx, `SELECT file_id, project_id, original_name, object_key,
		COALESCE(content_type,''), declared_size_bytes, size_bytes, COALESCE(sha256,''),
		purpose, COALESCE(business_type,''), COALESCE(business_id,''), file_status,
		COALESCE(uploaded_by,0), COALESCE(upload_token_hash,''), upload_expires_at,
		completed_at, quarantined_at, version, create_time, update_time
		FROM files WHERE file_id=? AND project_id=?`, fileID, projectID)
	file, err := scanPlatformFile(row)
	if errors.Is(err, sql.ErrNoRows) {
		return platformfiles.File{}, platformfiles.ErrNotFound
	}
	return file, err
}

func (s *Store) CompletePlatformFile(ctx context.Context, projectID, fileID, version int64, checksum string, size int64) (platformfiles.File, error) {
	if s == nil || s.db == nil {
		return platformfiles.File{}, platformfiles.ErrNotAvailable
	}
	result, err := s.db.ExecContext(ctx, `UPDATE files SET file_status=?, sha256=?, size_bytes=?,
		upload_token_hash=NULL, completed_at=CURRENT_TIMESTAMP(6), version=version+1
		WHERE file_id=? AND project_id=? AND version=? AND file_status=?`,
		platformfiles.StatusAvailable, checksum, size, fileID, projectID, version, platformfiles.StatusPending)
	if err != nil {
		return platformfiles.File{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return platformfiles.File{}, err
	}
	if changed != 1 {
		return platformfiles.File{}, platformfiles.ErrConcurrentChange
	}
	return s.GetPlatformFile(ctx, projectID, fileID)
}

func (s *Store) QuarantinePlatformFile(ctx context.Context, projectID, fileID, version int64) (platformfiles.File, error) {
	if s == nil || s.db == nil {
		return platformfiles.File{}, platformfiles.ErrNotAvailable
	}
	result, err := s.db.ExecContext(ctx, `UPDATE files SET file_status=?, quarantined_at=CURRENT_TIMESTAMP(6),
		version=version+1 WHERE file_id=? AND project_id=? AND version=? AND file_status<>?`,
		platformfiles.StatusQuarantined, fileID, projectID, version, platformfiles.StatusQuarantined)
	if err != nil {
		return platformfiles.File{}, err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return platformfiles.File{}, err
	}
	if changed != 1 {
		return platformfiles.File{}, platformfiles.ErrConcurrentChange
	}
	return s.GetPlatformFile(ctx, projectID, fileID)
}

type platformFileScanner interface {
	Scan(...any) error
}

func scanPlatformFile(scanner platformFileScanner) (platformfiles.File, error) {
	var file platformfiles.File
	var completedAt, quarantinedAt sql.NullTime
	err := scanner.Scan(
		&file.ID, &file.ProjectID, &file.OriginalName, &file.ObjectKey, &file.ContentType,
		&file.DeclaredSizeBytes, &file.SizeBytes, &file.SHA256, &file.Purpose,
		&file.BusinessType, &file.BusinessID, &file.Status, &file.UploadedBy,
		&file.UploadTokenHash, &file.UploadExpiresAt, &completedAt, &quarantinedAt,
		&file.Version, &file.CreatedAt, &file.UpdatedAt,
	)
	if err != nil {
		return platformfiles.File{}, err
	}
	if completedAt.Valid {
		file.CompletedAt = &completedAt.Time
	}
	if quarantinedAt.Valid {
		file.QuarantinedAt = &quarantinedAt.Time
	}
	return file, nil
}

const platformFileListSelect = `SELECT file_id, project_id, original_name, '' AS object_key,
		COALESCE(content_type,''), declared_size_bytes, size_bytes, COALESCE(sha256,''),
		purpose, COALESCE(business_type,''), COALESCE(business_id,''), file_status,
		COALESCE(uploaded_by,0), '' AS upload_token_hash, upload_expires_at,
		completed_at, quarantined_at, version, create_time, update_time
		FROM files`

func (s *Store) ListPlatformFiles(ctx context.Context, projectID int64, query platformfiles.FileListQuery) (platformfiles.FileList, error) {
	if s == nil || s.db == nil {
		return platformfiles.FileList{}, platformfiles.ErrNotAvailable
	}
	query = platformfiles.NormalizeFileListQuery(query)
	if query.RestrictPurposes && len(query.AllowedPurposes) == 0 {
		return platformfiles.FileList{Files: []platformfiles.File{}, Page: query.Page, PageSize: query.PageSize, TotalPages: 1}, nil
	}
	where, args := platformFileListFilters(projectID, query)
	if clause, clauseArgs := platformScopeClause(ctx, s.db, "files", ""); clause != "" {
		where += " AND " + clause
		args = append(args, clauseArgs...)
	}
	var total int64
	countQuery := "SELECT COUNT(*) FROM files WHERE " + where
	if err := s.db.QueryRowContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return platformfiles.FileList{}, err
	}
	totalPages := platformfiles.FileListTotalPages(total, query.PageSize)
	if query.Page > totalPages {
		query.Page = totalPages
	}
	offset := (query.Page - 1) * query.PageSize
	listQuery := platformFileListSelect + " WHERE " + where + " ORDER BY file_id DESC LIMIT ? OFFSET ?"
	rows, err := s.db.QueryContext(ctx, listQuery, append(append([]any{}, args...), query.PageSize, offset)...)
	if err != nil {
		return platformfiles.FileList{}, err
	}
	defer rows.Close()
	files := make([]platformfiles.File, 0)
	for rows.Next() {
		file, scanErr := scanPlatformFile(rows)
		if scanErr != nil {
			return platformfiles.FileList{}, scanErr
		}
		files = append(files, file)
	}
	if err := rows.Err(); err != nil {
		return platformfiles.FileList{}, err
	}
	return platformfiles.FileList{Files: files, Page: query.Page, PageSize: query.PageSize, Total: total, TotalPages: totalPages}, nil
}

func (s *Store) ListPlatformFilePurposes(ctx context.Context, projectID int64) ([]string, error) {
	if s == nil || s.db == nil {
		return nil, platformfiles.ErrNotAvailable
	}
	query := `SELECT DISTINCT purpose FROM files WHERE project_id=? AND purpose<>''`
	args := []any{projectID}
	if clause, clauseArgs := platformScopeClause(ctx, s.db, "files", ""); clause != "" {
		query += ` AND ` + clause
		args = append(args, clauseArgs...)
	}
	query += ` ORDER BY purpose`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	purposes := make([]string, 0)
	for rows.Next() {
		var purpose string
		if err := rows.Scan(&purpose); err != nil {
			return nil, err
		}
		purpose = strings.TrimSpace(purpose)
		if purpose != "" {
			purposes = append(purposes, purpose)
		}
	}
	return purposes, rows.Err()
}

func platformFileListFilters(projectID int64, query platformfiles.FileListQuery) (string, []any) {
	clauses := []string{"project_id=?"}
	args := []any{projectID}
	if query.Keyword != "" {
		clauses = append(clauses, "original_name LIKE ? ESCAPE '\\\\'")
		args = append(args, "%"+escapePlatformFileLike(query.Keyword)+"%")
	}
	if query.Status != "" {
		clauses = append(clauses, "file_status=?")
		args = append(args, query.Status)
	}
	if query.Purpose != "" {
		clauses = append(clauses, "purpose=?")
		args = append(args, query.Purpose)
	}
	if query.RestrictPurposes {
		placeholders := make([]string, 0, len(query.AllowedPurposes))
		for _, purpose := range query.AllowedPurposes {
			placeholders = append(placeholders, "?")
			args = append(args, purpose)
		}
		clauses = append(clauses, "purpose IN ("+strings.Join(placeholders, ",")+")")
	}
	return strings.Join(clauses, " AND "), args
}

func escapePlatformFileLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return value
}

func PlatformFileListSelectSQL() string {
	return platformFileListSelect
}
