package aestheticstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/aesthetic"
	"errors"
	"strings"
	"time"
)

func (s *Store) CreateCustomerServiceAssignment(ctx context.Context, actor aesthetic.Actor, input aesthetic.CustomerServiceAssignmentInput) (aesthetic.CustomerServiceAssignment, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.CustomerServiceAssignment{}, err
	}
	if err := aesthetic.ValidateCustomerServiceAssignment(input); err != nil {
		return aesthetic.CustomerServiceAssignment{}, err
	}
	input.ServiceRole = normalizeStatus(input.ServiceRole, "")
	input.Status = normalizeStatus(input.Status, aesthetic.AssignmentStatusActive)
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.CustomerServiceAssignment{}, err
	}
	defer tx.Rollback()
	if err := ensureAssignmentReferences(ctx, tx, actor.ProjectID, input, input.Status == aesthetic.AssignmentStatusActive); err != nil {
		return aesthetic.CustomerServiceAssignment{}, err
	}
	if err := ensureSinglePrimaryAssignment(ctx, tx, actor.ProjectID, 0, input); err != nil {
		return aesthetic.CustomerServiceAssignment{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `INSERT INTO customer_service_assignments(project_id,customer_id,customer_ownership_id,ownership_store_id,aesthetic_employee_id,service_role,is_primary,effective_at,effective_until,status,version,created_by,updated_by,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.CustomerID, input.CustomerOwnershipID, input.OwnershipStoreID, input.AestheticEmployeeID, input.ServiceRole, input.IsPrimary, input.EffectiveAt.UTC(), nullableTime(input.EffectiveUntil), input.Status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.CustomerServiceAssignment{}, aesthetic.ErrConflict
		}
		return aesthetic.CustomerServiceAssignment{}, err
	}
	id, _ := result.LastInsertId()
	v := assignmentValue(id, actor.ProjectID, input, 1, now, now)
	if err := s.writeChange(ctx, tx, actor, "customer_service_assignment", id, "created", nil, v); err != nil {
		return v, err
	}
	if err := tx.Commit(); err != nil {
		return v, err
	}
	return v, nil
}

func (s *Store) UpdateCustomerServiceAssignment(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.CustomerServiceAssignmentInput) (aesthetic.CustomerServiceAssignment, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.CustomerServiceAssignment{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateCustomerServiceAssignment(input); err != nil {
		return aesthetic.CustomerServiceAssignment{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.CustomerServiceAssignment{}, err
	}
	defer tx.Rollback()
	before, err := lockedAssignment(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return before, err
	}
	if before.Version != version {
		return before, aesthetic.ErrVersionConflict
	}
	if input.CustomerID != before.CustomerID || input.CustomerOwnershipID != before.CustomerOwnershipID || input.OwnershipStoreID != before.OwnershipStoreID || input.AestheticEmployeeID != before.AestheticEmployeeID || normalizeStatus(input.ServiceRole, "") != before.ServiceRole {
		return before, aesthetic.ErrInvalidInput
	}
	input.Status = normalizeStatus(input.Status, before.Status)
	if before.Status == aesthetic.AssignmentStatusEnded && input.Status != before.Status {
		return before, aesthetic.ErrInvalidTransition
	}
	if err := ensureAssignmentReferences(ctx, tx, actor.ProjectID, input, input.Status == aesthetic.AssignmentStatusActive); err != nil {
		return before, err
	}
	if err := ensureSinglePrimaryAssignment(ctx, tx, actor.ProjectID, id, input); err != nil {
		return before, err
	}
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE customer_service_assignments SET is_primary=?,effective_at=?,effective_until=?,status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND customer_service_assignment_id=? AND version=?`, input.IsPrimary, input.EffectiveAt.UTC(), nullableTime(input.EffectiveUntil), input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		return before, err
	}
	after := assignmentValue(id, actor.ProjectID, input, version+1, before.CreatedAt, now)
	if err := s.writeChange(ctx, tx, actor, "customer_service_assignment", id, "updated", before, after); err != nil {
		return after, err
	}
	if err := tx.Commit(); err != nil {
		return after, err
	}
	return after, nil
}

func assignmentValue(id, projectID int64, input aesthetic.CustomerServiceAssignmentInput, version int64, created, updated time.Time) aesthetic.CustomerServiceAssignment {
	return aesthetic.CustomerServiceAssignment{ID: id, ProjectID: projectID, CustomerID: input.CustomerID, CustomerOwnershipID: input.CustomerOwnershipID, OwnershipStoreID: input.OwnershipStoreID, AestheticEmployeeID: input.AestheticEmployeeID, ServiceRole: normalizeStatus(input.ServiceRole, ""), IsPrimary: input.IsPrimary, EffectiveAt: input.EffectiveAt.UTC(), EffectiveUntil: utcTimePointer(input.EffectiveUntil), Status: input.Status, Version: version, CreatedAt: created, UpdatedAt: updated}
}

func lockedAssignment(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.CustomerServiceAssignment, error) {
	var v aesthetic.CustomerServiceAssignment
	var until sql.NullTime
	err := tx.QueryRowContext(ctx, `SELECT customer_service_assignment_id,project_id,customer_id,customer_ownership_id,ownership_store_id,aesthetic_employee_id,service_role,is_primary,effective_at,effective_until,status,version,created_at,updated_at FROM customer_service_assignments WHERE project_id=? AND customer_service_assignment_id=? FOR UPDATE`, projectID, id).Scan(&v.ID, &v.ProjectID, &v.CustomerID, &v.CustomerOwnershipID, &v.OwnershipStoreID, &v.AestheticEmployeeID, &v.ServiceRole, &v.IsPrimary, &v.EffectiveAt, &until, &v.Status, &v.Version, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return v, aesthetic.ErrNotFound
	}
	if err == nil && until.Valid {
		v.EffectiveUntil = &until.Time
	}
	return v, err
}

func ensureAssignmentReferences(ctx context.Context, tx *sql.Tx, projectID int64, input aesthetic.CustomerServiceAssignmentInput, active bool) error {
	var id int64
	q := `SELECT co.customer_ownership_id FROM customer_ownerships co JOIN aesthetic_employees e ON e.project_id=co.project_id AND e.aesthetic_employee_id=? AND e.aesthetic_store_id=co.aesthetic_store_id WHERE co.project_id=? AND co.customer_ownership_id=? AND co.customer_id=? AND co.aesthetic_store_id=?`
	if active {
		q += " AND co.status='ACTIVE' AND e.status='ACTIVE'"
	}
	q += " AND e.position_type=? FOR UPDATE"
	err := tx.QueryRowContext(ctx, q, input.AestheticEmployeeID, projectID, input.CustomerOwnershipID, input.CustomerID, input.OwnershipStoreID, normalizeStatus(input.ServiceRole, "")).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	}
	return err
}

func ensureSinglePrimaryAssignment(ctx context.Context, tx *sql.Tx, projectID, excludeID int64, input aesthetic.CustomerServiceAssignmentInput) error {
	if !input.IsPrimary || normalizeStatus(input.Status, aesthetic.AssignmentStatusActive) != aesthetic.AssignmentStatusActive {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT customer_service_assignment_id FROM customer_service_assignments WHERE project_id=? AND customer_id=? AND service_role=? AND is_primary=1 AND status='ACTIVE' AND customer_service_assignment_id<>? FOR UPDATE`, projectID, input.CustomerID, normalizeStatus(input.ServiceRole, ""), excludeID)
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return aesthetic.ErrConflict
	}
	return rows.Err()
}

func (s *Store) CreateDepartmentSchedule(ctx context.Context, actor aesthetic.Actor, input aesthetic.DepartmentScheduleInput) (aesthetic.DepartmentSchedule, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.DepartmentSchedule{}, err
	}
	if err := aesthetic.ValidateDepartmentSchedule(input); err != nil {
		return aesthetic.DepartmentSchedule{}, err
	}
	input.Status = normalizeStatus(input.Status, aesthetic.DepartmentScheduleStatusScheduled)
	if input.Status != aesthetic.DepartmentScheduleStatusScheduled {
		return aesthetic.DepartmentSchedule{}, aesthetic.ErrInvalidTransition
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.DepartmentSchedule{}, err
	}
	defer tx.Rollback()
	if err := ensureDepartmentScheduleReferences(ctx, tx, actor.ProjectID, input, true); err != nil {
		return aesthetic.DepartmentSchedule{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `INSERT INTO department_schedules(project_id,aesthetic_store_id,aesthetic_department_id,shift_definition_id,schedule_date,required_staff_count,notes,status,version,created_by,updated_by,created_at,updated_at) VALUES(?,?,?,?,?,?,?,'SCHEDULED',1,?,?,?,?)`, actor.ProjectID, input.AestheticStoreID, input.AestheticDepartmentID, input.ShiftDefinitionID, input.ScheduleDate, input.RequiredStaffCount, strings.TrimSpace(input.Notes), actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.DepartmentSchedule{}, aesthetic.ErrConflict
		}
		return aesthetic.DepartmentSchedule{}, err
	}
	id, _ := result.LastInsertId()
	v := departmentScheduleValue(id, actor.ProjectID, input, 1, now, now)
	v.Status = aesthetic.DepartmentScheduleStatusScheduled
	if err := s.writeChange(ctx, tx, actor, "department_schedule", id, "created", nil, v); err != nil {
		return v, err
	}
	if err := tx.Commit(); err != nil {
		return v, err
	}
	return v, nil
}

func (s *Store) UpdateDepartmentSchedule(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.DepartmentScheduleInput) (aesthetic.DepartmentSchedule, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.DepartmentSchedule{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateDepartmentSchedule(input); err != nil {
		return aesthetic.DepartmentSchedule{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.DepartmentSchedule{}, err
	}
	defer tx.Rollback()
	before, err := lockedDepartmentSchedule(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return before, err
	}
	if before.Version != version {
		return before, aesthetic.ErrVersionConflict
	}
	if input.AestheticStoreID != before.AestheticStoreID || input.AestheticDepartmentID != before.AestheticDepartmentID || input.ShiftDefinitionID != before.ShiftDefinitionID || input.ScheduleDate != before.ScheduleDate {
		return before, aesthetic.ErrInvalidInput
	}
	input.Status = normalizeStatus(input.Status, before.Status)
	if before.Status == aesthetic.DepartmentScheduleStatusCancelled && input.Status != before.Status {
		return before, aesthetic.ErrInvalidTransition
	}
	if err := ensureDepartmentScheduleReferences(ctx, tx, actor.ProjectID, input, input.Status == aesthetic.DepartmentScheduleStatusScheduled); err != nil {
		return before, err
	}
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE department_schedules SET required_staff_count=?,notes=?,status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND department_schedule_id=? AND version=?`, input.RequiredStaffCount, strings.TrimSpace(input.Notes), input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		return before, err
	}
	after := departmentScheduleValue(id, actor.ProjectID, input, version+1, before.CreatedAt, now)
	if err := s.writeChange(ctx, tx, actor, "department_schedule", id, "updated", before, after); err != nil {
		return after, err
	}
	if err := tx.Commit(); err != nil {
		return after, err
	}
	return after, nil
}

func departmentScheduleValue(id, projectID int64, input aesthetic.DepartmentScheduleInput, version int64, created, updated time.Time) aesthetic.DepartmentSchedule {
	return aesthetic.DepartmentSchedule{ID: id, ProjectID: projectID, AestheticStoreID: input.AestheticStoreID, AestheticDepartmentID: input.AestheticDepartmentID, ShiftDefinitionID: input.ShiftDefinitionID, ScheduleDate: input.ScheduleDate, RequiredStaffCount: input.RequiredStaffCount, Notes: strings.TrimSpace(input.Notes), Status: input.Status, Version: version, CreatedAt: created, UpdatedAt: updated}
}

func lockedDepartmentSchedule(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.DepartmentSchedule, error) {
	var v aesthetic.DepartmentSchedule
	err := tx.QueryRowContext(ctx, `SELECT department_schedule_id,project_id,aesthetic_store_id,aesthetic_department_id,shift_definition_id,CAST(schedule_date AS CHAR),required_staff_count,notes,status,version,created_at,updated_at FROM department_schedules WHERE project_id=? AND department_schedule_id=? FOR UPDATE`, projectID, id).Scan(&v.ID, &v.ProjectID, &v.AestheticStoreID, &v.AestheticDepartmentID, &v.ShiftDefinitionID, &v.ScheduleDate, &v.RequiredStaffCount, &v.Notes, &v.Status, &v.Version, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return v, aesthetic.ErrNotFound
	}
	return v, err
}

func ensureDepartmentScheduleReferences(ctx context.Context, tx *sql.Tx, projectID int64, input aesthetic.DepartmentScheduleInput, active bool) error {
	var id int64
	q := `SELECT d.aesthetic_department_id FROM aesthetic_departments d JOIN shift_definitions sd ON sd.project_id=d.project_id AND sd.aesthetic_store_id=d.aesthetic_store_id AND sd.shift_definition_id=? WHERE d.project_id=? AND d.aesthetic_department_id=? AND d.aesthetic_store_id=?`
	if active {
		q += " AND d.status='ACTIVE' AND sd.status='ACTIVE'"
	}
	q += " FOR UPDATE"
	err := tx.QueryRowContext(ctx, q, input.ShiftDefinitionID, projectID, input.AestheticDepartmentID, input.AestheticStoreID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	}
	return err
}
