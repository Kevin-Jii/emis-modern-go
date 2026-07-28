// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：mass_casualty_members.go
// 功能说明：负责群伤成员相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/triage"
)

var _ triage.MassCasualtyMemberRepository = (*Store)(nil)

const massCasualtyMemberSelect = `m.member_id, m.project_id, m.event_id,
	COALESCE(di.info, e.event_type_code), m.external_patient_id, m.external_encounter_id,
	m.visit_card, m.patient_name, m.sex_code, m.age_value, m.age_unit_code,
	m.phone, m.family_address, m.preliminary_diagnosis, m.principal_name,
	m.destination_code, m.destination_name, m.triage_level_code, m.triage_level_name,
	m.department_code, m.department_name, m.bed_number, m.triage_nurse_name,
	m.responsible_doctor_name, m.remark, DATE_FORMAT(m.triaged_at, '%Y-%m-%d %H:%i:%s'),
	m.department_id, m.owner_user_id, m.status, m.version,
	DATE_FORMAT(m.create_time, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(m.update_time, '%Y-%m-%d %H:%i:%s')`

const massCasualtyMemberJoins = ` FROM mass_casualty_members m
	JOIN mass_casualty_events e ON e.event_id=m.event_id AND e.project_id=m.project_id
	LEFT JOIN project_dictionary_items di ON di.project_id=e.project_id
		AND di.type_code='QSSJ_TYPE' AND di.info_code=e.event_type_code AND di.status='0' `

// VisibleMassCasualtyEvent 执行可见群伤事件，并保持调用方约定的输入、输出和错误边界。
func (s *Store) VisibleMassCasualtyEvent(ctx context.Context, projectID, eventID int64, user model.User) (triage.MassCasualtyEvent, error) {
	return s.getMassCasualtyEvent(ctx, projectID, eventID, user)
}

// ListMassCasualtyMembers 查询群伤成员，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListMassCasualtyMembers(ctx context.Context, projectID, eventID int64, user model.User, query triage.MassCasualtyMemberQuery) (triage.MassCasualtyMemberPage, error) {
	if _, err := s.getMassCasualtyEvent(ctx, projectID, eventID, user); err != nil {
		return triage.MassCasualtyMemberPage{}, err
	}
	where := []string{"m.project_id=?", "m.event_id=?", "m.status='ACTIVE'", "e.status='ACTIVE'"}
	args := []any{projectID, eventID}
	if scope, scopeArgs := registrationScope(user, projectID, "m"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	return s.listMassCasualtyMembers(ctx, where, args, query.PageNum, query.PageSize)
}

// ListMassCasualtyStatistics 查询群伤统计，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListMassCasualtyStatistics(ctx context.Context, projectID int64, user model.User, query triage.MassCasualtyStatisticsQuery) (triage.MassCasualtyMemberPage, error) {
	where := []string{"m.project_id=?", "m.status='ACTIVE'", "e.status='ACTIVE'"}
	args := []any{projectID}
	if query.EventID > 0 {
		where = append(where, "m.event_id=?")
		args = append(args, query.EventID)
	}
	if query.StartDate != "" {
		where = append(where, "m.triaged_at>=?", "m.triaged_at<DATE_ADD(?, INTERVAL 1 DAY)")
		args = append(args, query.StartDate, query.EndDate)
	}
	for _, alias := range []string{"m", "e"} {
		if scope, scopeArgs := registrationScope(user, projectID, alias); scope != "" {
			where = append(where, scope)
			args = append(args, scopeArgs...)
		}
	}
	return s.listMassCasualtyMembers(ctx, where, args, query.PageNum, query.PageSize)
}

// CreateMassCasualtyMemberAudited 创建群伤成员；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreateMassCasualtyMemberAudited(ctx context.Context, projectID, eventID int64, user model.User, draft triage.MassCasualtyMemberDraft, event triage.AuditEvent) (triage.MassCasualtyMember, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return triage.MassCasualtyMember{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := ensureMassCasualtyEventAccessTx(ctx, tx, projectID, eventID, user); err != nil {
		return triage.MassCasualtyMember{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO mass_casualty_members(
		project_id, event_id, external_patient_id, external_encounter_id, visit_card,
		patient_name, sex_code, age_value, age_unit_code, phone, department_code,
		department_name, principal_name, triage_nurse_name, triaged_at,
		department_id, owner_user_id, status, version
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'ACTIVE', 1)`,
		projectID, eventID, draft.ExternalPatientID, draft.ExternalEncounterID, draft.VisitCard,
		draft.PatientName, draft.SexCode, draft.AgeValue, draft.AgeUnitCode, draft.Phone,
		draft.DepartmentCode, draft.DepartmentName, draft.PrincipalName, draft.TriageNurseName,
		draft.TriagedAt, user.DeptID, user.ID)
	if isDuplicateKey(err) {
		return triage.MassCasualtyMember{}, ErrConflict
	}
	if err != nil {
		return triage.MassCasualtyMember{}, err
	}
	memberID, err := result.LastInsertId()
	if err != nil {
		return triage.MassCasualtyMember{}, err
	}
	if err := refreshMassCasualtyPeopleCount(ctx, tx, projectID, eventID); err != nil {
		return triage.MassCasualtyMember{}, err
	}
	if err := writeTriageAudit(ctx, tx, user, event, map[string]any{"eventId": eventID, "memberId": memberID, "externalSystem": "MPI,HIS"}); err != nil {
		return triage.MassCasualtyMember{}, err
	}
	if err := tx.Commit(); err != nil {
		return triage.MassCasualtyMember{}, err
	}
	return s.getMassCasualtyMember(ctx, projectID, eventID, memberID, user)
}

// UpdateMassCasualtyMemberPrincipalAudited 更新群伤成员主要信息；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateMassCasualtyMemberPrincipalAudited(ctx context.Context, projectID, eventID, memberID int64, user model.User, input triage.MassCasualtyMemberPrincipalInput, event triage.AuditEvent) (triage.MassCasualtyMember, error) {
	if _, err := s.getMassCasualtyMember(ctx, projectID, eventID, memberID, user); err != nil {
		return triage.MassCasualtyMember{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return triage.MassCasualtyMember{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := ensureMassCasualtyEventAccessTx(ctx, tx, projectID, eventID, user); err != nil {
		return triage.MassCasualtyMember{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE mass_casualty_members
		SET principal_name=?, version=version+1
		WHERE member_id=? AND event_id=? AND project_id=? AND status='ACTIVE' AND version=?`,
		input.PrincipalName, memberID, eventID, projectID, input.Version)
	if err != nil {
		return triage.MassCasualtyMember{}, err
	}
	if err := expectAffected(result); err != nil {
		return triage.MassCasualtyMember{}, ErrConflict
	}
	if err := writeTriageAudit(ctx, tx, user, event, map[string]any{"eventId": eventID, "memberId": memberID}); err != nil {
		return triage.MassCasualtyMember{}, err
	}
	if err := tx.Commit(); err != nil {
		return triage.MassCasualtyMember{}, err
	}
	return s.getMassCasualtyMember(ctx, projectID, eventID, memberID, user)
}

// DeleteMassCasualtyMemberAudited 删除群伤成员；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeleteMassCasualtyMemberAudited(ctx context.Context, projectID, eventID, memberID, version int64, user model.User, event triage.AuditEvent) error {
	if _, err := s.getMassCasualtyMember(ctx, projectID, eventID, memberID, user); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := ensureMassCasualtyEventAccessTx(ctx, tx, projectID, eventID, user); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE mass_casualty_members
		SET status='DELETED', version=version+1
		WHERE member_id=? AND event_id=? AND project_id=? AND status='ACTIVE' AND version=?`,
		memberID, eventID, projectID, version)
	if err != nil {
		return err
	}
	if err := expectAffected(result); err != nil {
		return ErrConflict
	}
	if err := refreshMassCasualtyPeopleCount(ctx, tx, projectID, eventID); err != nil {
		return err
	}
	if err := writeTriageAudit(ctx, tx, user, event, map[string]any{"eventId": eventID, "memberId": memberID}); err != nil {
		return err
	}
	return tx.Commit()
}

// RecordMassCasualtyMemberAudit 记录群伤成员审计，并保持调用方约定的输入、输出和错误边界。
func (s *Store) RecordMassCasualtyMemberAudit(ctx context.Context, user model.User, event triage.AuditEvent, metadata map[string]any) error {
	return writeTriageAudit(ctx, s.db, user, event, metadata)
}

// listMassCasualtyMembers 查询群伤成员，并保持调用方约定的输入、输出和错误边界。
func (s *Store) listMassCasualtyMembers(ctx context.Context, where []string, args []any, pageNum, pageSize int) (triage.MassCasualtyMemberPage, error) {
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*)"+massCasualtyMemberJoins+"WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return triage.MassCasualtyMemberPage{}, fmt.Errorf("count mass casualty members: %w", err)
	}
	page := triage.MassCasualtyMemberPage{Rows: []triage.MassCasualtyMember{}, Total: total, PageNum: pageNum, PageSize: pageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := append(append([]any{}, args...), pageSize, (pageNum-1)*pageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+massCasualtyMemberSelect+massCasualtyMemberJoins+"WHERE "+whereSQL+" ORDER BY m.triaged_at DESC, m.member_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return triage.MassCasualtyMemberPage{}, fmt.Errorf("list mass casualty members: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		member, scanErr := scanMassCasualtyMember(rows)
		if scanErr != nil {
			return triage.MassCasualtyMemberPage{}, scanErr
		}
		page.Rows = append(page.Rows, member)
	}
	if err := rows.Err(); err != nil {
		return triage.MassCasualtyMemberPage{}, fmt.Errorf("iterate mass casualty members: %w", err)
	}
	return page, nil
}

// getMassCasualtyMember 读取群伤成员，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getMassCasualtyMember(ctx context.Context, projectID, eventID, memberID int64, user model.User) (triage.MassCasualtyMember, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+massCasualtyMemberSelect+massCasualtyMemberJoins+"WHERE m.project_id=? AND m.event_id=? AND m.member_id=? AND m.status='ACTIVE' AND e.status='ACTIVE'", projectID, eventID, memberID)
	member, err := scanMassCasualtyMember(row)
	if errors.Is(err, sql.ErrNoRows) {
		return triage.MassCasualtyMember{}, ErrNotFound
	}
	if err != nil {
		return triage.MassCasualtyMember{}, err
	}
	if !authz.CanAccessRow(user, projectID, member.DepartmentID, member.OwnerUserID) {
		return triage.MassCasualtyMember{}, ErrAccessDenied
	}
	if _, err := s.getMassCasualtyEvent(ctx, projectID, eventID, user); err != nil {
		return triage.MassCasualtyMember{}, err
	}
	return member, nil
}

// ensureMassCasualtyEventAccessTx 确保群伤事件；该函数在调用方提供的事务中运行，由调用方统一决定提交或回滚。
func ensureMassCasualtyEventAccessTx(ctx context.Context, tx *sql.Tx, projectID, eventID int64, user model.User) error {
	var departmentID, ownerUserID int64
	err := tx.QueryRowContext(ctx, `SELECT department_id, owner_user_id FROM mass_casualty_events
		WHERE project_id=? AND event_id=? AND status='ACTIVE' FOR UPDATE`, projectID, eventID).Scan(&departmentID, &ownerUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !authz.CanAccessRow(user, projectID, departmentID, ownerUserID) {
		return ErrAccessDenied
	}
	return nil
}

// refreshMassCasualtyPeopleCount 刷新群伤数量，并保持调用方约定的输入、输出和错误边界。
func refreshMassCasualtyPeopleCount(ctx context.Context, tx *sql.Tx, projectID, eventID int64) error {
	result, err := tx.ExecContext(ctx, `UPDATE mass_casualty_events
		SET people_count=(SELECT COUNT(*) FROM mass_casualty_members
			WHERE project_id=? AND event_id=? AND status='ACTIVE'), version=version+1
		WHERE project_id=? AND event_id=? AND status='ACTIVE'`, projectID, eventID, projectID, eventID)
	if err != nil {
		return err
	}
	if err := expectAffected(result); err != nil {
		return ErrNotFound
	}
	return nil
}

type massCasualtyMemberScanner interface {
	Scan(...any) error
}

// scanMassCasualtyMember 扫描并转换群伤成员，并保持调用方约定的输入、输出和错误边界。
func scanMassCasualtyMember(scanner massCasualtyMemberScanner) (triage.MassCasualtyMember, error) {
	var member triage.MassCasualtyMember
	if err := scanner.Scan(
		&member.ID, &member.ProjectID, &member.EventID, &member.EventName,
		&member.ExternalPatientID, &member.ExternalEncounterID, &member.VisitCard,
		&member.PatientName, &member.SexCode, &member.AgeValue, &member.AgeUnitCode,
		&member.Phone, &member.FamilyAddress, &member.PreliminaryDiagnosis, &member.PrincipalName,
		&member.DestinationCode, &member.DestinationName, &member.TriageLevelCode,
		&member.TriageLevelName, &member.DepartmentCode, &member.DepartmentName,
		&member.BedNumber, &member.TriageNurseName, &member.ResponsibleDoctorName,
		&member.Remark, &member.TriagedAt, &member.DepartmentID, &member.OwnerUserID,
		&member.Status, &member.Version, &member.CreatedAt, &member.UpdatedAt,
	); err != nil {
		return triage.MassCasualtyMember{}, err
	}
	return member, nil
}
