// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：personnel_maintenance.go
// 功能说明：负责人员维护相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package personnelstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"errors"
	"fmt"
	"strings"
)

var ErrPersonnelInvalid = errors.New("invalid personnel maintenance data")

const personnelStaffSelect = `p.staff_id, p.project_id, p.user_id, p.employee_no,
	COALESCE(NULLIF(p.display_name, ''), p.employee_no),
	COALESCE(p.sex, ''), COALESCE(p.phone, ''),
	COALESCE(p.department_id, 0), COALESCE(p.department_name, ''),
	COALESCE(p.role_keys, ''),
	p.position_name, p.identity_number, p.hierarchy_name, p.education_name,
	COALESCE(DATE_FORMAT(p.employment_date, '%Y-%m-%d'), ''),
	COALESCE(DATE_FORMAT(p.emergency_date, '%Y-%m-%d'), ''), COALESCE(p.work_history, ''),
	p.sort_num, p.department_id, p.owner_user_id, p.version,
	DATE_FORMAT(p.create_time, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(p.update_time, '%Y-%m-%d %H:%i:%s')`

const personnelShiftSelect = `s.shift_id, s.project_id, s.shift_name,
	TIME_FORMAT(s.start_time, '%H:%i'), TIME_FORMAT(s.end_time, '%H:%i'),
	s.foreground_color, s.background_color, s.font_size, s.is_bold,
	s.use_flag, s.sort_num, s.version,
	DATE_FORMAT(s.create_time, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(s.update_time, '%Y-%m-%d %H:%i:%s')`

const personnelHandoverSelect = `h.handover_id, h.project_id, h.handover_kind, h.shift_id,
	h.outgoing_employee_nos, h.outgoing_names, h.successor_employee_nos, h.successor_names,
	COALESCE(h.summary_text, ''), COALESCE(h.announcements, ''), h.details,
	COALESCE(DATE_FORMAT(h.affirmed_at, '%Y-%m-%d %H:%i:%s'), ''),
	'',
	'',
	h.department_id, h.owner_user_id, h.version,
	DATE_FORMAT(h.create_time, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(h.update_time, '%Y-%m-%d %H:%i:%s')`

const personnelMorningMeetingSelect = `m.meeting_id, m.project_id,
	DATE_FORMAT(m.meeting_date, '%Y-%m-%d'), m.source_reference, m.emg_seq, m.visit_card,
	m.bed_number, m.bed_place, m.patient_name, m.patient_sex, m.patient_age,
	m.admission_time, m.rescue_time, COALESCE(m.diagnosis, ''), COALESCE(m.chief_complaint, ''),
	COALESCE(m.special_items, ''), COALESCE(m.condition_change, ''),
	COALESCE(m.emergency_measures, ''), COALESCE(m.nursing_content, ''),
	m.department_id, m.owner_user_id, m.version,
	DATE_FORMAT(m.create_time, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(m.update_time, '%Y-%m-%d %H:%i:%s')`

type personnelScanner interface {
	Scan(...any) error
}

// ListPersonnelStaff 查询人员，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPersonnelStaff(ctx context.Context, projectID int64, user model.User, query model.PersonnelPageQuery) (model.PersonnelStaffPage, error) {
	normalizePersonnelPage(&query.PageNum, &query.PageSize)
	where := []string{"p.project_id=?", "p.status='ACTIVE'"}
	args := []any{projectID}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "p"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if condition := strings.TrimSpace(query.Condition); condition != "" {
		like := "%" + condition + "%"
		where = append(where, `(p.employee_no LIKE ? OR p.display_name LIKE ? OR
			p.position_name LIKE ? OR p.hierarchy_name LIKE ?)`)
		args = append(args, like, like, like, like)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM personnel_staff_profiles p WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return model.PersonnelStaffPage{}, fmt.Errorf("count personnel staff: %w", err)
	}
	page := model.PersonnelStaffPage{Rows: []model.PersonnelStaff{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, `SELECT `+personnelStaffSelect+`
		FROM personnel_staff_profiles p
		WHERE `+whereSQL+`
		ORDER BY p.sort_num, p.staff_id LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return model.PersonnelStaffPage{}, fmt.Errorf("list personnel staff: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		value, scanErr := scanPersonnelStaff(rows)
		if scanErr != nil {
			return model.PersonnelStaffPage{}, scanErr
		}
		page.Rows = append(page.Rows, value)
	}
	if err := rows.Err(); err != nil {
		return model.PersonnelStaffPage{}, fmt.Errorf("iterate personnel staff: %w", err)
	}
	return page, nil
}

// ListPersonnelCandidates 查询人员候选人员，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPersonnelCandidates(ctx context.Context, projectID int64, user model.User, query model.PersonnelPageQuery) (model.PersonnelCandidatePage, error) {
	normalizePersonnelPage(&query.PageNum, &query.PageSize)
	_ = ctx
	_ = projectID
	_ = user
	// New staff candidates come from the platform user directory, which the emergency database no longer queries.
	return model.PersonnelCandidatePage{Rows: []model.PersonnelCandidate{}, Total: 0, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

func (s *Store) AssignPersonnelStaffAudited(ctx context.Context, projectID int64, user model.User, employeeNumbers []string, event model.PersonnelAuditEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var nextSort int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_num), 0)+1
		FROM personnel_staff_profiles WHERE project_id=? AND status='ACTIVE'`, projectID).Scan(&nextSort); err != nil {
		return err
	}
	for _, employeeNo := range uniquePersonnelStrings(employeeNumbers) {
		userID, departmentID, err := personnelProjectUser(ctx, tx, projectID, employeeNo)
		if err != nil {
			return err
		}
		if !authz.CanAccessRow(user, projectID, departmentID, userID) {
			return ErrAccessDenied
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO personnel_staff_profiles(
			project_id, user_id, sort_num, department_id, owner_user_id, status, version
		) VALUES (?, ?, ?, ?, ?, 'ACTIVE', 1)`, projectID, userID, nextSort, departmentID, userID)
		if storehelper.IsDuplicateKey(err) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		nextSort++
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"employeeNumbers": uniquePersonnelStrings(employeeNumbers)}); err != nil {
		return err
	}
	return tx.Commit()
}

// UpdatePersonnelStaffAudited 更新人员；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdatePersonnelStaffAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelStaffUpdateInput, event model.PersonnelAuditEvent) (model.PersonnelStaff, error) {
	if _, err := s.getPersonnelStaff(ctx, projectID, input.StaffID, user); err != nil {
		return model.PersonnelStaff{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelStaff{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_staff_profiles SET
		display_name=?, sex=?, phone=?, position_name=?, identity_number=?, hierarchy_name=?,
		education_name=?, employment_date=?, emergency_date=?, work_history=?, version=version+1
		WHERE staff_id=? AND project_id=? AND status='ACTIVE' AND version=?`,
		input.DisplayName, input.Sex, input.Phone, input.Position, input.IdentityNo, input.Hierarchy,
		input.Education, personnelNullableString(input.EmploymentDate), personnelNullableString(input.EmergencyDate),
		input.WorkHistory, input.StaffID, projectID, input.Version)
	if err != nil {
		return model.PersonnelStaff{}, err
	}
	if err := storehelper.ExpectAffected(result); err != nil {
		return model.PersonnelStaff{}, ErrConflict
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"staffId": input.StaffID}); err != nil {
		return model.PersonnelStaff{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelStaff{}, err
	}
	return s.getPersonnelStaff(ctx, projectID, input.StaffID, user)
}

// DeletePersonnelStaffAudited 删除人员；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeletePersonnelStaffAudited(ctx context.Context, projectID, staffID, version int64, user model.User, event model.PersonnelAuditEvent) error {
	staff, err := s.getPersonnelStaff(ctx, projectID, staffID, user)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_staff_profiles
		SET status='DELETED', version=version+1
		WHERE staff_id=? AND project_id=? AND status='ACTIVE' AND version=?`, staffID, projectID, version)
	if err != nil {
		return err
	}
	if err := storehelper.ExpectAffected(result); err != nil {
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `UPDATE personnel_week_schedules
		SET shift_id=NULL, version=version+1
		WHERE project_id=? AND user_id=? AND status='ACTIVE' AND shift_id IS NOT NULL`, projectID, staff.UserID); err != nil {
		return err
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"staffId": staffID, "userId": staff.UserID}); err != nil {
		return err
	}
	return tx.Commit()
}

// ReorderPersonnelStaffAudited 调整顺序人员；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) ReorderPersonnelStaffAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelStaffOrderBatchInput, event model.PersonnelAuditEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, item := range input.Rows {
		var departmentID, ownerUserID int64
		if err := tx.QueryRowContext(ctx, `SELECT department_id, owner_user_id
			FROM personnel_staff_profiles WHERE staff_id=? AND project_id=? AND status='ACTIVE'`, item.StaffID, projectID).
			Scan(&departmentID, &ownerUserID); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if !authz.CanAccessRow(user, projectID, departmentID, ownerUserID) {
			return ErrAccessDenied
		}
		result, err := tx.ExecContext(ctx, `UPDATE personnel_staff_profiles SET sort_num=?, version=version+1
			WHERE staff_id=? AND project_id=? AND status='ACTIVE' AND version=?`, item.SortNumber, item.StaffID, projectID, item.Version)
		if err != nil {
			return err
		}
		if err := storehelper.ExpectAffected(result); err != nil {
			return ErrConflict
		}
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"count": len(input.Rows)}); err != nil {
		return err
	}
	return tx.Commit()
}
