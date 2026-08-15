package aestheticstore

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"emis-unified-go/internal/aesthetic"
)

func (s *Store) RequestDailyCloseReopen(ctx context.Context, actor aesthetic.Actor, dailyClosureID int64, input aesthetic.DailyCloseReopenInput) (aesthetic.DailyCloseReopenRequest, error) {
	reason := strings.TrimSpace(input.Reason)
	if err := validateActor(actor); err != nil || dailyClosureID <= 0 || reason == "" || len(reason) > 1000 {
		return aesthetic.DailyCloseReopenRequest{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	defer tx.Rollback()
	var closureStatus string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM daily_closures WHERE project_id=? AND daily_closure_id=? FOR UPDATE`, actor.ProjectID, dailyClosureID).Scan(&closureStatus); errors.Is(err, sql.ErrNoRows) {
		return aesthetic.DailyCloseReopenRequest{}, aesthetic.ErrNotFound
	} else if err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	if closureStatus != "LOCKED" {
		return aesthetic.DailyCloseReopenRequest{}, aesthetic.ErrInvalidTransition
	}
	var pendingID int64
	err = tx.QueryRowContext(ctx, `SELECT reopen_request_id FROM daily_closure_reopen_requests WHERE project_id=? AND daily_closure_id=? AND status='PENDING' LIMIT 1 FOR UPDATE`, actor.ProjectID, dailyClosureID).Scan(&pendingID)
	if err == nil {
		return aesthetic.DailyCloseReopenRequest{}, aesthetic.ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO daily_closure_reopen_requests(project_id,daily_closure_id,reason,status,requested_by,requested_at,version)
		VALUES(?,?,?,'PENDING',?,?,1)`, actor.ProjectID, dailyClosureID, reason, actor.UserID, now)
	if err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.DailyCloseReopenRequest{ID: id, ProjectID: actor.ProjectID, DailyClosureID: dailyClosureID, Reason: reason, Status: "PENDING", RequestedBy: actor.UserID, RequestedAt: now, Version: 1}
	if err := s.writeChange(ctx, tx, actor, "daily_close_reopen", id, "requested", nil, value); err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	return value, nil
}

func (s *Store) ApproveDailyCloseReopen(ctx context.Context, actor aesthetic.Actor, requestID, version int64, input aesthetic.DailyCloseReopenApprovalInput) (aesthetic.DailyCloseReopenRequest, error) {
	reason := strings.TrimSpace(input.Reason)
	if err := validateActor(actor); err != nil || requestID <= 0 || version <= 0 || reason == "" || len(reason) > 1000 {
		return aesthetic.DailyCloseReopenRequest{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	defer tx.Rollback()
	var before aesthetic.DailyCloseReopenRequest
	var approvedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT reopen_request_id,project_id,daily_closure_id,reason,status,requested_by,requested_at,approved_by,approved_at,approval_reason,version
		FROM daily_closure_reopen_requests
		WHERE project_id=? AND reopen_request_id=? FOR UPDATE`, actor.ProjectID, requestID).Scan(&before.ID, &before.ProjectID, &before.DailyClosureID, &before.Reason, &before.Status, &before.RequestedBy, &before.RequestedAt, &before.ApprovedBy, &approvedAt, &before.ApprovalReason, &before.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.DailyCloseReopenRequest{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	if before.Version != version {
		return aesthetic.DailyCloseReopenRequest{}, aesthetic.ErrVersionConflict
	}
	if before.Status != "PENDING" {
		return aesthetic.DailyCloseReopenRequest{}, aesthetic.ErrInvalidTransition
	}
	var closureStatus string
	var closureVersion int64
	if err := tx.QueryRowContext(ctx, `SELECT status,version FROM daily_closures WHERE project_id=? AND daily_closure_id=? FOR UPDATE`, actor.ProjectID, before.DailyClosureID).Scan(&closureStatus, &closureVersion); errors.Is(err, sql.ErrNoRows) {
		return aesthetic.DailyCloseReopenRequest{}, aesthetic.ErrNotFound
	} else if err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	if closureStatus != "LOCKED" {
		return aesthetic.DailyCloseReopenRequest{}, aesthetic.ErrInvalidTransition
	}
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE daily_closure_reopen_requests
		SET status='APPROVED',approved_by=?,approved_at=?,approval_reason=?,version=version+1
		WHERE project_id=? AND reopen_request_id=? AND status='PENDING' AND version=?`, actor.UserID, now, reason, actor.ProjectID, requestID, version)); err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE daily_closures
		SET status='REOPENED',lock_token=NULL,reopened_by=?,reopened_at=?,version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND daily_closure_id=? AND status='LOCKED' AND version=?`, actor.UserID, now, actor.UserID, now, actor.ProjectID, before.DailyClosureID, closureVersion)); err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	after := before
	after.Status = "APPROVED"
	after.ApprovedBy = actor.UserID
	after.ApprovedAt = &now
	after.ApprovalReason = reason
	after.Version++
	if err := s.writeChange(ctx, tx, actor, "daily_close_reopen", requestID, "approved", before, after); err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	if err := s.writeChange(ctx, tx, actor, "daily_close", before.DailyClosureID, "reopened", map[string]any{"status": closureStatus, "version": closureVersion}, map[string]any{"status": "REOPENED", "version": closureVersion + 1}); err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.DailyCloseReopenRequest{}, err
	}
	return after, nil
}
