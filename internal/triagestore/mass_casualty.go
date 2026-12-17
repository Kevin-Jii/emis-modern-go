// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：mass_casualty.go
// 功能说明：负责群伤相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triagestore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"emis-unified-go/internal/triage"
	"errors"
	"fmt"
	"strings"
)

var _ triage.MassCasualtyRepository = (*Store)(nil)

const massCasualtyEventSelect = `e.event_id, e.project_id,
	DATE_FORMAT(e.occurred_at, '%Y-%m-%d %H:%i:%s'), e.event_type_code,
	e.location, COALESCE(e.content, ''), e.batch_count, e.people_count,
	e.department_id, e.owner_user_id, e.status, e.version,
	DATE_FORMAT(e.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(e.update_time, '%Y-%m-%d %H:%i:%s')`

// ListMassCasualtyEvents 查询群伤事件，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListMassCasualtyEvents(ctx context.Context, projectID int64, user model.User, query triage.MassCasualtyEventQuery) (triage.MassCasualtyEventPage, error) {
	where := []string{"e.project_id=?", "e.status='ACTIVE'"}
	args := []any{projectID}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "e"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if query.Condition != "" {
		condition := "%" + query.Condition + "%"
		where = append(where, "(e.event_type_code LIKE ? OR e.location LIKE ? OR e.content LIKE ?)")
		args = append(args, condition, condition, condition)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM mass_casualty_events e WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return triage.MassCasualtyEventPage{}, fmt.Errorf("count mass casualty events: %w", err)
	}
	page := triage.MassCasualtyEventPage{Rows: []triage.MassCasualtyEvent{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := append(append([]any{}, args...), query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+massCasualtyEventSelect+" FROM mass_casualty_events e WHERE "+whereSQL+" ORDER BY e.occurred_at DESC, e.event_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return triage.MassCasualtyEventPage{}, fmt.Errorf("list mass casualty events: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		event, scanErr := scanMassCasualtyEvent(rows)
		if scanErr != nil {
			return triage.MassCasualtyEventPage{}, scanErr
		}
		page.Rows = append(page.Rows, event)
	}
	if err := rows.Err(); err != nil {
		return triage.MassCasualtyEventPage{}, fmt.Errorf("iterate mass casualty events: %w", err)
	}
	return page, nil
}

// CreateMassCasualtyEventAudited 创建群伤事件；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreateMassCasualtyEventAudited(ctx context.Context, projectID int64, user model.User, input triage.MassCasualtyEventInput, event triage.AuditEvent) (triage.MassCasualtyEvent, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `INSERT INTO mass_casualty_events(
		project_id, occurred_at, event_type_code, location, content,
		department_id, owner_user_id, status, version
	) VALUES (?, ?, ?, ?, ?, ?, ?, 'ACTIVE', 1)`,
		projectID, input.OccurredAt, input.EventTypeCode, input.Location, input.Content, user.DeptID, user.ID)
	if err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	eventID, err := result.LastInsertId()
	if err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	if err := writeTriageAudit(ctx, tx, user, event, map[string]any{"eventId": eventID}); err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	if err := tx.Commit(); err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	return s.getMassCasualtyEvent(ctx, projectID, eventID, user)
}

// UpdateMassCasualtyEventAudited 更新群伤事件；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateMassCasualtyEventAudited(ctx context.Context, projectID, eventID int64, user model.User, input triage.MassCasualtyEventInput, event triage.AuditEvent) (triage.MassCasualtyEvent, error) {
	if _, err := s.getMassCasualtyEvent(ctx, projectID, eventID, user); err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE mass_casualty_events
		SET occurred_at=?, event_type_code=?, location=?, content=?, version=version+1
		WHERE event_id=? AND project_id=? AND status='ACTIVE' AND version=?`,
		input.OccurredAt, input.EventTypeCode, input.Location, input.Content, eventID, projectID, input.Version)
	if err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	if err := storehelper.ExpectAffected(result); err != nil {
		return triage.MassCasualtyEvent{}, ErrConflict
	}
	if err := writeTriageAudit(ctx, tx, user, event, map[string]any{"eventId": eventID}); err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	if err := tx.Commit(); err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	return s.getMassCasualtyEvent(ctx, projectID, eventID, user)
}

// DeleteMassCasualtyEventAudited 删除群伤事件；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeleteMassCasualtyEventAudited(ctx context.Context, projectID, eventID, version int64, user model.User, event triage.AuditEvent) error {
	if _, err := s.getMassCasualtyEvent(ctx, projectID, eventID, user); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE mass_casualty_events
		SET status='DELETED', version=version+1
		WHERE event_id=? AND project_id=? AND status='ACTIVE' AND version=?`, eventID, projectID, version)
	if err != nil {
		return err
	}
	if err := storehelper.ExpectAffected(result); err != nil {
		return ErrConflict
	}
	if err := writeTriageAudit(ctx, tx, user, event, map[string]any{"eventId": eventID}); err != nil {
		return err
	}
	return tx.Commit()
}

// getMassCasualtyEvent 读取群伤事件，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getMassCasualtyEvent(ctx context.Context, projectID, eventID int64, user model.User) (triage.MassCasualtyEvent, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+massCasualtyEventSelect+" FROM mass_casualty_events e WHERE e.project_id=? AND e.event_id=? AND e.status='ACTIVE'", projectID, eventID)
	event, err := scanMassCasualtyEvent(row)
	if errors.Is(err, sql.ErrNoRows) {
		return triage.MassCasualtyEvent{}, ErrNotFound
	}
	if err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	if !authz.CanAccessRow(user, projectID, event.DepartmentID, event.OwnerUserID) {
		return triage.MassCasualtyEvent{}, ErrAccessDenied
	}
	return event, nil
}

type massCasualtyScanner interface {
	Scan(...any) error
}

// scanMassCasualtyEvent 扫描并转换群伤事件，并保持调用方约定的输入、输出和错误边界。
func scanMassCasualtyEvent(scanner massCasualtyScanner) (triage.MassCasualtyEvent, error) {
	var event triage.MassCasualtyEvent
	if err := scanner.Scan(
		&event.ID, &event.ProjectID, &event.OccurredAt, &event.EventTypeCode,
		&event.Location, &event.Content, &event.BatchCount, &event.PeopleCount,
		&event.DepartmentID, &event.OwnerUserID, &event.Status, &event.Version,
		&event.CreatedAt, &event.UpdatedAt,
	); err != nil {
		return triage.MassCasualtyEvent{}, err
	}
	return event, nil
}
