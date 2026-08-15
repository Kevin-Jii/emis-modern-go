package store

import (
	"context"
	"database/sql"
	"errors"

	"emis-unified-go/internal/platformfiles"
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
		file.SHA256, file.Purpose, nullableString(file.BusinessType), nullableString(file.BusinessID),
		platformfiles.StatusPending, file.UploadedBy, file.UploadTokenHash, file.UploadExpiresAt)
	if err != nil {
		return platformfiles.File{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return platformfiles.File{}, err
	}
	return s.GetPlatformFile(ctx, file.ProjectID, id)
}

func (s *Store) GetPlatformFile(ctx context.Context, projectID, fileID int64) (platformfiles.File, error) {
	if s == nil || s.db == nil {
		return platformfiles.File{}, platformfiles.ErrNotAvailable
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
