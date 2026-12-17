package personnelstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"encoding/json"
	"errors"
	"strings"
)

// ListPersonnelHandovers 查询人员交接班，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPersonnelHandovers(ctx context.Context, projectID int64, user model.User, query model.PersonnelHandoverQuery) (model.PersonnelHandoverPage, error) {
	normalizePersonnelPage(&query.PageNum, &query.PageSize)
	kind := personnelHandoverKind(query.JobFlag)
	where := []string{"h.project_id=?", "h.handover_kind=?", "h.status='ACTIVE'"}
	args := []any{projectID, kind}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "h"); scope != "" {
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
	rows, err := s.db.QueryContext(ctx, `SELECT `+personnelHandoverSelect+` FROM personnel_handovers h WHERE `+whereSQL+`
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
	if err := storehelper.ExpectAffected(result); err != nil {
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
	if err := storehelper.ExpectAffected(result); err != nil {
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
	if err := storehelper.ExpectAffected(result); err != nil {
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
	where := []string{"p.project_id=?", "p.status='ACTIVE'"}
	args := []any{projectID}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "p"); scope != "" {
		where, args = append(where, scope), append(args, scopeArgs...)
	}
	if condition = strings.TrimSpace(condition); condition != "" {
		like := "%" + condition + "%"
		where, args = append(where, "(p.employee_no LIKE ? OR p.display_name LIKE ?)"), append(args, like, like)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.user_id, p.employee_no,
		COALESCE(NULLIF(p.display_name, ''), p.employee_no),
		COALESCE(p.department_id, 0), COALESCE(p.department_name, ''),
		COALESCE(p.role_keys, '')
		FROM personnel_staff_profiles p
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY p.employee_no LIMIT 50`, args...)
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
