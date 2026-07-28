// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：personnel_maintenance.go
// 功能说明：负责人员维护相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

var ErrPersonnelInvalid = errors.New("invalid personnel maintenance data")

const personnelStaffSelect = `p.staff_id, p.project_id, u.user_id, u.employee_no,
	COALESCE(NULLIF(p.display_name, ''), NULLIF(u.real_name, ''), NULLIF(u.nick_name, ''), u.user_name),
	COALESCE(NULLIF(p.sex, ''), u.sex), COALESCE(NULLIF(p.phone, ''), u.phonenumber, ''),
	COALESCE(d.dept_id, 0), COALESCE(d.dept_name, ''),
	COALESCE(GROUP_CONCAT(DISTINCT r.role_key ORDER BY r.role_key SEPARATOR ','), ''),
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
	COALESCE(creator.employee_no, ''),
	COALESCE(NULLIF(creator.real_name, ''), NULLIF(creator.nick_name, ''), creator.user_name, ''),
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
	if scope, scopeArgs := registrationScope(user, projectID, "p"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if condition := strings.TrimSpace(query.Condition); condition != "" {
		like := "%" + condition + "%"
		where = append(where, `(u.employee_no LIKE ? OR u.user_name LIKE ? OR u.real_name LIKE ? OR
			p.display_name LIKE ? OR p.position_name LIKE ? OR p.hierarchy_name LIKE ?)`)
		args = append(args, like, like, like, like, like, like)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM personnel_staff_profiles p
		JOIN users u ON u.user_id=p.user_id WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return model.PersonnelStaffPage{}, fmt.Errorf("count personnel staff: %w", err)
	}
	page := model.PersonnelStaffPage{Rows: []model.PersonnelStaff{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := []any{projectID, projectID}
	listArgs = append(listArgs, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, `SELECT `+personnelStaffSelect+`
		FROM personnel_staff_profiles p
		JOIN users u ON u.user_id=p.user_id
		LEFT JOIN departments d ON d.dept_id=u.dept_id AND d.project_id=?
		LEFT JOIN user_roles ur ON ur.user_id=u.user_id
			AND (ur.valid_from IS NULL OR ur.valid_from<=CURRENT_TIMESTAMP)
			AND (ur.valid_until IS NULL OR ur.valid_until>=CURRENT_TIMESTAMP)
		LEFT JOIN roles r ON r.role_id=ur.role_id AND r.project_id=? AND r.status='0'
		WHERE `+whereSQL+`
		GROUP BY p.staff_id, u.user_id, d.dept_id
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
	where, args := personnelCandidateWhere(projectID, user, query.Condition)
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users u WHERE "+where, args...).Scan(&total); err != nil {
		return model.PersonnelCandidatePage{}, fmt.Errorf("count personnel candidates: %w", err)
	}
	page := model.PersonnelCandidatePage{Rows: []model.PersonnelCandidate{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := []any{projectID, projectID}
	listArgs = append(listArgs, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, `SELECT u.user_id, u.employee_no,
		COALESCE(NULLIF(u.real_name, ''), NULLIF(u.nick_name, ''), u.user_name), u.sex,
		COALESCE(u.phonenumber, ''), COALESCE(d.dept_id, 0), COALESCE(d.dept_name, ''),
		COALESCE(GROUP_CONCAT(DISTINCT r.role_key ORDER BY r.role_key SEPARATOR ','), '')
		FROM users u
		LEFT JOIN departments d ON d.dept_id=u.dept_id AND d.project_id=?
		LEFT JOIN user_roles ur ON ur.user_id=u.user_id
			AND (ur.valid_from IS NULL OR ur.valid_from<=CURRENT_TIMESTAMP)
			AND (ur.valid_until IS NULL OR ur.valid_until>=CURRENT_TIMESTAMP)
		LEFT JOIN roles r ON r.role_id=ur.role_id AND r.project_id=? AND r.status='0'
		WHERE `+where+`
		GROUP BY u.user_id, d.dept_id
		ORDER BY COALESCE(d.order_num, 2147483647), u.employee_no LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return model.PersonnelCandidatePage{}, fmt.Errorf("list personnel candidates: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var value model.PersonnelCandidate
		var roleKeys string
		if err := rows.Scan(&value.UserID, &value.EmpID, &value.EmpName, &value.Sex, &value.Phone,
			&value.DepartmentID, &value.Department, &roleKeys); err != nil {
			return model.PersonnelCandidatePage{}, err
		}
		value.RoleKeys = splitPersonnelCSV(roleKeys)
		page.Rows = append(page.Rows, value)
	}
	if err := rows.Err(); err != nil {
		return model.PersonnelCandidatePage{}, err
	}
	return page, nil
}

// AssignPersonnelStaffAudited 分配人员；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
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
		if isDuplicateKey(err) {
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
	if err := expectAffected(result); err != nil {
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
	if err := expectAffected(result); err != nil {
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
		if err := expectAffected(result); err != nil {
			return ErrConflict
		}
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"count": len(input.Rows)}); err != nil {
		return err
	}
	return tx.Commit()
}

// ListPersonnelShifts 查询人员班次，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPersonnelShifts(ctx context.Context, projectID int64, query model.PersonnelShiftQuery) (model.PersonnelShiftPage, error) {
	normalizePersonnelPage(&query.PageNum, &query.PageSize)
	where := []string{"s.project_id=?", "s.status='ACTIVE'"}
	args := []any{projectID}
	if query.UseFlag != nil {
		where, args = append(where, "s.use_flag=?"), append(args, *query.UseFlag)
	}
	if name := strings.TrimSpace(query.Name); name != "" {
		where, args = append(where, "s.shift_name LIKE ?"), append(args, "%"+name+"%")
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM personnel_shifts s WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.PersonnelShiftPage{}, err
	}
	page := model.PersonnelShiftPage{Rows: []model.PersonnelShift{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := append(append([]any{}, args...), query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+personnelShiftSelect+" FROM personnel_shifts s WHERE "+whereSQL+" ORDER BY s.sort_num, s.shift_id LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.PersonnelShiftPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		value, err := scanPersonnelShift(rows)
		if err != nil {
			return model.PersonnelShiftPage{}, err
		}
		page.Rows = append(page.Rows, value)
	}
	return page, rows.Err()
}

// CreatePersonnelShiftAudited 创建人员班次；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreatePersonnelShiftAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelShiftInput, event model.PersonnelAuditEvent) (model.PersonnelShift, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelShift{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var sortNumber int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_num), 0)+1 FROM personnel_shifts
		WHERE project_id=? AND status='ACTIVE'`, projectID).Scan(&sortNumber); err != nil {
		return model.PersonnelShift{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO personnel_shifts(
		project_id, shift_name, start_time, end_time, foreground_color, background_color,
		font_size, is_bold, use_flag, sort_num, department_id, owner_user_id, status, version
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'ACTIVE', 1)`, projectID, input.BanciName,
		input.StartTime, input.EndTime, input.Foreground, input.Background, input.FontSize, input.Bold,
		input.UseFlag, sortNumber, user.DeptID, user.ID)
	if isDuplicateKey(err) {
		return model.PersonnelShift{}, ErrConflict
	}
	if err != nil {
		return model.PersonnelShift{}, err
	}
	shiftID, err := result.LastInsertId()
	if err != nil {
		return model.PersonnelShift{}, err
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"shiftId": shiftID}); err != nil {
		return model.PersonnelShift{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelShift{}, err
	}
	return s.getPersonnelShift(ctx, projectID, shiftID)
}

// UpdatePersonnelShiftAudited 更新人员班次；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdatePersonnelShiftAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelShiftInput, event model.PersonnelAuditEvent) (model.PersonnelShift, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelShift{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_shifts SET shift_name=?, start_time=?, end_time=?,
		foreground_color=?, background_color=?, font_size=?, is_bold=?, use_flag=?, version=version+1
		WHERE shift_id=? AND project_id=? AND status='ACTIVE' AND version=?`, input.BanciName,
		input.StartTime, input.EndTime, input.Foreground, input.Background, input.FontSize, input.Bold,
		input.UseFlag, input.BanciID, projectID, input.Version)
	if isDuplicateKey(err) {
		return model.PersonnelShift{}, ErrConflict
	}
	if err != nil {
		return model.PersonnelShift{}, err
	}
	if err := expectAffected(result); err != nil {
		return model.PersonnelShift{}, ErrConflict
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"shiftId": input.BanciID}); err != nil {
		return model.PersonnelShift{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelShift{}, err
	}
	return s.getPersonnelShift(ctx, projectID, input.BanciID)
}

// SetPersonnelShiftStateAudited 设置人员班次状态；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) SetPersonnelShiftStateAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelShiftStateInput, event model.PersonnelAuditEvent) (model.PersonnelShift, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelShift{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_shifts SET use_flag=?, version=version+1
		WHERE shift_id=? AND project_id=? AND status='ACTIVE' AND version=?`, input.UseFlag, input.BanciID, projectID, input.Version)
	if err != nil {
		return model.PersonnelShift{}, err
	}
	if err := expectAffected(result); err != nil {
		return model.PersonnelShift{}, ErrConflict
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"shiftId": input.BanciID, "useFlag": input.UseFlag}); err != nil {
		return model.PersonnelShift{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelShift{}, err
	}
	return s.getPersonnelShift(ctx, projectID, input.BanciID)
}

// ReorderPersonnelShiftsAudited 调整顺序人员班次；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) ReorderPersonnelShiftsAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelShiftReorderInput, event model.PersonnelAuditEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var firstSort, secondSort int
	if err := tx.QueryRowContext(ctx, `SELECT sort_num FROM personnel_shifts
		WHERE shift_id=? AND project_id=? AND status='ACTIVE'`, input.FirstShiftID, projectID).Scan(&firstSort); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT sort_num FROM personnel_shifts
		WHERE shift_id=? AND project_id=? AND status='ACTIVE'`, input.SecondShiftID, projectID).Scan(&secondSort); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	for _, item := range []struct {
		id, version int64
		sort        int
	}{{input.FirstShiftID, input.FirstVersion, secondSort}, {input.SecondShiftID, input.SecondVersion, firstSort}} {
		result, err := tx.ExecContext(ctx, `UPDATE personnel_shifts SET sort_num=?, version=version+1
			WHERE shift_id=? AND project_id=? AND status='ACTIVE' AND version=?`, item.sort, item.id, projectID, item.version)
		if err != nil {
			return err
		}
		if err := expectAffected(result); err != nil {
			return ErrConflict
		}
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"shiftIds": []int64{input.FirstShiftID, input.SecondShiftID}}); err != nil {
		return err
	}
	return tx.Commit()
}

// DeletePersonnelShiftAudited 删除人员班次；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeletePersonnelShiftAudited(ctx context.Context, projectID, shiftID, version int64, user model.User, event model.PersonnelAuditEvent) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_shifts SET status='DELETED', version=version+1
		WHERE shift_id=? AND project_id=? AND status='ACTIVE' AND version=?`, shiftID, projectID, version)
	if err != nil {
		return err
	}
	if err := expectAffected(result); err != nil {
		return ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `UPDATE personnel_week_schedules SET shift_id=NULL, version=version+1
		WHERE project_id=? AND shift_id=? AND status='ACTIVE'`, projectID, shiftID); err != nil {
		return err
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"shiftId": shiftID}); err != nil {
		return err
	}
	return tx.Commit()
}

// ListPersonnelWeeklySchedule 查询人员每周，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPersonnelWeeklySchedule(ctx context.Context, projectID int64, user model.User, weekDates []string) (model.PersonnelWeeklySchedule, error) {
	staffPage, err := s.ListPersonnelStaff(ctx, projectID, user, model.PersonnelPageQuery{PageNum: 1, PageSize: 10000})
	if err != nil {
		return model.PersonnelWeeklySchedule{}, err
	}
	result := model.PersonnelWeeklySchedule{WeekDates: append([]string{}, weekDates...), Rows: make([]model.PersonnelScheduleRow, 0, len(staffPage.Rows))}
	rowIndexByUserID := make(map[int64]int, len(staffPage.Rows))
	for _, staff := range staffPage.Rows {
		row := model.PersonnelScheduleRow{StaffID: staff.StaffID, UserID: staff.UserID, EmpID: staff.EmpID,
			EmpName: staff.EmpName, Hierarchy: staff.Hierarchy, Seniority: personnelSeniority(staff.EmploymentDate),
			Paiban: make(map[string]*int64, len(weekDates)), Versions: make(map[string]int64, len(weekDates))}
		for _, date := range weekDates {
			row.Paiban[date], row.Versions[date] = nil, 0
		}
		result.Rows = append(result.Rows, row)
		rowIndexByUserID[staff.UserID] = len(result.Rows) - 1
	}
	if len(weekDates) == 0 || len(result.Rows) == 0 {
		return result, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(weekDates)), ",")
	args := []any{projectID}
	for _, date := range weekDates {
		args = append(args, date)
	}
	where := []string{"s.project_id=?", "s.status='ACTIVE'", "s.work_date IN (" + placeholders + ")"}
	if scope, scopeArgs := registrationScope(user, projectID, "s"); scope != "" {
		where, args = append(where, scope), append(args, scopeArgs...)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT s.user_id, DATE_FORMAT(s.work_date, '%Y-%m-%d'), s.shift_id, s.version
		FROM personnel_week_schedules s WHERE `+strings.Join(where, " AND "), args...)
	if err != nil {
		return model.PersonnelWeeklySchedule{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var userID, version int64
		var date string
		var shiftID sql.NullInt64
		if err := rows.Scan(&userID, &date, &shiftID, &version); err != nil {
			return model.PersonnelWeeklySchedule{}, err
		}
		if index, exists := rowIndexByUserID[userID]; exists {
			if shiftID.Valid {
				value := shiftID.Int64
				result.Rows[index].Paiban[date] = &value
			}
			result.Rows[index].Versions[date] = version
		}
	}
	return result, rows.Err()
}

// SavePersonnelWeeklyScheduleAudited 保存人员每周；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) SavePersonnelWeeklyScheduleAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelWeeklyScheduleInput, event model.PersonnelAuditEvent) (model.PersonnelWeeklySchedule, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelWeeklySchedule{}, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, row := range input.Rows {
		var userID, departmentID, ownerUserID int64
		if err := tx.QueryRowContext(ctx, `SELECT user_id, department_id, owner_user_id
			FROM personnel_staff_profiles WHERE staff_id=? AND project_id=? AND status='ACTIVE'`, row.StaffID, projectID).
			Scan(&userID, &departmentID, &ownerUserID); errors.Is(err, sql.ErrNoRows) {
			return model.PersonnelWeeklySchedule{}, ErrNotFound
		} else if err != nil {
			return model.PersonnelWeeklySchedule{}, err
		}
		if row.UserID != 0 && row.UserID != userID {
			return model.PersonnelWeeklySchedule{}, ErrPersonnelInvalid
		}
		if !authz.CanAccessRow(user, projectID, departmentID, ownerUserID) {
			return model.PersonnelWeeklySchedule{}, ErrAccessDenied
		}
		for _, date := range input.WeekDates {
			shiftID := row.Paiban[date]
			version := row.Versions[date]
			if shiftID != nil {
				var exists int
				if err := tx.QueryRowContext(ctx, `SELECT 1 FROM personnel_shifts
					WHERE shift_id=? AND project_id=? AND status='ACTIVE' AND use_flag=1`, *shiftID, projectID).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
					return model.PersonnelWeeklySchedule{}, ErrPersonnelInvalid
				} else if err != nil {
					return model.PersonnelWeeklySchedule{}, err
				}
			}
			if version == 0 {
				if shiftID == nil {
					continue
				}
				_, err := tx.ExecContext(ctx, `INSERT INTO personnel_week_schedules(
					project_id, user_id, work_date, shift_id, department_id, owner_user_id, status, version
				) VALUES (?, ?, ?, ?, ?, ?, 'ACTIVE', 1)`, projectID, userID, date, *shiftID, departmentID, ownerUserID)
				if isDuplicateKey(err) {
					return model.PersonnelWeeklySchedule{}, ErrConflict
				}
				if err != nil {
					return model.PersonnelWeeklySchedule{}, err
				}
				continue
			}
			result, err := tx.ExecContext(ctx, `UPDATE personnel_week_schedules
				SET shift_id=?, department_id=?, owner_user_id=?, version=version+1
				WHERE project_id=? AND user_id=? AND work_date=? AND status='ACTIVE' AND version=?`,
				shiftID, departmentID, ownerUserID, projectID, userID, date, version)
			if err != nil {
				return model.PersonnelWeeklySchedule{}, err
			}
			if err := expectAffected(result); err != nil {
				return model.PersonnelWeeklySchedule{}, ErrConflict
			}
		}
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"weekDates": input.WeekDates, "staffCount": len(input.Rows)}); err != nil {
		return model.PersonnelWeeklySchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelWeeklySchedule{}, err
	}
	return s.ListPersonnelWeeklySchedule(ctx, projectID, user, input.WeekDates)
}

// ListPersonnelHandovers 查询人员交接班，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPersonnelHandovers(ctx context.Context, projectID int64, user model.User, query model.PersonnelHandoverQuery) (model.PersonnelHandoverPage, error) {
	normalizePersonnelPage(&query.PageNum, &query.PageSize)
	kind := personnelHandoverKind(query.JobFlag)
	where := []string{"h.project_id=?", "h.handover_kind=?", "h.status='ACTIVE'"}
	args := []any{projectID, kind}
	if scope, scopeArgs := registrationScope(user, projectID, "h"); scope != "" {
		where, args = append(where, scope), append(args, scopeArgs...)
	}
	if query.StartDate != "" {
		where, args = append(where, "h.create_time>=?", "h.create_time<?"), append(args, query.StartDate+" 00:00:00", nextPersonnelDate(query.EndDate)+" 00:00:00")
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM personnel_handovers h WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.PersonnelHandoverPage{}, err
	}
	page := model.PersonnelHandoverPage{Rows: []model.PersonnelHandover{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := append(append([]any{}, args...), query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, `SELECT `+personnelHandoverSelect+` FROM personnel_handovers h
		LEFT JOIN users creator ON creator.user_id=h.owner_user_id WHERE `+whereSQL+`
		ORDER BY h.create_time DESC, h.handover_id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return model.PersonnelHandoverPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		value, err := scanPersonnelHandover(rows)
		if err != nil {
			return model.PersonnelHandoverPage{}, err
		}
		page.Rows = append(page.Rows, value)
	}
	return page, rows.Err()
}

// GetPersonnelHandover 读取人员交接班，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetPersonnelHandover(ctx context.Context, projectID, handoverID int64, user model.User) (model.PersonnelHandover, error) {
	return s.getPersonnelHandover(ctx, projectID, handoverID, user)
}

// CreatePersonnelHandoverAudited 创建人员交接班；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreatePersonnelHandoverAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelHandoverInput, event model.PersonnelAuditEvent) (model.PersonnelHandover, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	defer func() { _ = tx.Rollback() }()
	outgoing := input.OutgoingEmployeeNos
	if len(outgoing) == 0 {
		outgoing = []string{user.EmployeeNo}
	}
	outgoing, outgoingNames, err := resolvePersonnelReferences(ctx, tx, projectID, user, outgoing)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	successors, successorNames, err := resolvePersonnelReferences(ctx, tx, projectID, user, input.SuccessorEmployeeNos)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	if input.ShiftID != nil {
		if _, err := personnelShiftExists(ctx, tx, projectID, *input.ShiftID); err != nil {
			return model.PersonnelHandover{}, err
		}
	}
	details, err := json.Marshal(input.Details)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO personnel_handovers(
		project_id, handover_kind, shift_id, outgoing_employee_nos, outgoing_names,
		successor_employee_nos, successor_names, summary_text, announcements, details,
		department_id, owner_user_id, status, version
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'ACTIVE', 1)`, projectID,
		personnelHandoverKind(input.JobFlag), input.ShiftID, strings.Join(outgoing, ","), strings.Join(outgoingNames, ","),
		strings.Join(successors, ","), strings.Join(successorNames, ","), input.Summary, input.Announcements,
		details, user.DeptID, user.ID)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	handoverID, err := result.LastInsertId()
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"handoverId": handoverID, "jobFlag": input.JobFlag}); err != nil {
		return model.PersonnelHandover{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelHandover{}, err
	}
	return s.getPersonnelHandover(ctx, projectID, handoverID, user)
}

// UpdatePersonnelHandoverAudited 更新人员交接班；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdatePersonnelHandoverAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelHandoverInput, event model.PersonnelAuditEvent) (model.PersonnelHandover, error) {
	if _, err := s.getPersonnelHandover(ctx, projectID, input.JJID, user); err != nil {
		return model.PersonnelHandover{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	defer func() { _ = tx.Rollback() }()
	outgoing := input.OutgoingEmployeeNos
	if len(outgoing) == 0 {
		outgoing = []string{user.EmployeeNo}
	}
	outgoing, outgoingNames, err := resolvePersonnelReferences(ctx, tx, projectID, user, outgoing)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	successors, successorNames, err := resolvePersonnelReferences(ctx, tx, projectID, user, input.SuccessorEmployeeNos)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	if input.ShiftID != nil {
		if _, err := personnelShiftExists(ctx, tx, projectID, *input.ShiftID); err != nil {
			return model.PersonnelHandover{}, err
		}
	}
	details, err := json.Marshal(input.Details)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE personnel_handovers SET shift_id=?, outgoing_employee_nos=?,
		outgoing_names=?, successor_employee_nos=?, successor_names=?, summary_text=?, announcements=?,
		details=?, version=version+1 WHERE handover_id=? AND project_id=? AND handover_kind=?
		AND status='ACTIVE' AND version=?`, input.ShiftID, strings.Join(outgoing, ","), strings.Join(outgoingNames, ","),
		strings.Join(successors, ","), strings.Join(successorNames, ","), input.Summary, input.Announcements,
		details, input.JJID, projectID, personnelHandoverKind(input.JobFlag), input.Version)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	if err := expectAffected(result); err != nil {
		return model.PersonnelHandover{}, ErrConflict
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"handoverId": input.JJID}); err != nil {
		return model.PersonnelHandover{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelHandover{}, err
	}
	return s.getPersonnelHandover(ctx, projectID, input.JJID, user)
}

// DeletePersonnelHandoverAudited 删除人员交接班；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeletePersonnelHandoverAudited(ctx context.Context, projectID, handoverID, version int64, user model.User, event model.PersonnelAuditEvent) error {
	if _, err := s.getPersonnelHandover(ctx, projectID, handoverID, user); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_handovers SET status='DELETED', version=version+1
		WHERE handover_id=? AND project_id=? AND status='ACTIVE' AND version=?`, handoverID, projectID, version)
	if err != nil {
		return err
	}
	if err := expectAffected(result); err != nil {
		return ErrConflict
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"handoverId": handoverID}); err != nil {
		return err
	}
	return tx.Commit()
}

// AffirmPersonnelHandoverAudited 确认人员交接班；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) AffirmPersonnelHandoverAudited(ctx context.Context, projectID, handoverID, version int64, user model.User, event model.PersonnelAuditEvent) (model.PersonnelHandover, error) {
	row := s.db.QueryRowContext(ctx, `SELECT department_id, owner_user_id, successor_employee_nos
		FROM personnel_handovers WHERE handover_id=? AND project_id=? AND status='ACTIVE'`, handoverID, projectID)
	var departmentID, ownerUserID int64
	var successors string
	if err := row.Scan(&departmentID, &ownerUserID, &successors); errors.Is(err, sql.ErrNoRows) {
		return model.PersonnelHandover{}, ErrNotFound
	} else if err != nil {
		return model.PersonnelHandover{}, err
	}
	if !authz.CanAccessRow(user, projectID, departmentID, ownerUserID) && !personnelStringContains(splitPersonnelCSV(successors), user.EmployeeNo) {
		return model.PersonnelHandover{}, ErrAccessDenied
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_handovers SET affirmed_at=CURRENT_TIMESTAMP, version=version+1
		WHERE handover_id=? AND project_id=? AND status='ACTIVE' AND version=?`, handoverID, projectID, version)
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	if err := expectAffected(result); err != nil {
		return model.PersonnelHandover{}, ErrConflict
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"handoverId": handoverID}); err != nil {
		return model.PersonnelHandover{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelHandover{}, err
	}
	return s.getPersonnelHandoverAllowSuccessor(ctx, projectID, handoverID, user)
}

// SearchPersonnelDoctors 检索人员医生，并保持调用方约定的输入、输出和错误边界。
func (s *Store) SearchPersonnelDoctors(ctx context.Context, projectID int64, user model.User, condition string) ([]model.PersonnelUserReference, error) {
	where := []string{"u.status='0'", "r.project_id=?", "r.status='0'", `(LOWER(r.role_key) LIKE '%doctor%' OR LOWER(r.role_key) LIKE '%physician%' OR r.role_name LIKE '%医生%' OR r.role_name LIKE '%医师%')`}
	args := []any{projectID}
	if scope, scopeArgs := personnelUserScope(user, projectID, "u"); scope != "" {
		where, args = append(where, scope), append(args, scopeArgs...)
	}
	if condition = strings.TrimSpace(condition); condition != "" {
		like := "%" + condition + "%"
		where, args = append(where, "(u.employee_no LIKE ? OR u.user_name LIKE ? OR u.real_name LIKE ? OR u.nick_name LIKE ?)"), append(args, like, like, like, like)
	}
	queryArgs := []any{projectID}
	queryArgs = append(queryArgs, args...)
	rows, err := s.db.QueryContext(ctx, `SELECT u.user_id, u.employee_no,
		COALESCE(NULLIF(u.real_name, ''), NULLIF(u.nick_name, ''), u.user_name),
		COALESCE(d.dept_id, 0), COALESCE(d.dept_name, ''),
		COALESCE(GROUP_CONCAT(DISTINCT r.role_key ORDER BY r.role_key SEPARATOR ','), '')
		FROM users u JOIN user_roles ur ON ur.user_id=u.user_id
			AND (ur.valid_from IS NULL OR ur.valid_from<=CURRENT_TIMESTAMP)
			AND (ur.valid_until IS NULL OR ur.valid_until>=CURRENT_TIMESTAMP)
		JOIN roles r ON r.role_id=ur.role_id
		LEFT JOIN departments d ON d.dept_id=u.dept_id AND d.project_id=?
		WHERE `+strings.Join(where, " AND ")+`
		GROUP BY u.user_id, d.dept_id ORDER BY u.employee_no LIMIT 50`, queryArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make([]model.PersonnelUserReference, 0)
	for rows.Next() {
		var value model.PersonnelUserReference
		var roles string
		if err := rows.Scan(&value.UserID, &value.EmployeeNo, &value.Name, &value.DepartmentID, &value.Department, &roles); err != nil {
			return nil, err
		}
		value.RoleKeys = splitPersonnelCSV(roles)
		values = append(values, value)
	}
	return values, rows.Err()
}

// ListPersonnelMorningMeetings 查询人员早会，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPersonnelMorningMeetings(ctx context.Context, projectID int64, user model.User, query model.PersonnelMorningMeetingQuery) (model.PersonnelMorningMeetingPage, error) {
	normalizePersonnelPage(&query.PageNum, &query.PageSize)
	where := []string{"m.project_id=?", "m.status='ACTIVE'"}
	args := []any{projectID}
	if scope, scopeArgs := registrationScope(user, projectID, "m"); scope != "" {
		where, args = append(where, scope), append(args, scopeArgs...)
	}
	if query.BeginDate != "" {
		where, args = append(where, "m.meeting_date=?"), append(args, query.BeginDate)
	}
	if query.PatientName != "" {
		where, args = append(where, "m.patient_name LIKE ?"), append(args, "%"+strings.TrimSpace(query.PatientName)+"%")
	}
	if query.BedPlace != "" {
		where, args = append(where, "m.bed_place=?"), append(args, query.BedPlace)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM personnel_morning_meetings m WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.PersonnelMorningMeetingPage{}, err
	}
	page := model.PersonnelMorningMeetingPage{Rows: []model.PersonnelMorningMeeting{}, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}
	if total == 0 {
		return page, nil
	}
	listArgs := append(append([]any{}, args...), query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+personnelMorningMeetingSelect+" FROM personnel_morning_meetings m WHERE "+whereSQL+" ORDER BY m.meeting_date DESC, m.meeting_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.PersonnelMorningMeetingPage{}, err
	}
	defer rows.Close()
	for rows.Next() {
		value, err := scanPersonnelMorningMeeting(rows)
		if err != nil {
			return model.PersonnelMorningMeetingPage{}, err
		}
		page.Rows = append(page.Rows, value)
	}
	return page, rows.Err()
}

// SavePersonnelMorningMeetingAudited 保存人员早会；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) SavePersonnelMorningMeetingAudited(ctx context.Context, projectID int64, user model.User, input model.PersonnelMorningMeetingInput, event model.PersonnelAuditEvent) (model.PersonnelMorningMeeting, error) {
	if input.ID > 0 {
		return s.updatePersonnelMorningMeeting(ctx, projectID, user, input, event)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `INSERT INTO personnel_morning_meetings(
		project_id, meeting_date, source_reference, emg_seq, visit_card, bed_number, bed_place,
		patient_name, patient_sex, patient_age, admission_time, rescue_time, diagnosis, chief_complaint,
		special_items, condition_change, emergency_measures, nursing_content,
		department_id, owner_user_id, status, version
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'ACTIVE', 1)`, projectID,
		input.MeetingDate, input.SourceReference, input.EmergencySequence, input.VisitCard, input.BedNumber,
		input.BedPlace, input.PatientName, input.PatientSex, input.PatientAge, input.AdmissionTime, input.RescueTime,
		input.Diagnosis, input.ChiefComplaint, input.SpecialItems, input.ConditionChange, input.EmergencyMeasures,
		input.NursingContent, user.DeptID, user.ID)
	if isDuplicateKey(err) {
		return model.PersonnelMorningMeeting{}, ErrConflict
	}
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	meetingID, err := result.LastInsertId()
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"meetingId": meetingID}); err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	return s.getPersonnelMorningMeeting(ctx, projectID, meetingID, user)
}

// DeletePersonnelMorningMeetingAudited 删除人员早会；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeletePersonnelMorningMeetingAudited(ctx context.Context, projectID, meetingID, version int64, user model.User, event model.PersonnelAuditEvent) error {
	if _, err := s.getPersonnelMorningMeeting(ctx, projectID, meetingID, user); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_morning_meetings SET status='DELETED', version=version+1
		WHERE meeting_id=? AND project_id=? AND status='ACTIVE' AND version=?`, meetingID, projectID, version)
	if err != nil {
		return err
	}
	if err := expectAffected(result); err != nil {
		return ErrConflict
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"meetingId": meetingID}); err != nil {
		return err
	}
	return tx.Commit()
}

// updatePersonnelMorningMeeting 更新人员早会，并保持调用方约定的输入、输出和错误边界。
func (s *Store) updatePersonnelMorningMeeting(ctx context.Context, projectID int64, user model.User, input model.PersonnelMorningMeetingInput, event model.PersonnelAuditEvent) (model.PersonnelMorningMeeting, error) {
	if _, err := s.getPersonnelMorningMeeting(ctx, projectID, input.ID, user); err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE personnel_morning_meetings SET special_items=?,
		condition_change=?, emergency_measures=?, nursing_content=?, version=version+1
		WHERE meeting_id=? AND project_id=? AND status='ACTIVE' AND version=?`, input.SpecialItems,
		input.ConditionChange, input.EmergencyMeasures, input.NursingContent, input.ID, projectID, input.Version)
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	if err := expectAffected(result); err != nil {
		return model.PersonnelMorningMeeting{}, ErrConflict
	}
	if err := writePersonnelAudit(ctx, tx, user, event, map[string]any{"meetingId": input.ID}); err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	return s.getPersonnelMorningMeeting(ctx, projectID, input.ID, user)
}

// getPersonnelStaff 读取人员，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getPersonnelStaff(ctx context.Context, projectID, staffID int64, user model.User) (model.PersonnelStaff, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+personnelStaffSelect+`
		FROM personnel_staff_profiles p JOIN users u ON u.user_id=p.user_id
		LEFT JOIN departments d ON d.dept_id=u.dept_id AND d.project_id=?
		LEFT JOIN user_roles ur ON ur.user_id=u.user_id
			AND (ur.valid_from IS NULL OR ur.valid_from<=CURRENT_TIMESTAMP)
			AND (ur.valid_until IS NULL OR ur.valid_until>=CURRENT_TIMESTAMP)
		LEFT JOIN roles r ON r.role_id=ur.role_id AND r.project_id=? AND r.status='0'
		WHERE p.staff_id=? AND p.project_id=? AND p.status='ACTIVE'
		GROUP BY p.staff_id, u.user_id, d.dept_id`, projectID, projectID, staffID, projectID)
	value, err := scanPersonnelStaff(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.PersonnelStaff{}, ErrNotFound
	}
	if err != nil {
		return model.PersonnelStaff{}, err
	}
	if !authz.CanAccessRow(user, projectID, value.DepartmentIDScope, value.OwnerUserID) {
		return model.PersonnelStaff{}, ErrAccessDenied
	}
	return value, nil
}

// getPersonnelShift 读取人员班次，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getPersonnelShift(ctx context.Context, projectID, shiftID int64) (model.PersonnelShift, error) {
	value, err := scanPersonnelShift(s.db.QueryRowContext(ctx, "SELECT "+personnelShiftSelect+" FROM personnel_shifts s WHERE s.shift_id=? AND s.project_id=? AND s.status='ACTIVE'", shiftID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.PersonnelShift{}, ErrNotFound
	}
	return value, err
}

// getPersonnelHandover 读取人员交接班，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getPersonnelHandover(ctx context.Context, projectID, handoverID int64, user model.User) (model.PersonnelHandover, error) {
	value, err := scanPersonnelHandover(s.db.QueryRowContext(ctx, `SELECT `+personnelHandoverSelect+`
		FROM personnel_handovers h LEFT JOIN users creator ON creator.user_id=h.owner_user_id
		WHERE h.handover_id=? AND h.project_id=? AND h.status='ACTIVE'`, handoverID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.PersonnelHandover{}, ErrNotFound
	}
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	if !authz.CanAccessRow(user, projectID, value.DepartmentID, value.OwnerUserID) {
		return model.PersonnelHandover{}, ErrAccessDenied
	}
	return value, nil
}

// getPersonnelHandoverAllowSuccessor 读取人员交接班，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getPersonnelHandoverAllowSuccessor(ctx context.Context, projectID, handoverID int64, user model.User) (model.PersonnelHandover, error) {
	value, err := scanPersonnelHandover(s.db.QueryRowContext(ctx, `SELECT `+personnelHandoverSelect+`
		FROM personnel_handovers h LEFT JOIN users creator ON creator.user_id=h.owner_user_id
		WHERE h.handover_id=? AND h.project_id=? AND h.status='ACTIVE'`, handoverID, projectID))
	if err != nil {
		return model.PersonnelHandover{}, err
	}
	if !authz.CanAccessRow(user, projectID, value.DepartmentID, value.OwnerUserID) && !personnelStringContains(value.SuccessorEmployeeNos, user.EmployeeNo) {
		return model.PersonnelHandover{}, ErrAccessDenied
	}
	return value, nil
}

// getPersonnelMorningMeeting 读取人员早会，并保持调用方约定的输入、输出和错误边界。
func (s *Store) getPersonnelMorningMeeting(ctx context.Context, projectID, meetingID int64, user model.User) (model.PersonnelMorningMeeting, error) {
	value, err := scanPersonnelMorningMeeting(s.db.QueryRowContext(ctx, "SELECT "+personnelMorningMeetingSelect+" FROM personnel_morning_meetings m WHERE m.meeting_id=? AND m.project_id=? AND m.status='ACTIVE'", meetingID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.PersonnelMorningMeeting{}, ErrNotFound
	}
	if err != nil {
		return model.PersonnelMorningMeeting{}, err
	}
	if !authz.CanAccessRow(user, projectID, value.DepartmentID, value.OwnerUserID) {
		return model.PersonnelMorningMeeting{}, ErrAccessDenied
	}
	return value, nil
}

// scanPersonnelStaff 扫描并转换人员，并保持调用方约定的输入、输出和错误边界。
func scanPersonnelStaff(scanner personnelScanner) (model.PersonnelStaff, error) {
	var value model.PersonnelStaff
	var roles string
	if err := scanner.Scan(&value.StaffID, &value.ProjectID, &value.UserID, &value.EmpID, &value.EmpName,
		&value.Sex, &value.Phone, &value.DepartmentID, &value.Department, &roles, &value.Position,
		&value.IdentityNo, &value.Hierarchy, &value.Education, &value.EmploymentDate, &value.EmergencyDate,
		&value.WorkHistory, &value.SortNumber, &value.DepartmentIDScope, &value.OwnerUserID, &value.Version,
		&value.CreatedAt, &value.UpdatedAt); err != nil {
		return model.PersonnelStaff{}, err
	}
	value.RoleKeys = splitPersonnelCSV(roles)
	return value, nil
}

// scanPersonnelShift 扫描并转换人员班次，并保持调用方约定的输入、输出和错误边界。
func scanPersonnelShift(scanner personnelScanner) (model.PersonnelShift, error) {
	var value model.PersonnelShift
	var bold int
	if err := scanner.Scan(&value.BanciID, &value.ProjectID, &value.BanciName, &value.StartTime,
		&value.EndTime, &value.Foreground, &value.Background, &value.FontSize, &bold, &value.UseFlag,
		&value.SortNumber, &value.Version, &value.CreatedAt, &value.UpdatedAt); err != nil {
		return model.PersonnelShift{}, err
	}
	value.Bold = bold != 0
	value.TimeRange = value.StartTime + "-" + value.EndTime
	value.Duration = personnelShiftDuration(value.StartTime, value.EndTime)
	return value, nil
}

// scanPersonnelHandover 扫描并转换人员交接班，并保持调用方约定的输入、输出和错误边界。
func scanPersonnelHandover(scanner personnelScanner) (model.PersonnelHandover, error) {
	var value model.PersonnelHandover
	var kind, outgoing, outgoingNames, successors, successorNames string
	var shiftID sql.NullInt64
	var details []byte
	if err := scanner.Scan(&value.JJID, &value.ProjectID, &kind, &shiftID, &outgoing, &outgoingNames,
		&successors, &successorNames, &value.Summary, &value.Announcements, &details, &value.AffirmedAt,
		&value.CreateID, &value.CreateName, &value.DepartmentID, &value.OwnerUserID, &value.Version,
		&value.CreatedAt, &value.UpdatedAt); err != nil {
		return model.PersonnelHandover{}, err
	}
	if shiftID.Valid {
		value.ShiftID = &shiftID.Int64
	}
	if err := json.Unmarshal(details, &value.Details); err != nil {
		return model.PersonnelHandover{}, err
	}
	value.JobFlag = 1
	if kind == model.PersonnelHandoverKindDoctor {
		value.JobFlag = 0
	}
	value.OutgoingEmployeeNos, value.OutgoingNames = splitPersonnelCSV(outgoing), splitPersonnelCSV(outgoingNames)
	value.SuccessorEmployeeNos, value.SuccessorNames = splitPersonnelCSV(successors), splitPersonnelCSV(successorNames)
	value.JiaoID, value.JiaoName = outgoing, outgoingNames
	value.JbrID, value.JbrName = successors, successorNames
	value.PatientCount = len(value.Details)
	return value, nil
}

// scanPersonnelMorningMeeting 扫描并转换人员早会，并保持调用方约定的输入、输出和错误边界。
func scanPersonnelMorningMeeting(scanner personnelScanner) (model.PersonnelMorningMeeting, error) {
	var value model.PersonnelMorningMeeting
	err := scanner.Scan(&value.ID, &value.ProjectID, &value.MeetingDate, &value.SourceReference,
		&value.EmergencySequence, &value.VisitCard, &value.BedNumber, &value.BedPlace, &value.PatientName,
		&value.PatientSex, &value.PatientAge, &value.AdmissionTime, &value.RescueTime, &value.Diagnosis,
		&value.ChiefComplaint, &value.SpecialItems, &value.ConditionChange, &value.EmergencyMeasures,
		&value.NursingContent, &value.DepartmentID, &value.OwnerUserID, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	return value, err
}

// personnelCandidateWhere 执行人员候选人员筛选条件，并保持调用方约定的输入、输出和错误边界。
func personnelCandidateWhere(projectID int64, user model.User, condition string) (string, []any) {
	where := []string{personnelProjectMemberSQL("u"), `NOT EXISTS (
		SELECT 1 FROM personnel_staff_profiles p
		WHERE p.project_id=? AND p.user_id=u.user_id AND p.status='ACTIVE')`}
	args := []any{projectID, projectID, projectID}
	if scope, scopeArgs := personnelUserScope(user, projectID, "u"); scope != "" {
		where, args = append(where, scope), append(args, scopeArgs...)
	}
	if condition = strings.TrimSpace(condition); condition != "" {
		like := "%" + condition + "%"
		where, args = append(where, "(u.employee_no LIKE ? OR u.user_name LIKE ? OR u.real_name LIKE ? OR u.nick_name LIKE ?)"), append(args, like, like, like, like)
	}
	return strings.Join(where, " AND "), args
}

// personnelProjectMemberSQL 执行人员成员SQL，并保持调用方约定的输入、输出和错误边界。
func personnelProjectMemberSQL(alias string) string {
	return alias + `.status='0' AND (
		EXISTS (SELECT 1 FROM departments member_department
			WHERE member_department.dept_id=` + alias + `.dept_id AND member_department.project_id=? AND member_department.status='0')
		OR EXISTS (SELECT 1 FROM user_roles member_user_role
			JOIN roles member_role ON member_role.role_id=member_user_role.role_id
			WHERE member_user_role.user_id=` + alias + `.user_id AND member_role.project_id=? AND member_role.status='0'
			AND (member_user_role.valid_from IS NULL OR member_user_role.valid_from<=CURRENT_TIMESTAMP)
			AND (member_user_role.valid_until IS NULL OR member_user_role.valid_until>=CURRENT_TIMESTAMP)))`
}

// personnelUserScope 执行人员用户数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func personnelUserScope(user model.User, projectID int64, alias string) (string, []any) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return "", nil
	}
	grants := user.ProjectDataScopes[projectID]
	if len(grants) == 0 {
		return "1=0", nil
	}
	clauses := make([]string, 0)
	args := make([]any, 0)
	for _, grant := range grants {
		switch grant.Scope {
		case "ALL":
			return "", nil
		case "SELF":
			clauses, args = append(clauses, alias+".user_id=?"), append(args, user.ID)
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			if len(grant.DepartmentIDs) == 0 {
				continue
			}
			placeholders := make([]string, len(grant.DepartmentIDs))
			for index, departmentID := range grant.DepartmentIDs {
				placeholders[index], args = "?", append(args, departmentID)
			}
			clauses = append(clauses, alias+".dept_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		return "1=0", nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}

// personnelProjectUser 执行人员用户，并保持调用方约定的输入、输出和错误边界。
func personnelProjectUser(ctx context.Context, executor sqlExecutor, projectID int64, employeeNo string) (int64, int64, error) {
	row := executor.QueryRowContext(ctx, `SELECT u.user_id,
		CASE WHEN d.project_id=? THEN COALESCE(d.dept_id, 0) ELSE 0 END
		FROM users u LEFT JOIN departments d ON d.dept_id=u.dept_id
		WHERE u.employee_no=? AND `+personnelProjectMemberSQL("u"), projectID, employeeNo, projectID, projectID)
	var userID, departmentID int64
	if err := row.Scan(&userID, &departmentID); errors.Is(err, sql.ErrNoRows) {
		return 0, 0, ErrPersonnelInvalid
	} else if err != nil {
		return 0, 0, err
	}
	return userID, departmentID, nil
}

// resolvePersonnelReferences 解析人员引用数据，并保持调用方约定的输入、输出和错误边界。
func resolvePersonnelReferences(ctx context.Context, executor sqlExecutor, projectID int64, user model.User, employeeNumbers []string) ([]string, []string, error) {
	employeeNumbers = uniquePersonnelStrings(employeeNumbers)
	names := make([]string, 0, len(employeeNumbers))
	for _, employeeNo := range employeeNumbers {
		userID, departmentID, err := personnelProjectUser(ctx, executor, projectID, employeeNo)
		if err != nil {
			return nil, nil, err
		}
		if !authz.CanAccessRow(user, projectID, departmentID, userID) {
			return nil, nil, ErrAccessDenied
		}
		var name string
		if err := executor.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(real_name, ''), NULLIF(nick_name, ''), user_name)
			FROM users WHERE user_id=?`, userID).Scan(&name); err != nil {
			return nil, nil, err
		}
		names = append(names, name)
	}
	return employeeNumbers, names, nil
}

// personnelShiftExists 判断人员班次，并保持调用方约定的输入、输出和错误边界。
func personnelShiftExists(ctx context.Context, executor sqlExecutor, projectID, shiftID int64) (int64, error) {
	var value int64
	if err := executor.QueryRowContext(ctx, `SELECT shift_id FROM personnel_shifts
		WHERE shift_id=? AND project_id=? AND status='ACTIVE'`, shiftID, projectID).Scan(&value); errors.Is(err, sql.ErrNoRows) {
		return 0, ErrPersonnelInvalid
	} else if err != nil {
		return 0, err
	}
	return value, nil
}

// writePersonnelAudit 写入人员审计，并保持调用方约定的输入、输出和错误边界。
func writePersonnelAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.PersonnelAuditEvent, metadata map[string]any) error {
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

// normalizePersonnelPage 归一化人员页面，并保持调用方约定的输入、输出和错误边界。
func normalizePersonnelPage(pageNum, pageSize *int) {
	if *pageNum <= 0 {
		*pageNum = 1
	}
	if *pageSize <= 0 {
		*pageSize = 20
	}
}

// personnelNullableString 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelNullableString(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}

// uniquePersonnelStrings 执行人员，并保持调用方约定的输入、输出和错误边界。
func uniquePersonnelStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" && !seen[value] {
			seen[value], result = true, append(result, value)
		}
	}
	return result
}

// splitPersonnelCSV 执行人员表格文件，并保持调用方约定的输入、输出和错误边界。
func splitPersonnelCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	return uniquePersonnelStrings(strings.Split(value, ","))
}

// personnelStringContains 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelStringContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// personnelHandoverKind 执行人员交接班，并保持调用方约定的输入、输出和错误边界。
func personnelHandoverKind(jobFlag int) string {
	if jobFlag == 0 {
		return model.PersonnelHandoverKindDoctor
	}
	return model.PersonnelHandoverKindNurse
}

// personnelShiftDuration 计算人员班次，并保持调用方约定的输入、输出和错误边界。
func personnelShiftDuration(start, end string) string {
	startTime, startErr := time.Parse("15:04", start)
	endTime, endErr := time.Parse("15:04", end)
	if startErr != nil || endErr != nil {
		return ""
	}
	duration := endTime.Sub(startTime)
	if duration <= 0 {
		duration += 24 * time.Hour
	}
	hours := duration.Hours()
	return strconv.FormatFloat(hours, 'f', -1, 64) + "小时"
}

// personnelSeniority 执行人员，并保持调用方约定的输入、输出和错误边界。
func personnelSeniority(employmentDate string) string {
	start, err := time.Parse("2006-01-02", employmentDate)
	if err != nil {
		return ""
	}
	now := time.Now()
	years := now.Year() - start.Year()
	if now.YearDay() < start.YearDay() {
		years--
	}
	if years < 0 {
		return ""
	}
	return strconv.Itoa(years) + "年"
}

// nextPersonnelDate 执行人员日期，并保持调用方约定的输入、输出和错误边界。
func nextPersonnelDate(value string) string {
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return value
	}
	return parsed.AddDate(0, 0, 1).Format("2006-01-02")
}
