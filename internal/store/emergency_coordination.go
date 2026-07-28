// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：emergency_coordination.go
// 功能说明：负责急诊协同相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"

	"emis-unified-go/internal/model"
)

const emergencyCoordinationSelect = `SELECT
	r.record_id, r.project_id, r.record_kind, r.record_code, r.emg_seq,
	p.cst_nam, p.vst_cad, r.title, r.status, r.priority, r.current_node,
	r.location, COALESCE(r.assigned_user_id, 0),
	COALESCE(NULLIF(u.real_name, ''), NULLIF(u.nick_name, ''), u.user_name, ''),
	r.department_id, r.owner_user_id,
	COALESCE(DATE_FORMAT(r.due_at, '%Y-%m-%d %H:%i:%s'), ''),
	DATE_FORMAT(r.occurred_at, '%Y-%m-%d %H:%i:%s'),
	COALESCE(DATE_FORMAT(r.closed_at, '%Y-%m-%d %H:%i:%s'), ''),
	r.details, r.version,
	DATE_FORMAT(r.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(r.update_time, '%Y-%m-%d %H:%i:%s')
	FROM emergency_coordination_records r
	JOIN patients p ON p.project_id=r.project_id AND p.emg_seq=r.emg_seq AND p.deleted_at IS NULL
	LEFT JOIN users u ON u.user_id=r.assigned_user_id`

type emergencyLockedRecord struct {
	ID             int64
	Kind           model.EmergencyCoordinationKind
	EmgSeq         int64
	RecordCode     string
	Status         string
	CurrentNode    string
	AssignedUserID int64
	Version        int64
}

type emergencyPatientScope struct {
	DepartmentID int64
	OwnerUserID  int64
	Name         string
	VisitCard    string
}

// ListEmergencyCoordinationRecords 查询急诊协同记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListEmergencyCoordinationRecords(
	ctx context.Context,
	projectID int64,
	kind model.EmergencyCoordinationKind,
	user model.User,
	query model.EmergencyCoordinationQuery,
) (model.EmergencyCoordinationPage, error) {
	if s == nil || s.db == nil {
		return model.EmergencyCoordinationPage{}, errors.New("emergency coordination database is unavailable")
	}
	if projectID <= 0 {
		return model.EmergencyCoordinationPage{}, errors.New("project is required")
	}
	query = normalizeEmergencyQuery(query)
	where, args := emergencyCoordinationWhere(user, projectID, kind, query)
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM emergency_coordination_records r
		JOIN patients p ON p.project_id=r.project_id AND p.emg_seq=r.emg_seq AND p.deleted_at IS NULL
		WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return model.EmergencyCoordinationPage{}, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, emergencyCoordinationSelect+` WHERE `+whereSQL+`
		ORDER BY CASE WHEN r.closed_at IS NULL THEN 0 ELSE 1 END,
			r.priority ASC, COALESCE(r.due_at, r.occurred_at) ASC, r.record_id DESC
		LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return model.EmergencyCoordinationPage{}, err
	}
	defer rows.Close()
	result := model.EmergencyCoordinationPage{
		Rows: make([]model.EmergencyCoordinationRecord, 0), Total: total,
		PageNum: query.PageNum, PageSize: query.PageSize,
	}
	for rows.Next() {
		record, scanErr := scanEmergencyCoordinationRecord(rows)
		if scanErr != nil {
			return model.EmergencyCoordinationPage{}, scanErr
		}
		result.Rows = append(result.Rows, record)
	}
	return result, rows.Err()
}

// GetEmergencyCoordinationRecord 读取急诊协同记录，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetEmergencyCoordinationRecord(
	ctx context.Context,
	projectID, recordID int64,
	kind model.EmergencyCoordinationKind,
	user model.User,
) (model.EmergencyCoordinationRecord, error) {
	where, args := emergencyCoordinationWhere(user, projectID, kind, model.EmergencyCoordinationQuery{})
	where = append(where, "r.record_id=?")
	args = append(args, recordID)
	record, err := scanEmergencyCoordinationRecord(s.db.QueryRowContext(
		ctx, emergencyCoordinationSelect+" WHERE "+strings.Join(where, " AND "), args...,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return model.EmergencyCoordinationRecord{}, ErrNotFound
	}
	return record, err
}

// ListEmergencyCoordinationEvents 查询急诊协同事件，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListEmergencyCoordinationEvents(
	ctx context.Context,
	projectID, recordID int64,
	kind model.EmergencyCoordinationKind,
	user model.User,
) ([]model.EmergencyCoordinationEvent, error) {
	if _, err := s.GetEmergencyCoordinationRecord(ctx, projectID, recordID, kind, user); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT event_id, project_id, record_id, event_type,
		from_status, to_status, node, note, details, actor_user_id, actor_name,
		DATE_FORMAT(event_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s')
		FROM emergency_coordination_events
		WHERE project_id=? AND record_id=?
		ORDER BY event_at, event_id`, projectID, recordID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.EmergencyCoordinationEvent, 0)
	for rows.Next() {
		var item model.EmergencyCoordinationEvent
		var details []byte
		if err := rows.Scan(
			&item.ID, &item.ProjectID, &item.RecordID, &item.EventType,
			&item.FromStatus, &item.ToStatus, &item.Node, &item.Note, &details,
			&item.ActorID, &item.ActorName, &item.EventAt, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.Details = decodeEmergencyDetails(details)
		items = append(items, item)
	}
	return items, rows.Err()
}

// CreateEmergencyCoordinationRecordAudited 创建急诊协同记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreateEmergencyCoordinationRecordAudited(
	ctx context.Context,
	projectID int64,
	kind model.EmergencyCoordinationKind,
	user model.User,
	input model.EmergencyCoordinationRecordInput,
	event model.EmergencyCoordinationAuditEvent,
) (model.EmergencyCoordinationRecord, error) {
	if err := model.NormalizeEmergencyRecordInput(&input); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if _, ok := model.EmergencyModuleForKind(kind); !ok {
		return model.EmergencyCoordinationRecord{}, errors.New("unsupported emergency coordination kind")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()
	patient, err := lockVisibleEmergencyPatient(ctx, tx, projectID, input.EmgSeq, user)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if err := validateEmergencyAssignee(ctx, tx, projectID, input.AssignedUserID); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	recordCode := input.RecordCode
	if recordCode == "" {
		recordCode, err = newEmergencyRecordCode(kind)
		if err != nil {
			return model.EmergencyCoordinationRecord{}, err
		}
	}
	details, err := encodeEmergencyDetails(input.Details)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO emergency_coordination_records(
		project_id, record_kind, record_code, emg_seq, title, status, priority,
		current_node, location, assigned_user_id, department_id, owner_user_id,
		due_at, occurred_at, details
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, kind, recordCode, input.EmgSeq, input.Title, model.EmergencyInitialStatus(kind), input.Priority,
		input.CurrentNode, input.Location, nullableEmergencyID(input.AssignedUserID), patient.DepartmentID, patient.OwnerUserID,
		nullableEmergencyTime(input.DueAt), input.OccurredAt, details,
	)
	if err != nil {
		var mysqlError *mysql.MySQLError
		if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
			return model.EmergencyCoordinationRecord{}, ErrConflict
		}
		return model.EmergencyCoordinationRecord{}, err
	}
	recordID, err := result.LastInsertId()
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if _, err := insertEmergencyCoordinationEvent(ctx, tx, user, projectID, recordID,
		model.EmergencyCoordinationEventInput{
			EventType: "CREATED", Node: input.CurrentNode, Note: event.Detail,
			EventAt: input.OccurredAt, Details: map[string]any{"recordCode": recordCode},
		}, "", model.EmergencyInitialStatus(kind)); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if kind == model.EmergencyKindCriticalValue && input.AssignedUserID > 0 {
		if err := insertEmergencyCriticalNotification(ctx, tx, projectID, input.AssignedUserID, recordID, recordCode, input.Title, "CREATED"); err != nil {
			return model.EmergencyCoordinationRecord{}, err
		}
	}
	if err := writeEmergencyCoordinationAudit(ctx, tx, user, event, map[string]any{
		"recordId": recordID, "recordCode": recordCode, "kind": kind, "emgSeq": input.EmgSeq,
	}); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	return s.GetEmergencyCoordinationRecord(ctx, projectID, recordID, kind, user)
}

// UpdateEmergencyCoordinationRecordAudited 更新急诊协同记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateEmergencyCoordinationRecordAudited(
	ctx context.Context,
	projectID, recordID int64,
	kind model.EmergencyCoordinationKind,
	user model.User,
	input model.EmergencyCoordinationUpdateInput,
	event model.EmergencyCoordinationAuditEvent,
) (model.EmergencyCoordinationRecord, error) {
	if err := model.NormalizeEmergencyUpdateInput(&input); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockEmergencyCoordinationRecord(ctx, tx, projectID, recordID, kind, user)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if current.Version != input.Version {
		return model.EmergencyCoordinationRecord{}, ErrConflict
	}
	if err := validateEmergencyAssignee(ctx, tx, projectID, input.AssignedUserID); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	details, err := encodeEmergencyDetails(input.Details)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE emergency_coordination_records SET
		title=?, priority=?, current_node=?, location=?, assigned_user_id=?, due_at=?, details=?, version=version+1
		WHERE project_id=? AND record_id=? AND record_kind=? AND version=?`,
		input.Title, input.Priority, input.CurrentNode, input.Location, nullableEmergencyID(input.AssignedUserID),
		nullableEmergencyTime(input.DueAt), details, projectID, recordID, kind, input.Version,
	)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if err := requireEmergencyCoordinationRow(result); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if _, err := insertEmergencyCoordinationEvent(ctx, tx, user, projectID, recordID,
		model.EmergencyCoordinationEventInput{
			EventType: "UPDATED", Node: input.CurrentNode, Note: event.Detail,
			EventAt: time.Now().Format("2006-01-02 15:04:05"),
		}, current.Status, current.Status); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if kind == model.EmergencyKindCriticalValue && input.AssignedUserID > 0 && input.AssignedUserID != current.AssignedUserID {
		if err := insertEmergencyCriticalNotification(ctx, tx, projectID, input.AssignedUserID, recordID, current.RecordCode, input.Title, fmt.Sprintf("ASSIGNED_%d", input.Version+1)); err != nil {
			return model.EmergencyCoordinationRecord{}, err
		}
	}
	if err := writeEmergencyCoordinationAudit(ctx, tx, user, event, map[string]any{
		"recordId": recordID, "kind": kind, "version": input.Version,
	}); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	return s.GetEmergencyCoordinationRecord(ctx, projectID, recordID, kind, user)
}

// TransitionEmergencyCoordinationRecordAudited 流转急诊协同记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) TransitionEmergencyCoordinationRecordAudited(
	ctx context.Context,
	projectID, recordID int64,
	kind model.EmergencyCoordinationKind,
	user model.User,
	input model.EmergencyCoordinationTransitionInput,
	event model.EmergencyCoordinationAuditEvent,
) (model.EmergencyCoordinationRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockEmergencyCoordinationRecord(ctx, tx, projectID, recordID, kind, user)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if err := model.NormalizeEmergencyTransitionInput(kind, current.Status, &input); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if current.Version != input.Version {
		return model.EmergencyCoordinationRecord{}, ErrConflict
	}
	currentNode := current.CurrentNode
	if input.CurrentNode != "" {
		currentNode = input.CurrentNode
	}
	closedAt := any(nil)
	if model.EmergencyStatusIsTerminal(input.TargetStatus) {
		closedAt = input.EventAt
	}
	result, err := tx.ExecContext(ctx, `UPDATE emergency_coordination_records SET
		status=?, current_node=?, closed_at=?, version=version+1
		WHERE project_id=? AND record_id=? AND record_kind=? AND version=?`,
		input.TargetStatus, currentNode, closedAt, projectID, recordID, kind, input.Version,
	)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if err := requireEmergencyCoordinationRow(result); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if _, err := insertEmergencyCoordinationEvent(ctx, tx, user, projectID, recordID,
		model.EmergencyCoordinationEventInput{
			EventType: input.EventType, Node: currentNode, Note: input.Note,
			EventAt: input.EventAt, Details: input.Details,
		}, current.Status, input.TargetStatus); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if kind == model.EmergencyKindCriticalValue && input.TargetStatus == "ESCALATED" && current.AssignedUserID > 0 {
		if err := insertEmergencyCriticalNotification(ctx, tx, projectID, current.AssignedUserID, recordID, current.RecordCode,
			"危急值已升级，请立即处理", fmt.Sprintf("ESCALATED_%d", input.Version+1)); err != nil {
			return model.EmergencyCoordinationRecord{}, err
		}
	}
	if err := writeEmergencyCoordinationAudit(ctx, tx, user, event, map[string]any{
		"recordId": recordID, "kind": kind, "fromStatus": current.Status,
		"toStatus": input.TargetStatus, "version": input.Version,
	}); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	return s.GetEmergencyCoordinationRecord(ctx, projectID, recordID, kind, user)
}

// AppendEmergencyCoordinationEventAudited 追加急诊协同事件；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) AppendEmergencyCoordinationEventAudited(
	ctx context.Context,
	projectID, recordID int64,
	kind model.EmergencyCoordinationKind,
	user model.User,
	input model.EmergencyCoordinationEventInput,
	event model.EmergencyCoordinationAuditEvent,
) (model.EmergencyCoordinationEvent, error) {
	if err := model.NormalizeEmergencyEventInput(&input); err != nil {
		return model.EmergencyCoordinationEvent{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.EmergencyCoordinationEvent{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := lockEmergencyCoordinationRecord(ctx, tx, projectID, recordID, kind, user)
	if err != nil {
		return model.EmergencyCoordinationEvent{}, err
	}
	if current.Version != input.Version {
		return model.EmergencyCoordinationEvent{}, ErrConflict
	}
	currentNode := current.CurrentNode
	if input.Node != "" {
		currentNode = input.Node
	}
	result, err := tx.ExecContext(ctx, `UPDATE emergency_coordination_records SET
		current_node=?, version=version+1
		WHERE project_id=? AND record_id=? AND record_kind=? AND version=?`,
		currentNode, projectID, recordID, kind, input.Version,
	)
	if err != nil {
		return model.EmergencyCoordinationEvent{}, err
	}
	if err := requireEmergencyCoordinationRow(result); err != nil {
		return model.EmergencyCoordinationEvent{}, err
	}
	eventID, err := insertEmergencyCoordinationEvent(ctx, tx, user, projectID, recordID, input, current.Status, current.Status)
	if err != nil {
		return model.EmergencyCoordinationEvent{}, err
	}
	if err := writeEmergencyCoordinationAudit(ctx, tx, user, event, map[string]any{
		"recordId": recordID, "eventId": eventID, "kind": kind, "eventType": input.EventType,
	}); err != nil {
		return model.EmergencyCoordinationEvent{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.EmergencyCoordinationEvent{}, err
	}
	items, err := s.ListEmergencyCoordinationEvents(ctx, projectID, recordID, kind, user)
	if err != nil {
		return model.EmergencyCoordinationEvent{}, err
	}
	for _, item := range items {
		if item.ID == eventID {
			return item, nil
		}
	}
	return model.EmergencyCoordinationEvent{}, ErrNotFound
}

// EmergencyCoordinationSummary 生成急诊协同汇总，并保持调用方约定的输入、输出和错误边界。
func (s *Store) EmergencyCoordinationSummary(
	ctx context.Context,
	projectID int64,
	kinds []model.EmergencyCoordinationKind,
	user model.User,
) ([]model.EmergencyCoordinationSummaryItem, error) {
	if len(kinds) == 0 {
		return []model.EmergencyCoordinationSummaryItem{}, nil
	}
	where := []string{"r.project_id=?"}
	args := []any{projectID}
	placeholders := make([]string, len(kinds))
	for index, kind := range kinds {
		placeholders[index] = "?"
		args = append(args, kind)
	}
	where = append(where, "r.record_kind IN ("+strings.Join(placeholders, ",")+")")
	appendEmergencyRecordScope(&where, &args, user, projectID)
	rows, err := s.db.QueryContext(ctx, `SELECT r.record_kind, r.status, COUNT(*),
		SUM(CASE WHEN r.closed_at IS NULL AND r.due_at IS NOT NULL AND r.due_at<NOW() THEN 1 ELSE 0 END)
		FROM emergency_coordination_records r
		JOIN patients p ON p.project_id=r.project_id AND p.emg_seq=r.emg_seq AND p.deleted_at IS NULL
		WHERE `+strings.Join(where, " AND ")+`
		GROUP BY r.record_kind, r.status ORDER BY r.record_kind, r.status`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.EmergencyCoordinationSummaryItem, 0)
	for rows.Next() {
		var item model.EmergencyCoordinationSummaryItem
		if err := rows.Scan(&item.Kind, &item.Status, &item.Count, &item.Overdue); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// emergencyCoordinationWhere 执行急诊协同筛选条件，并保持调用方约定的输入、输出和错误边界。
func emergencyCoordinationWhere(
	user model.User,
	projectID int64,
	kind model.EmergencyCoordinationKind,
	query model.EmergencyCoordinationQuery,
) ([]string, []any) {
	where := []string{"r.project_id=?", "r.record_kind=?"}
	args := []any{projectID, kind}
	appendEmergencyRecordScope(&where, &args, user, projectID)
	if query.EmgSeq > 0 {
		where = append(where, "r.emg_seq=?")
		args = append(args, query.EmgSeq)
	}
	if query.Status != "" {
		where = append(where, "r.status=?")
		args = append(args, strings.ToUpper(query.Status))
	}
	if query.Priority > 0 {
		where = append(where, "r.priority=?")
		args = append(args, query.Priority)
	}
	if query.Keyword != "" {
		where = append(where, "(r.title LIKE ? OR r.record_code LIKE ? OR p.cst_nam LIKE ? OR p.vst_cad LIKE ?)")
		keyword := "%" + query.Keyword + "%"
		args = append(args, keyword, keyword, keyword, keyword)
	}
	return where, args
}

// appendEmergencyRecordScope 追加急诊记录数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func appendEmergencyRecordScope(where *[]string, args *[]any, user model.User, projectID int64) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return
	}
	grants := user.ProjectDataScopes[projectID]
	if len(grants) == 0 {
		*where = append(*where, "1=0")
		return
	}
	clauses := make([]string, 0)
	for _, grant := range grants {
		switch grant.Scope {
		case "ALL":
			return
		case "SELF":
			clauses = append(clauses, "r.owner_user_id=?")
			*args = append(*args, user.ID)
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			if len(grant.DepartmentIDs) == 0 {
				continue
			}
			placeholders := make([]string, len(grant.DepartmentIDs))
			for index, departmentID := range grant.DepartmentIDs {
				placeholders[index] = "?"
				*args = append(*args, departmentID)
			}
			clauses = append(clauses, "r.department_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		*where = append(*where, "1=0")
		return
	}
	*where = append(*where, "("+strings.Join(clauses, " OR ")+")")
}

// normalizeEmergencyQuery 归一化急诊查询，并保持调用方约定的输入、输出和错误边界。
func normalizeEmergencyQuery(query model.EmergencyCoordinationQuery) model.EmergencyCoordinationQuery {
	query.Status = strings.ToUpper(strings.TrimSpace(query.Status))
	query.Keyword = strings.TrimSpace(query.Keyword)
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 20
	}
	if query.PageSize > 100 {
		query.PageSize = 100
	}
	return query
}

// scanEmergencyCoordinationRecord 扫描并转换急诊协同记录，并保持调用方约定的输入、输出和错误边界。
func scanEmergencyCoordinationRecord(scanner interface{ Scan(...any) error }) (model.EmergencyCoordinationRecord, error) {
	var record model.EmergencyCoordinationRecord
	var details []byte
	err := scanner.Scan(
		&record.ID, &record.ProjectID, &record.Kind, &record.RecordCode, &record.EmgSeq,
		&record.PatientName, &record.VisitCard, &record.Title, &record.Status, &record.Priority,
		&record.CurrentNode, &record.Location, &record.AssignedUserID, &record.AssignedName,
		&record.DepartmentID, &record.OwnerUserID, &record.DueAt, &record.OccurredAt,
		&record.ClosedAt, &details, &record.Version, &record.CreatedAt, &record.UpdatedAt,
	)
	if err != nil {
		return model.EmergencyCoordinationRecord{}, err
	}
	record.Details = decodeEmergencyDetails(details)
	return record, nil
}

// lockVisibleEmergencyPatient 锁定可见急诊患者，并保持调用方约定的输入、输出和错误边界。
func lockVisibleEmergencyPatient(ctx context.Context, tx *sql.Tx, projectID, emgSeq int64, user model.User) (emergencyPatientScope, error) {
	where := []string{"project_id=?", "emg_seq=?", "deleted_at IS NULL"}
	args := []any{projectID, emgSeq}
	if scope, scopeArgs := patientScope(user, projectID); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	var patient emergencyPatientScope
	err := tx.QueryRowContext(ctx, `SELECT department_id, owner_user_id, cst_nam, vst_cad
		FROM patients WHERE `+strings.Join(where, " AND ")+` FOR UPDATE`, args...).Scan(
		&patient.DepartmentID, &patient.OwnerUserID, &patient.Name, &patient.VisitCard,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return emergencyPatientScope{}, ErrNotFound
	}
	return patient, err
}

// lockEmergencyCoordinationRecord 锁定急诊协同记录，并保持调用方约定的输入、输出和错误边界。
func lockEmergencyCoordinationRecord(
	ctx context.Context,
	tx *sql.Tx,
	projectID, recordID int64,
	kind model.EmergencyCoordinationKind,
	user model.User,
) (emergencyLockedRecord, error) {
	where := []string{"r.project_id=?", "r.record_id=?", "r.record_kind=?"}
	args := []any{projectID, recordID, kind}
	appendEmergencyRecordScope(&where, &args, user, projectID)
	var current emergencyLockedRecord
	err := tx.QueryRowContext(ctx, `SELECT r.record_id, r.record_kind, r.emg_seq, r.record_code,
		r.status, r.current_node, COALESCE(r.assigned_user_id, 0), r.version
		FROM emergency_coordination_records r
		WHERE `+strings.Join(where, " AND ")+` FOR UPDATE`, args...).Scan(
		&current.ID, &current.Kind, &current.EmgSeq, &current.RecordCode,
		&current.Status, &current.CurrentNode, &current.AssignedUserID, &current.Version,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return emergencyLockedRecord{}, ErrNotFound
	}
	return current, err
}

// validateEmergencyAssignee 校验急诊，并保持调用方约定的输入、输出和错误边界。
func validateEmergencyAssignee(ctx context.Context, executor sqlExecutor, projectID, userID int64) error {
	if userID == 0 {
		return nil
	}
	var exists int
	err := executor.QueryRowContext(ctx, `SELECT 1 FROM users u
		WHERE u.user_id=? AND u.status='0' AND EXISTS (
			SELECT 1 FROM user_roles ur JOIN roles r ON r.role_id=ur.role_id
			WHERE ur.user_id=u.user_id AND r.project_id=? AND r.status='0'
			  AND (ur.valid_from IS NULL OR ur.valid_from<=NOW())
			  AND (ur.valid_until IS NULL OR ur.valid_until>NOW())
		) LIMIT 1`, userID, projectID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("assigned user is not an active project member")
	}
	return err
}

// insertEmergencyCoordinationEvent 执行急诊协同事件，并保持调用方约定的输入、输出和错误边界。
func insertEmergencyCoordinationEvent(
	ctx context.Context,
	executor sqlExecutor,
	user model.User,
	projectID, recordID int64,
	input model.EmergencyCoordinationEventInput,
	fromStatus, toStatus string,
) (int64, error) {
	details, err := encodeEmergencyDetails(input.Details)
	if err != nil {
		return 0, err
	}
	actorName := strings.TrimSpace(user.RealName)
	if actorName == "" {
		actorName = strings.TrimSpace(user.NickName)
	}
	if actorName == "" {
		actorName = user.Username
	}
	result, err := executor.ExecContext(ctx, `INSERT INTO emergency_coordination_events(
		project_id, record_id, event_type, from_status, to_status, node, note,
		details, actor_user_id, actor_name, event_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, projectID, recordID,
		input.EventType, fromStatus, toStatus, input.Node, input.Note, details,
		user.ID, actorName, input.EventAt,
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// insertEmergencyCriticalNotification 执行急诊通知，并保持调用方约定的输入、输出和错误边界。
func insertEmergencyCriticalNotification(
	ctx context.Context,
	executor sqlExecutor,
	projectID, recipientUserID, recordID int64,
	recordCode, title, suffix string,
) error {
	_, err := executor.ExecContext(ctx, `INSERT INTO user_notifications(
		project_id, recipient_user_id, category, severity, title, content,
		target_url, source_type, source_id, occurred_at, status
	) VALUES (?, ?, 'CRITICAL_VALUE', 'CRITICAL', ?, ?, ?, 'EMERGENCY_CRITICAL_VALUE', ?, NOW(), 'ACTIVE')`,
		projectID, recipientUserID, title, "危急值记录 "+recordCode+" 等待处理",
		fmt.Sprintf("/emergency/critical-values?recordId=%d", recordID), recordCode+":"+suffix,
	)
	return err
}

// writeEmergencyCoordinationAudit 写入急诊协同审计，并保持调用方约定的输入、输出和错误边界。
func writeEmergencyCoordinationAudit(
	ctx context.Context,
	executor sqlExecutor,
	user model.User,
	event model.EmergencyCoordinationAuditEvent,
	metadata map[string]any,
) error {
	if event.Module == "" || event.Action == "" {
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
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(
		user_id, username, module, action, method, path, ip, detail
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module,
		event.Action, event.Method, event.Path, event.IP, encoded,
	)
	return err
}

// encodeEmergencyDetails 编码急诊详情，并保持调用方约定的输入、输出和错误边界。
func encodeEmergencyDetails(details map[string]any) ([]byte, error) {
	if details == nil {
		details = map[string]any{}
	}
	encoded, err := json.Marshal(details)
	if err != nil {
		return nil, errors.New("details must be a JSON object")
	}
	if len(encoded) > 256*1024 {
		return nil, errors.New("details exceeds the 256 KiB limit")
	}
	return encoded, nil
}

// decodeEmergencyDetails 解码急诊详情，并保持调用方约定的输入、输出和错误边界。
func decodeEmergencyDetails(encoded []byte) map[string]any {
	result := make(map[string]any)
	if len(encoded) == 0 || json.Unmarshal(encoded, &result) != nil {
		return map[string]any{}
	}
	return result
}

// newEmergencyRecordCode 创建急诊记录编码，并保持调用方约定的输入、输出和错误边界。
func newEmergencyRecordCode(kind model.EmergencyCoordinationKind) (string, error) {
	bytes := make([]byte, 6)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	prefix := map[model.EmergencyCoordinationKind]string{
		model.EmergencyKindPatientFlow: "FLOW", model.EmergencyKindTriageQueue: "QUEUE",
		model.EmergencyKindGreenPathway: "PATH", model.EmergencyKindCriticalValue: "CRIT",
		model.EmergencyKindResuscitation: "RESC", model.EmergencyKindDisposition: "DISP",
	}[kind]
	return fmt.Sprintf("%s-%s-%s", prefix, time.Now().Format("20060102150405"), strings.ToUpper(hex.EncodeToString(bytes))), nil
}

// requireEmergencyCoordinationRow 校验并取得急诊协同，并保持调用方约定的输入、输出和错误边界。
func requireEmergencyCoordinationRow(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrConflict
	}
	return nil
}

// nullableEmergencyID 执行急诊标识，并保持调用方约定的输入、输出和错误边界。
func nullableEmergencyID(value int64) any {
	if value <= 0 {
		return nil
	}
	return value
}

// nullableEmergencyTime 执行急诊，并保持调用方约定的输入、输出和错误边界。
func nullableEmergencyTime(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}
