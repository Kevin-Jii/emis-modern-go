package personnelstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"errors"
	"strings"
)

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
	if storehelper.IsDuplicateKey(err) {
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
	if storehelper.IsDuplicateKey(err) {
		return model.PersonnelShift{}, ErrConflict
	}
	if err != nil {
		return model.PersonnelShift{}, err
	}
	if err := storehelper.ExpectAffected(result); err != nil {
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
	if err := storehelper.ExpectAffected(result); err != nil {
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
		if err := storehelper.ExpectAffected(result); err != nil {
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
	if err := storehelper.ExpectAffected(result); err != nil {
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
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "s"); scope != "" {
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
				if storehelper.IsDuplicateKey(err) {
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
			if err := storehelper.ExpectAffected(result); err != nil {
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
