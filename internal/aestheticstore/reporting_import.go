package aestheticstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
)

func (s *Store) CloseDay(ctx context.Context, actor aesthetic.Actor, input aesthetic.DailyCloseInput) (aesthetic.DailyClose, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.DailyClose{}, err
	}
	businessDate, start, end, err := shanghaiBusinessDateRange(input.BusinessDate)
	if err != nil {
		return aesthetic.DailyClose{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.DailyClose{}, err
	}
	defer tx.Rollback()
	var existingID, existingVersion int64
	var existingStatus string
	err = tx.QueryRowContext(ctx, `SELECT daily_closure_id,status,version FROM daily_closures WHERE project_id=? AND business_date=? FOR UPDATE`, actor.ProjectID, input.BusinessDate).Scan(&existingID, &existingStatus, &existingVersion)
	if err == nil && existingStatus != "REOPENED" {
		return aesthetic.DailyClose{}, aesthetic.ErrDailyCloseLocked
	}
	if !errors.Is(err, sql.ErrNoRows) {
		if err != nil {
			return aesthetic.DailyClose{}, err
		}
	}
	var orderCount, paymentCount int64
	var gross, refunded aesthetic.Money
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM orders WHERE project_id=? AND created_at>=? AND created_at<? AND status<>'CANCELLED'`, actor.ProjectID, start, end).Scan(&orderCount); err != nil {
		return aesthetic.DailyClose{}, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(amount),0.00) FROM payments WHERE project_id=? AND paid_at>=? AND paid_at<? AND status IN ('CONFIRMED','REFUNDED')`, actor.ProjectID, start, end).Scan(&paymentCount, &gross); err != nil {
		return aesthetic.DailyClose{}, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount),0.00) FROM refunds WHERE project_id=? AND completed_at>=? AND completed_at<? AND status='CONFIRMED'`, actor.ProjectID, start, end).Scan(&refunded); err != nil {
		return aesthetic.DailyClose{}, err
	}
	grossMinor, err := aesthetic.ParseMoney(gross)
	if err != nil {
		return aesthetic.DailyClose{}, err
	}
	refundMinor, err := aesthetic.ParseMoney(refunded)
	if err != nil {
		return aesthetic.DailyClose{}, err
	}
	net := aesthetic.FormatMoney(grossMinor - refundMinor)
	now := s.now()
	lockToken := newEventID()
	id := existingID
	version := int64(1)
	var before any
	if existingID == 0 {
		result, insertErr := tx.ExecContext(ctx, `
			INSERT INTO daily_closures(project_id,business_date,status,order_count,payment_count,gross,refund,net,lock_token,locked_by,locked_at,version,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,'LOCKED',?,?,?,?,?,?,?, ?,1,?,?,?,?)`, actor.ProjectID, businessDate, orderCount, paymentCount, gross, refunded, net, lockToken, actor.UserID, now, actor.UserID, actor.UserID, now, now)
		if insertErr != nil {
			if isDuplicate(insertErr) {
				return aesthetic.DailyClose{}, aesthetic.ErrDailyCloseLocked
			}
			return aesthetic.DailyClose{}, insertErr
		}
		id, _ = result.LastInsertId()
	} else {
		before = map[string]any{"dailyClosureId": existingID, "status": existingStatus, "version": existingVersion}
		if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE daily_closures SET status='LOCKED',order_count=?,payment_count=?,gross=?,refund=?,net=?,lock_token=?,locked_by=?,locked_at=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND daily_closure_id=? AND status='REOPENED' AND version=?`, orderCount, paymentCount, gross, refunded, net, lockToken, actor.UserID, now, actor.UserID, now, actor.ProjectID, existingID, existingVersion)); err != nil {
			return aesthetic.DailyClose{}, err
		}
		version = existingVersion + 1
	}
	value := aesthetic.DailyClose{ID: id, ProjectID: actor.ProjectID, BusinessDate: input.BusinessDate, OrderCount: orderCount, PaymentCount: paymentCount, Gross: gross, Refund: refunded, Net: net, Status: "LOCKED", Version: version, ClosedBy: actor.UserID, ClosedAt: now}
	if err := s.writeChange(ctx, tx, actor, "daily_close", id, "locked", before, value); err != nil {
		return aesthetic.DailyClose{}, err
	}
	if err := tx.Commit(); err != nil {
		if isDuplicate(err) {
			return aesthetic.DailyClose{}, aesthetic.ErrDailyCloseLocked
		}
		return aesthetic.DailyClose{}, err
	}
	return value, nil
}

func shanghaiBusinessDateRange(value string) (time.Time, time.Time, time.Time, error) {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.Time{}, time.Time{}, time.Time{}, err
	}
	date, err := time.ParseInLocation(time.DateOnly, value, location)
	if err != nil {
		return time.Time{}, time.Time{}, time.Time{}, err
	}
	return date, date.UTC(), date.AddDate(0, 0, 1).UTC(), nil
}

func (s *Store) GetDailyClose(ctx context.Context, projectID int64, businessDate string) (aesthetic.DailyClose, error) {
	if projectID <= 0 {
		return aesthetic.DailyClose{}, aesthetic.ErrInvalidInput
	}
	if _, err := time.Parse(time.DateOnly, businessDate); err != nil {
		return aesthetic.DailyClose{}, aesthetic.ErrInvalidInput
	}
	var value aesthetic.DailyClose
	err := s.db.QueryRowContext(ctx, `SELECT daily_closure_id,project_id,DATE_FORMAT(business_date,'%Y-%m-%d'),order_count,payment_count,gross,refund,net,status,version,locked_by,locked_at FROM daily_closures WHERE project_id=? AND business_date=?`, projectID, businessDate).Scan(&value.ID, &value.ProjectID, &value.BusinessDate, &value.OrderCount, &value.PaymentCount, &value.Gross, &value.Refund, &value.Net, &value.Status, &value.Version, &value.ClosedBy, &value.ClosedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.DailyClose{}, aesthetic.ErrNotFound
	}
	return value, err
}

func (s *Store) CreateImportJob(ctx context.Context, actor aesthetic.Actor, idempotencyKey string, input aesthetic.ImportJobInput) (aesthetic.ImportJob, error) {
	if err := validateActor(actor); err != nil || strings.TrimSpace(input.ImportType) == "" || strings.TrimSpace(input.FileName) == "" || strings.TrimSpace(input.ObjectKey) == "" || !isDigest(input.Checksum) {
		return aesthetic.ImportJob{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.RequireIdempotencyKey(idempotencyKey); err != nil {
		return aesthetic.ImportJob{}, err
	}
	operation := "IMPORT_" + normalizeStatus(input.ImportType, "")
	hash, err := requestHash(input)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	defer tx.Rollback()
	if existing, existingHash, found, err := findImport(ctx, tx, actor.ProjectID, operation, idempotencyKey); err != nil {
		return aesthetic.ImportJob{}, err
	} else if found {
		if existingHash != hash {
			return aesthetic.ImportJob{}, aesthetic.ErrIdempotencyConflict
		}
		existing.IdempotentReplay = true
		return existing, nil
	}
	checkpoint, _ := json.Marshal(map[string]any{"objectKey": input.ObjectKey, "requestHash": hash})
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO import_jobs(project_id,operation_type,idempotency_key,source_type,source_file_name,source_digest,status,total_rows,processed_rows,succeeded_rows,failed_rows,checkpoint_json,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,'PENDING',0,0,0,0,?,1,?,?,?,?)`, actor.ProjectID, operation, idempotencyKey, input.ImportType, input.FileName, strings.ToLower(input.Checksum), checkpoint, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			_ = tx.Rollback()
			existing, existingHash, found, loadErr := findImport(ctx, s.db, actor.ProjectID, operation, idempotencyKey)
			if loadErr != nil || !found {
				return aesthetic.ImportJob{}, err
			}
			if existingHash != hash {
				return aesthetic.ImportJob{}, aesthetic.ErrIdempotencyConflict
			}
			existing.IdempotentReplay = true
			return existing, nil
		}
		return aesthetic.ImportJob{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.ImportJob{ID: id, ProjectID: actor.ProjectID, ImportType: input.ImportType, FileName: input.FileName, ObjectKey: input.ObjectKey, Checksum: strings.ToLower(input.Checksum), Status: "PENDING", Version: 1}
	if err := s.writeChange(ctx, tx, actor, "import_job", id, "created", nil, value); err != nil {
		return aesthetic.ImportJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.ImportJob{}, err
	}
	return value, nil
}

func (s *Store) UpdateImportJob(ctx context.Context, actor aesthetic.Actor, importID int64, input aesthetic.ImportProgressInput) (aesthetic.ImportJob, error) {
	if err := validateActor(actor); err != nil || importID <= 0 || input.Version <= 0 || input.TotalRows < 0 || input.SucceededRows < 0 || input.FailedRows < 0 || input.SucceededRows+input.FailedRows > input.TotalRows {
		return aesthetic.ImportJob{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	defer tx.Rollback()
	var before aesthetic.ImportJob
	var completedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT import_job_id,project_id,source_type,source_file_name,source_digest,status,total_rows,succeeded_rows,failed_rows,error_summary,version,completed_at FROM import_jobs WHERE project_id=? AND import_job_id=? FOR UPDATE`, actor.ProjectID, importID).Scan(&before.ID, &before.ProjectID, &before.ImportType, &before.FileName, &before.Checksum, &before.Status, &before.TotalRows, &before.SucceededRows, &before.FailedRows, &before.ErrorSummary, &before.Version, &completedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ImportJob{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.ImportJob{}, err
	}
	if before.Version != input.Version {
		return aesthetic.ImportJob{}, aesthetic.ErrVersionConflict
	}
	next := normalizeStatus(input.Status, "")
	if err := aesthetic.ValidateTransition("import", before.Status, next); err != nil {
		return aesthetic.ImportJob{}, err
	}
	if next == "COMPLETED" && input.SucceededRows+input.FailedRows != input.TotalRows {
		return aesthetic.ImportJob{}, aesthetic.ErrInvalidInput
	}
	now := s.now()
	processed := input.SucceededRows + input.FailedRows
	var started, completed any
	if next == "PROCESSING" {
		started = now
	}
	if next == "COMPLETED" || next == "FAILED" {
		completed = now
	}
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE import_jobs SET status=?,total_rows=?,processed_rows=?,succeeded_rows=?,failed_rows=?,error_summary=?,started_at=COALESCE(?,started_at),completed_at=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND import_job_id=? AND version=?`, next, input.TotalRows, processed, input.SucceededRows, input.FailedRows, input.ErrorSummary, started, completed, actor.UserID, now, actor.ProjectID, importID, input.Version)); err != nil {
		return aesthetic.ImportJob{}, err
	}
	after := before
	after.Status, after.TotalRows, after.SucceededRows, after.FailedRows, after.ErrorSummary, after.Version = next, input.TotalRows, input.SucceededRows, input.FailedRows, input.ErrorSummary, input.Version+1
	if completed != nil {
		after.CompletedAt = &now
	}
	if err := s.writeChange(ctx, tx, actor, "import_job", importID, "status_changed", before, after); err != nil {
		return aesthetic.ImportJob{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.ImportJob{}, err
	}
	return after, nil
}

func findImport(ctx context.Context, queryer rowQueryer, projectID int64, operation, key string) (aesthetic.ImportJob, string, bool, error) {
	var value aesthetic.ImportJob
	var checkpoint []byte
	var completedAt sql.NullTime
	err := queryer.QueryRowContext(ctx, `SELECT import_job_id,project_id,source_type,source_file_name,source_digest,status,total_rows,succeeded_rows,failed_rows,error_summary,version,completed_at,COALESCE(checkpoint_json,JSON_OBJECT()) FROM import_jobs WHERE project_id=? AND operation_type=? AND idempotency_key=?`, projectID, operation, key).Scan(&value.ID, &value.ProjectID, &value.ImportType, &value.FileName, &value.Checksum, &value.Status, &value.TotalRows, &value.SucceededRows, &value.FailedRows, &value.ErrorSummary, &value.Version, &completedAt, &checkpoint)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ImportJob{}, "", false, nil
	}
	if err != nil {
		return aesthetic.ImportJob{}, "", false, err
	}
	if completedAt.Valid {
		value.CompletedAt = &completedAt.Time
	}
	var metadata struct {
		ObjectKey   string `json:"objectKey"`
		RequestHash string `json:"requestHash"`
	}
	_ = json.Unmarshal(checkpoint, &metadata)
	value.ObjectKey = metadata.ObjectKey
	return value, metadata.RequestHash, true, nil
}

func isDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, char := range value {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	return true
}
