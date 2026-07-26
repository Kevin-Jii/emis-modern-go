package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"emis-unified-go/internal/model"
)

const notificationSelect = `
n.notification_id, n.project_id, n.category, n.severity, n.title, n.content,
	n.target_url, n.source_type, n.source_id,
	DATE_FORMAT(n.occurred_at, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(n.read_at, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(n.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(n.update_time, '%Y-%m-%d %H:%i:%s')`

func (s *Store) ListNotifications(ctx context.Context, recipientUserID int64, query model.NotificationQuery) (model.NotificationPage, error) {
	if recipientUserID <= 0 {
		return model.NotificationPage{}, errors.New("recipient user is required")
	}
	normalizeNotificationQuery(&query)
	where := []string{"n.recipient_user_id=?", "n.status='ACTIVE'"}
	args := []any{recipientUserID}
	if query.UnreadOnly {
		where = append(where, "n.read_at IS NULL")
	}
	if query.Category != "" {
		query.Category = strings.ToUpper(strings.TrimSpace(query.Category))
		if !model.ValidNotificationCategory(query.Category) {
			return model.NotificationPage{}, errors.New("notification category is invalid")
		}
		where, args = append(where, "n.category=?"), append(args, query.Category)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM user_notifications n WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.NotificationPage{}, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+notificationSelect+" FROM user_notifications n WHERE "+whereSQL+" ORDER BY n.occurred_at DESC, n.notification_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.NotificationPage{}, err
	}
	defer rows.Close()
	page := model.NotificationPage{Rows: make([]model.Notification, 0), Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	for rows.Next() {
		value, scanErr := scanNotification(rows)
		if scanErr != nil {
			return model.NotificationPage{}, scanErr
		}
		page.Rows = append(page.Rows, value)
	}
	return page, rows.Err()
}

func (s *Store) NotificationSummary(ctx context.Context, recipientUserID int64) (model.NotificationSummary, error) {
	if recipientUserID <= 0 {
		return model.NotificationSummary{}, errors.New("recipient user is required")
	}
	result := model.NotificationSummary{CategoryCounts: map[string]int{}}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(severity='CRITICAL'), 0)
		FROM user_notifications WHERE recipient_user_id=? AND status='ACTIVE' AND read_at IS NULL`, recipientUserID).
		Scan(&result.UnreadTotal, &result.CriticalUnread); err != nil {
		return model.NotificationSummary{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT category, COUNT(*) FROM user_notifications
		WHERE recipient_user_id=? AND status='ACTIVE' AND read_at IS NULL GROUP BY category`, recipientUserID)
	if err != nil {
		return model.NotificationSummary{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var category string
		var count int
		if err := rows.Scan(&category, &count); err != nil {
			return model.NotificationSummary{}, err
		}
		result.CategoryCounts[category] = count
	}
	return result, rows.Err()
}

func (s *Store) MarkNotificationRead(ctx context.Context, recipientUserID, notificationID int64) error {
	if recipientUserID <= 0 || notificationID <= 0 {
		return ErrNotFound
	}
	result, err := s.db.ExecContext(ctx, `UPDATE user_notifications SET read_at=CURRENT_TIMESTAMP
		WHERE notification_id=? AND recipient_user_id=? AND status='ACTIVE' AND read_at IS NULL`, notificationID, recipientUserID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil || affected > 0 {
		return err
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM user_notifications
		WHERE notification_id=? AND recipient_user_id=? AND status='ACTIVE'`, notificationID, recipientUserID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else {
		return err
	}
}

func (s *Store) MarkAllNotificationsRead(ctx context.Context, recipientUserID int64) (int64, error) {
	if recipientUserID <= 0 {
		return 0, errors.New("recipient user is required")
	}
	result, err := s.db.ExecContext(ctx, `UPDATE user_notifications SET read_at=CURRENT_TIMESTAMP
		WHERE recipient_user_id=? AND status='ACTIVE' AND read_at IS NULL`, recipientUserID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *Store) CreateNotification(ctx context.Context, input model.NotificationCreateInput) (model.Notification, error) {
	input.Category = strings.ToUpper(strings.TrimSpace(input.Category))
	input.Severity = strings.ToUpper(strings.TrimSpace(input.Severity))
	input.Title = strings.TrimSpace(input.Title)
	input.SourceType = strings.TrimSpace(input.SourceType)
	input.SourceID = strings.TrimSpace(input.SourceID)
	if input.Severity == "" {
		input.Severity = model.NotificationSeverityInfo
	}
	if input.RecipientUserID <= 0 || input.ProjectID < 0 || !model.ValidNotificationCategory(input.Category) ||
		!model.ValidNotificationSeverity(input.Severity) || input.Title == "" || len(input.Title) > 160 ||
		len(input.Content) > 1000 || len(input.TargetURL) > 500 || input.SourceType == "" || len(input.SourceType) > 64 ||
		input.SourceID == "" || len(input.SourceID) > 128 {
		return model.Notification{}, errors.New("notification input is invalid")
	}
	if input.OccurredAt.IsZero() {
		input.OccurredAt = time.Now()
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO user_notifications(
		project_id, recipient_user_id, category, severity, title, content, target_url,
		source_type, source_id, occurred_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON DUPLICATE KEY UPDATE
		notification_id=LAST_INSERT_ID(notification_id), severity=VALUES(severity), title=VALUES(title),
		content=VALUES(content), target_url=VALUES(target_url), occurred_at=VALUES(occurred_at), update_time=CURRENT_TIMESTAMP`,
		input.ProjectID, input.RecipientUserID, input.Category, input.Severity, input.Title, input.Content,
		input.TargetURL, input.SourceType, input.SourceID, input.OccurredAt)
	if err != nil {
		return model.Notification{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return model.Notification{}, err
	}
	return s.notificationByID(ctx, input.RecipientUserID, id)
}

func (s *Store) notificationByID(ctx context.Context, recipientUserID, notificationID int64) (model.Notification, error) {
	value, err := scanNotification(s.db.QueryRowContext(ctx, "SELECT "+notificationSelect+` FROM user_notifications n
		WHERE n.notification_id=? AND n.recipient_user_id=? AND n.status='ACTIVE'`, notificationID, recipientUserID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Notification{}, ErrNotFound
	}
	return value, err
}

type notificationScanner interface {
	Scan(...any) error
}

func scanNotification(scanner notificationScanner) (model.Notification, error) {
	var value model.Notification
	var readAt sql.NullString
	if err := scanner.Scan(&value.ID, &value.ProjectID, &value.Category, &value.Severity, &value.Title, &value.Content,
		&value.TargetURL, &value.SourceType, &value.SourceID, &value.OccurredAt, &readAt, &value.CreatedAt, &value.UpdatedAt); err != nil {
		return model.Notification{}, err
	}
	value.Read, value.ReadAt = readAt.Valid, readAt.String
	return value, nil
}

func normalizeNotificationQuery(query *model.NotificationQuery) {
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 30
	}
	if query.PageSize > 100 {
		query.PageSize = 100
	}
}

func NotificationSourceID(parts ...any) string {
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		values = append(values, fmt.Sprint(part))
	}
	return strings.Join(values, ":")
}
