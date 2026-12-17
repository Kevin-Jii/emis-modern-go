// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：notification.go
// 功能说明：负责通知相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package notificationstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/model"
)

var (
	ErrNotificationInvalidInput         = errors.New("notification input is invalid")
	ErrNotificationRecipientUnavailable = errors.New("notification recipient is not an active project user")
)

const notificationSelect = `
n.notification_id, n.project_id, n.recipient_user_id,
		COALESCE(u.employee_no, ''), COALESCE(NULLIF(u.real_name, ''), NULLIF(u.nick_name, ''), u.user_name),
		n.category, n.severity, n.title, n.content,
		n.target_url, n.source_type, n.source_id,
		DATE_FORMAT(n.occurred_at, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(n.read_at, '%Y-%m-%d %H:%i:%s'),
		n.status, n.version,
		DATE_FORMAT(n.create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(n.update_time, '%Y-%m-%d %H:%i:%s')`

// ListNotifications 查询通知，并保持调用方约定的输入、输出和错误边界。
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
	rows, err := s.db.QueryContext(ctx, "SELECT "+notificationSelect+" FROM user_notifications n JOIN users u ON u.user_id=n.recipient_user_id WHERE "+whereSQL+" ORDER BY n.occurred_at DESC, n.notification_id DESC LIMIT ? OFFSET ?", listArgs...)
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

// ListProjectNotifications 查询通知，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListProjectNotifications(ctx context.Context, projectID int64, query model.NotificationMaintenanceQuery) (model.NotificationPage, error) {
	if projectID <= 0 {
		return model.NotificationPage{}, ErrNotificationInvalidInput
	}
	normalizeNotificationMaintenanceQuery(&query)
	if (query.Category != "" && !model.ValidNotificationCategory(query.Category)) ||
		(query.Severity != "" && !model.ValidNotificationSeverity(query.Severity)) ||
		(query.Status != "ALL" && !model.ValidNotificationStatus(query.Status)) || len(query.Keyword) > 100 {
		return model.NotificationPage{}, ErrNotificationInvalidInput
	}
	where := []string{"n.project_id=?"}
	args := []any{projectID}
	if query.Status != "ALL" {
		where, args = append(where, "n.status=?"), append(args, query.Status)
	}
	if query.RecipientUserID > 0 {
		where, args = append(where, "n.recipient_user_id=?"), append(args, query.RecipientUserID)
	}
	if query.Category != "" {
		where, args = append(where, "n.category=?"), append(args, query.Category)
	}
	if query.Severity != "" {
		where, args = append(where, "n.severity=?"), append(args, query.Severity)
	}
	if query.Keyword != "" {
		where = append(where, "(LOCATE(?, n.title)>0 OR LOCATE(?, n.content)>0 OR LOCATE(?, n.source_id)>0 OR LOCATE(?, u.employee_no)>0 OR LOCATE(?, u.real_name)>0 OR LOCATE(?, u.nick_name)>0)")
		for range 6 {
			args = append(args, query.Keyword)
		}
	}
	whereSQL := strings.Join(where, " AND ")
	fromSQL := " FROM user_notifications n JOIN users u ON u.user_id=n.recipient_user_id WHERE " + whereSQL
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*)"+fromSQL, args...).Scan(&total); err != nil {
		return model.NotificationPage{}, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+notificationSelect+fromSQL+" ORDER BY n.occurred_at DESC, n.notification_id DESC LIMIT ? OFFSET ?", listArgs...)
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

// GetProjectNotification 读取通知，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetProjectNotification(ctx context.Context, projectID, notificationID int64) (model.Notification, error) {
	if projectID <= 0 || notificationID <= 0 {
		return model.Notification{}, ErrNotFound
	}
	value, err := scanNotification(s.db.QueryRowContext(ctx, "SELECT "+notificationSelect+` FROM user_notifications n
		JOIN users u ON u.user_id=n.recipient_user_id WHERE n.notification_id=? AND n.project_id=?`, notificationID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Notification{}, ErrNotFound
	}
	return value, err
}

// NotificationSummary 生成通知汇总，并保持调用方约定的输入、输出和错误边界。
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

// MarkNotificationRead 标记通知，并保持调用方约定的输入、输出和错误边界。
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

// MarkAllNotificationsRead 标记全部通知，并保持调用方约定的输入、输出和错误边界。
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

// CreateNotification 创建通知，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateNotification(ctx context.Context, input model.NotificationCreateInput) (model.Notification, error) {
	if err := normalizeNotificationInput(&input); err != nil {
		return model.Notification{}, err
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO user_notifications(
			project_id, recipient_user_id, category, severity, title, content, target_url,
		source_type, source_id, occurred_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			notification_id=LAST_INSERT_ID(notification_id), project_id=VALUES(project_id), severity=VALUES(severity), title=VALUES(title),
			content=VALUES(content), target_url=VALUES(target_url), occurred_at=VALUES(occurred_at),
			status='ACTIVE', read_at=NULL, version=version+1, update_time=CURRENT_TIMESTAMP`,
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

// CreateNotificationAudited 创建通知；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreateNotificationAudited(ctx context.Context, projectID int64, user model.User, input model.NotificationCreateInput, event model.NotificationAuditEvent) (model.Notification, error) {
	input.ProjectID = projectID
	if projectID <= 0 {
		return model.Notification{}, ErrNotificationInvalidInput
	}
	if err := normalizeNotificationInput(&input); err != nil {
		return model.Notification{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Notification{}, err
	}
	defer tx.Rollback()
	if err := validateNotificationRecipient(ctx, tx, projectID, input.RecipientUserID); err != nil {
		return model.Notification{}, err
	}
	var notificationID int64
	var existingStatus string
	err = tx.QueryRowContext(ctx, `SELECT notification_id, status FROM user_notifications
		WHERE recipient_user_id=? AND source_type=? AND source_id=? FOR UPDATE`, input.RecipientUserID, input.SourceType, input.SourceID).
		Scan(&notificationID, &existingStatus)
	switch {
	case err == nil && existingStatus == model.NotificationStatusActive:
		return model.Notification{}, ErrConflict
	case err == nil && existingStatus == model.NotificationStatusDeleted:
		_, err = tx.ExecContext(ctx, `UPDATE user_notifications SET project_id=?, category=?, severity=?, title=?, content=?,
			target_url=?, occurred_at=?, read_at=NULL, status='ACTIVE', version=version+1 WHERE notification_id=?`,
			input.ProjectID, input.Category, input.Severity, input.Title, input.Content, input.TargetURL, input.OccurredAt, notificationID)
	case errors.Is(err, sql.ErrNoRows):
		var result sql.Result
		result, err = tx.ExecContext(ctx, `INSERT INTO user_notifications(
			project_id, recipient_user_id, category, severity, title, content, target_url,
			source_type, source_id, occurred_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, input.ProjectID, input.RecipientUserID, input.Category,
			input.Severity, input.Title, input.Content, input.TargetURL, input.SourceType, input.SourceID, input.OccurredAt)
		if err == nil {
			notificationID, err = result.LastInsertId()
		}
	}
	if notificationDuplicate(err) {
		return model.Notification{}, ErrConflict
	}
	if err != nil {
		return model.Notification{}, err
	}
	if err := writeNotificationAudit(ctx, tx, user, event, map[string]any{
		"notificationId": notificationID, "recipientUserId": input.RecipientUserID, "category": input.Category,
	}); err != nil {
		return model.Notification{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Notification{}, err
	}
	return s.GetProjectNotification(ctx, projectID, notificationID)
}

// UpdateNotificationAudited 更新通知；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateNotificationAudited(ctx context.Context, projectID, notificationID, version int64, user model.User, input model.NotificationCreateInput, event model.NotificationAuditEvent) (model.Notification, int64, error) {
	input.ProjectID = projectID
	if projectID <= 0 || notificationID <= 0 || version <= 0 {
		return model.Notification{}, 0, ErrNotificationInvalidInput
	}
	occurredAtProvided := !input.OccurredAt.IsZero()
	if err := normalizeNotificationInput(&input); err != nil {
		return model.Notification{}, 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Notification{}, 0, err
	}
	defer tx.Rollback()
	var oldRecipientID, currentVersion int64
	var currentOccurredAt time.Time
	err = tx.QueryRowContext(ctx, `SELECT recipient_user_id, occurred_at, version FROM user_notifications
		WHERE notification_id=? AND project_id=? AND status='ACTIVE' FOR UPDATE`, notificationID, projectID).
		Scan(&oldRecipientID, &currentOccurredAt, &currentVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Notification{}, 0, ErrNotFound
	}
	if err != nil {
		return model.Notification{}, 0, err
	}
	if currentVersion != version {
		return model.Notification{}, 0, ErrConflict
	}
	if !occurredAtProvided {
		input.OccurredAt = currentOccurredAt
	}
	if err := validateNotificationRecipient(ctx, tx, projectID, input.RecipientUserID); err != nil {
		return model.Notification{}, 0, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE user_notifications SET recipient_user_id=?, category=?, severity=?,
		title=?, content=?, target_url=?, source_type=?, source_id=?, occurred_at=?, read_at=NULL, version=version+1
		WHERE notification_id=? AND project_id=? AND status='ACTIVE' AND version=?`, input.RecipientUserID, input.Category,
		input.Severity, input.Title, input.Content, input.TargetURL, input.SourceType, input.SourceID, input.OccurredAt,
		notificationID, projectID, version)
	if notificationDuplicate(err) {
		return model.Notification{}, 0, ErrConflict
	}
	if err != nil {
		return model.Notification{}, 0, err
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			return model.Notification{}, 0, err
		}
		return model.Notification{}, 0, ErrConflict
	}
	if err := writeNotificationAudit(ctx, tx, user, event, map[string]any{
		"notificationId": notificationID, "recipientUserId": input.RecipientUserID, "category": input.Category,
	}); err != nil {
		return model.Notification{}, 0, err
	}
	if err := tx.Commit(); err != nil {
		return model.Notification{}, 0, err
	}
	value, err := s.GetProjectNotification(ctx, projectID, notificationID)
	return value, oldRecipientID, err
}

// DeleteNotificationAudited 删除通知；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeleteNotificationAudited(ctx context.Context, projectID, notificationID, version int64, user model.User, event model.NotificationAuditEvent) (int64, error) {
	if projectID <= 0 || notificationID <= 0 || version <= 0 {
		return 0, ErrNotificationInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var recipientUserID, currentVersion int64
	err = tx.QueryRowContext(ctx, `SELECT recipient_user_id, version FROM user_notifications
		WHERE notification_id=? AND project_id=? AND status='ACTIVE' FOR UPDATE`, notificationID, projectID).
		Scan(&recipientUserID, &currentVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if currentVersion != version {
		return 0, ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE user_notifications SET status='DELETED', version=version+1
		WHERE notification_id=? AND project_id=? AND status='ACTIVE' AND version=?`, notificationID, projectID, version)
	if err != nil {
		return 0, err
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		if err != nil {
			return 0, err
		}
		return 0, ErrConflict
	}
	if err := writeNotificationAudit(ctx, tx, user, event, map[string]any{
		"notificationId": notificationID, "recipientUserId": recipientUserID,
	}); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return recipientUserID, nil
}

// notificationByID 执行通知标识，并保持调用方约定的输入、输出和错误边界。
func (s *Store) notificationByID(ctx context.Context, recipientUserID, notificationID int64) (model.Notification, error) {
	value, err := scanNotification(s.db.QueryRowContext(ctx, "SELECT "+notificationSelect+` FROM user_notifications n
		JOIN users u ON u.user_id=n.recipient_user_id
		WHERE n.notification_id=? AND n.recipient_user_id=? AND n.status='ACTIVE'`, notificationID, recipientUserID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Notification{}, ErrNotFound
	}
	return value, err
}

type notificationScanner interface {
	Scan(...any) error
}

// scanNotification 扫描并转换通知，并保持调用方约定的输入、输出和错误边界。
func scanNotification(scanner notificationScanner) (model.Notification, error) {
	var value model.Notification
	var readAt sql.NullString
	if err := scanner.Scan(&value.ID, &value.ProjectID, &value.RecipientUserID, &value.RecipientEmployeeNo, &value.RecipientName,
		&value.Category, &value.Severity, &value.Title, &value.Content, &value.TargetURL, &value.SourceType, &value.SourceID,
		&value.OccurredAt, &readAt, &value.Status, &value.Version, &value.CreatedAt, &value.UpdatedAt); err != nil {
		return model.Notification{}, err
	}
	value.Read, value.ReadAt = readAt.Valid, readAt.String
	return value, nil
}

// normalizeNotificationQuery 归一化通知查询，并保持调用方约定的输入、输出和错误边界。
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

// normalizeNotificationMaintenanceQuery 归一化通知维护查询，并保持调用方约定的输入、输出和错误边界。
func normalizeNotificationMaintenanceQuery(query *model.NotificationMaintenanceQuery) {
	query.Category = strings.ToUpper(strings.TrimSpace(query.Category))
	query.Severity = strings.ToUpper(strings.TrimSpace(query.Severity))
	query.Status = strings.ToUpper(strings.TrimSpace(query.Status))
	query.Keyword = strings.TrimSpace(query.Keyword)
	if query.Status == "" {
		query.Status = model.NotificationStatusActive
	}
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 20
	}
	if query.PageSize > 100 {
		query.PageSize = 100
	}
}

// normalizeNotificationInput 归一化通知输入，并保持调用方约定的输入、输出和错误边界。
func normalizeNotificationInput(input *model.NotificationCreateInput) error {
	input.Category = strings.ToUpper(strings.TrimSpace(input.Category))
	input.Severity = strings.ToUpper(strings.TrimSpace(input.Severity))
	input.Title = strings.TrimSpace(input.Title)
	input.Content = strings.TrimSpace(input.Content)
	input.TargetURL = strings.TrimSpace(input.TargetURL)
	input.SourceType = strings.TrimSpace(input.SourceType)
	input.SourceID = strings.TrimSpace(input.SourceID)
	if input.Severity == "" {
		input.Severity = model.NotificationSeverityInfo
	}
	if input.RecipientUserID <= 0 || input.ProjectID < 0 || !model.ValidNotificationCategory(input.Category) ||
		!model.ValidNotificationSeverity(input.Severity) || input.Title == "" || len(input.Title) > 160 ||
		len(input.Content) > 1000 || len(input.TargetURL) > 500 || input.SourceType == "" || len(input.SourceType) > 64 ||
		input.SourceID == "" || len(input.SourceID) > 128 || (input.TargetURL != "" && !strings.HasPrefix(input.TargetURL, "/")) {
		return ErrNotificationInvalidInput
	}
	if input.OccurredAt.IsZero() {
		input.OccurredAt = time.Now()
	}
	return nil
}

// validateNotificationRecipient 校验通知，并保持调用方约定的输入、输出和错误边界。
func validateNotificationRecipient(ctx context.Context, executor sqlExecutor, projectID, recipientUserID int64) error {
	var exists int
	err := executor.QueryRowContext(ctx, `SELECT 1 FROM users u
		JOIN user_roles ur ON ur.user_id=u.user_id
		JOIN roles r ON r.role_id=ur.role_id AND r.project_id=?
		WHERE u.user_id=? AND `+activeProjectUserWhere+` LIMIT 1`, projectID, recipientUserID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotificationRecipientUnavailable
	}
	return err
}

// writeNotificationAudit 写入通知审计，并保持调用方约定的输入、输出和错误边界。
func writeNotificationAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.NotificationAuditEvent, metadata map[string]any) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return nil
	}
	detail := map[string]any{"message": event.Detail}
	for key, value := range metadata {
		detail[key] = value
	}
	encoded, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, encoded)
	return err
}

// notificationDuplicate 执行通知，并保持调用方约定的输入、输出和错误边界。
func notificationDuplicate(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

// NotificationSourceID 执行通知标识，并保持调用方约定的输入、输出和错误边界。
func NotificationSourceID(parts ...any) string {
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		values = append(values, fmt.Sprint(part))
	}
	return strings.Join(values, ":")
}
