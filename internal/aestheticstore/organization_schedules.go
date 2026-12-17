package aestheticstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/aesthetic"
	"errors"
	"strings"
	"time"
)

func (s *Store) CreateShiftDefinition(ctx context.Context, actor aesthetic.Actor, input aesthetic.ShiftDefinitionInput) (aesthetic.ShiftDefinition, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	if err := aesthetic.ValidateShiftDefinition(input); err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	input.Status = normalizeStatus(input.Status, aesthetic.StoreStatusActive)
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	defer tx.Rollback()
	if err := ensureActiveStore(ctx, tx, actor.ProjectID, input.AestheticStoreID); err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO shift_definitions(project_id,aesthetic_store_id,shift_code,shift_name,start_time,end_time,spans_next_day,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.AestheticStoreID, strings.TrimSpace(input.ShiftCode), strings.TrimSpace(input.ShiftName), input.StartTime, input.EndTime, input.SpansNextDay, input.Status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.ShiftDefinition{}, aesthetic.ErrConflict
		}
		return aesthetic.ShiftDefinition{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.ShiftDefinition{ID: id, ProjectID: actor.ProjectID, AestheticStoreID: input.AestheticStoreID, ShiftCode: strings.TrimSpace(input.ShiftCode), ShiftName: strings.TrimSpace(input.ShiftName), StartTime: input.StartTime, EndTime: input.EndTime, SpansNextDay: input.SpansNextDay, Status: input.Status, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "shift_definition", id, "created", nil, value); err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	return value, nil
}

func (s *Store) UpdateShiftDefinition(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.ShiftDefinitionInput) (aesthetic.ShiftDefinition, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.ShiftDefinition{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateShiftDefinition(input); err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	defer tx.Rollback()
	before, err := lockedShiftDefinition(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	if before.Version != version {
		return aesthetic.ShiftDefinition{}, aesthetic.ErrVersionConflict
	}
	if input.AestheticStoreID != before.AestheticStoreID {
		return aesthetic.ShiftDefinition{}, aesthetic.ErrInvalidInput
	}
	input.Status = normalizeStatus(input.Status, before.Status)
	if err := ensureActiveStore(ctx, tx, actor.ProjectID, input.AestheticStoreID); err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE shift_definitions SET aesthetic_store_id=?,shift_code=?,shift_name=?,start_time=?,end_time=?,spans_next_day=?,status=?,version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND shift_definition_id=? AND version=?`, input.AestheticStoreID, strings.TrimSpace(input.ShiftCode), strings.TrimSpace(input.ShiftName), input.StartTime, input.EndTime, input.SpansNextDay, input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		if isDuplicate(err) {
			return aesthetic.ShiftDefinition{}, aesthetic.ErrConflict
		}
		return aesthetic.ShiftDefinition{}, err
	}
	after := aesthetic.ShiftDefinition{ID: id, ProjectID: actor.ProjectID, AestheticStoreID: input.AestheticStoreID, ShiftCode: strings.TrimSpace(input.ShiftCode), ShiftName: strings.TrimSpace(input.ShiftName), StartTime: input.StartTime, EndTime: input.EndTime, SpansNextDay: input.SpansNextDay, Status: input.Status, Version: version + 1, CreatedAt: before.CreatedAt, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "shift_definition", id, "updated", before, after); err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.ShiftDefinition{}, err
	}
	return after, nil
}

func lockedShiftDefinition(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.ShiftDefinition, error) {
	var value aesthetic.ShiftDefinition
	err := tx.QueryRowContext(ctx, `
		SELECT shift_definition_id,project_id,aesthetic_store_id,shift_code,shift_name,CAST(start_time AS CHAR),CAST(end_time AS CHAR),spans_next_day,status,version,created_at,updated_at
		FROM shift_definitions WHERE project_id=? AND shift_definition_id=? FOR UPDATE`, projectID, id).Scan(&value.ID, &value.ProjectID, &value.AestheticStoreID, &value.ShiftCode, &value.ShiftName, &value.StartTime, &value.EndTime, &value.SpansNextDay, &value.Status, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ShiftDefinition{}, aesthetic.ErrNotFound
	}
	return value, err
}

func ensureActiveStore(ctx context.Context, tx *sql.Tx, projectID, storeID int64) error {
	var id int64
	err := tx.QueryRowContext(ctx, `SELECT aesthetic_store_id FROM aesthetic_stores WHERE project_id=? AND aesthetic_store_id=? AND status='ACTIVE' AND deleted_at IS NULL FOR UPDATE`, projectID, storeID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	}
	return err
}

func (s *Store) CreateEmployeeSchedule(ctx context.Context, actor aesthetic.Actor, input aesthetic.EmployeeScheduleInput) (aesthetic.EmployeeSchedule, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	if err := aesthetic.ValidateEmployeeSchedule(input); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	input.Status = normalizeStatus(input.Status, aesthetic.EmployeeScheduleStatusScheduled)
	if input.Status != aesthetic.EmployeeScheduleStatusScheduled {
		return aesthetic.EmployeeSchedule{}, aesthetic.ErrInvalidTransition
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	defer tx.Rollback()
	if err := prepareScheduleEmployee(ctx, tx, actor.ProjectID, &input); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	if err := validateEmployeeScheduleWindow(ctx, tx, actor.ProjectID, input, true); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	if err := ensureEmployeeScheduleNoOverlap(ctx, tx, actor.ProjectID, 0, input); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO employee_schedules(project_id,aesthetic_store_id,shift_definition_id,aesthetic_employee_id,external_employee_user_id,external_department_id,schedule_date,scheduled_start,scheduled_end,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,'SCHEDULED',1,?,?,?,?)`, actor.ProjectID, input.AestheticStoreID, input.ShiftDefinitionID, nullableID(input.AestheticEmployeeID), input.ExternalEmployeeUserID, input.ExternalDepartmentID, input.ScheduleDate, input.ScheduledStart.UTC(), input.ScheduledEnd.UTC(), actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.EmployeeSchedule{}, aesthetic.ErrConflict
		}
		return aesthetic.EmployeeSchedule{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.EmployeeSchedule{ID: id, ProjectID: actor.ProjectID, AestheticStoreID: input.AestheticStoreID, ShiftDefinitionID: input.ShiftDefinitionID, AestheticEmployeeID: input.AestheticEmployeeID, ExternalEmployeeUserID: input.ExternalEmployeeUserID, ExternalDepartmentID: input.ExternalDepartmentID, ScheduleDate: input.ScheduleDate, ScheduledStart: input.ScheduledStart.UTC(), ScheduledEnd: input.ScheduledEnd.UTC(), Status: aesthetic.EmployeeScheduleStatusScheduled, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "employee_schedule", id, "created", nil, value); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	return value, nil
}

func (s *Store) UpdateEmployeeSchedule(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.EmployeeScheduleInput) (aesthetic.EmployeeSchedule, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.EmployeeSchedule{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateEmployeeSchedule(input); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	defer tx.Rollback()
	before, err := lockedEmployeeSchedule(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	if before.Version != version {
		return aesthetic.EmployeeSchedule{}, aesthetic.ErrVersionConflict
	}
	if err := prepareScheduleEmployee(ctx, tx, actor.ProjectID, &input); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	if input.AestheticStoreID != before.AestheticStoreID || input.ShiftDefinitionID != before.ShiftDefinitionID || input.AestheticEmployeeID != before.AestheticEmployeeID || input.ExternalEmployeeUserID != before.ExternalEmployeeUserID {
		return aesthetic.EmployeeSchedule{}, aesthetic.ErrInvalidInput
	}
	input.Status = normalizeStatus(input.Status, before.Status)
	if before.Status == aesthetic.EmployeeScheduleStatusCancelled && input.Status != before.Status {
		return aesthetic.EmployeeSchedule{}, aesthetic.ErrInvalidTransition
	}
	if err := validateEmployeeScheduleWindow(ctx, tx, actor.ProjectID, input, input.Status == aesthetic.EmployeeScheduleStatusScheduled); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	if input.Status == aesthetic.EmployeeScheduleStatusScheduled {
		if err := ensureEmployeeScheduleNoOverlap(ctx, tx, actor.ProjectID, id, input); err != nil {
			return aesthetic.EmployeeSchedule{}, err
		}
	}
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE employee_schedules SET aesthetic_store_id=?,shift_definition_id=?,aesthetic_employee_id=?,external_employee_user_id=?,external_department_id=?,schedule_date=?,scheduled_start=?,scheduled_end=?,status=?,version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND employee_schedule_id=? AND version=?`, input.AestheticStoreID, input.ShiftDefinitionID, nullableID(input.AestheticEmployeeID), input.ExternalEmployeeUserID, input.ExternalDepartmentID, input.ScheduleDate, input.ScheduledStart.UTC(), input.ScheduledEnd.UTC(), input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		if isDuplicate(err) {
			return aesthetic.EmployeeSchedule{}, aesthetic.ErrConflict
		}
		return aesthetic.EmployeeSchedule{}, err
	}
	after := aesthetic.EmployeeSchedule{ID: id, ProjectID: actor.ProjectID, AestheticStoreID: input.AestheticStoreID, ShiftDefinitionID: input.ShiftDefinitionID, AestheticEmployeeID: input.AestheticEmployeeID, ExternalEmployeeUserID: input.ExternalEmployeeUserID, ExternalDepartmentID: input.ExternalDepartmentID, ScheduleDate: input.ScheduleDate, ScheduledStart: input.ScheduledStart.UTC(), ScheduledEnd: input.ScheduledEnd.UTC(), Status: input.Status, Version: version + 1, CreatedAt: before.CreatedAt, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "employee_schedule", id, "updated", before, after); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.EmployeeSchedule{}, err
	}
	return after, nil
}

func lockedEmployeeSchedule(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.EmployeeSchedule, error) {
	var value aesthetic.EmployeeSchedule
	err := tx.QueryRowContext(ctx, `
		SELECT employee_schedule_id,project_id,aesthetic_store_id,shift_definition_id,COALESCE(aesthetic_employee_id,0),external_employee_user_id,external_department_id,CAST(schedule_date AS CHAR),scheduled_start,scheduled_end,status,version,created_at,updated_at
		FROM employee_schedules WHERE project_id=? AND employee_schedule_id=? FOR UPDATE`, projectID, id).Scan(&value.ID, &value.ProjectID, &value.AestheticStoreID, &value.ShiftDefinitionID, &value.AestheticEmployeeID, &value.ExternalEmployeeUserID, &value.ExternalDepartmentID, &value.ScheduleDate, &value.ScheduledStart, &value.ScheduledEnd, &value.Status, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.EmployeeSchedule{}, aesthetic.ErrNotFound
	}
	return value, err
}

func prepareScheduleEmployee(ctx context.Context, tx *sql.Tx, projectID int64, input *aesthetic.EmployeeScheduleInput) error {
	if input.AestheticEmployeeID == 0 {
		return nil
	}
	var platformUserID, platformDepartmentID int64
	err := tx.QueryRowContext(ctx, `
		SELECT e.platform_user_id,d.platform_department_id
		FROM aesthetic_employees e
		JOIN aesthetic_departments d ON d.project_id=e.project_id AND d.aesthetic_department_id=e.aesthetic_department_id
		WHERE e.project_id=? AND e.aesthetic_employee_id=? AND e.aesthetic_store_id=? AND e.status='ACTIVE'
		FOR UPDATE`, projectID, input.AestheticEmployeeID, input.AestheticStoreID).Scan(&platformUserID, &platformDepartmentID)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	}
	if err != nil {
		return err
	}
	input.ExternalEmployeeUserID = platformUserID
	input.ExternalDepartmentID = platformDepartmentID
	return nil
}

func ensureEmployeeScheduleNoOverlap(ctx context.Context, tx *sql.Tx, projectID, excludeID int64, input aesthetic.EmployeeScheduleInput) error {
	if input.AestheticEmployeeID == 0 {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT employee_schedule_id FROM employee_schedules
		WHERE project_id=? AND aesthetic_employee_id=? AND schedule_date=? AND status='SCHEDULED'
		  AND employee_schedule_id<>? AND scheduled_start<? AND scheduled_end>?
		FOR UPDATE`, projectID, input.AestheticEmployeeID, input.ScheduleDate, excludeID, input.ScheduledEnd.UTC(), input.ScheduledStart.UTC())
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return aesthetic.ErrConflict
	}
	return rows.Err()
}

func validateEmployeeScheduleWindow(ctx context.Context, tx *sql.Tx, projectID int64, input aesthetic.EmployeeScheduleInput, requireActive bool) error {
	var timezone, startClock, endClock, shiftStatus, storeStatus string
	var spansNextDay bool
	err := tx.QueryRowContext(ctx, `
		SELECT ast.timezone,CAST(sd.start_time AS CHAR),CAST(sd.end_time AS CHAR),sd.spans_next_day,sd.status,ast.status
		FROM shift_definitions sd
		JOIN aesthetic_stores ast ON ast.project_id=sd.project_id AND ast.aesthetic_store_id=sd.aesthetic_store_id AND ast.deleted_at IS NULL
		WHERE sd.project_id=? AND sd.shift_definition_id=? AND sd.aesthetic_store_id=?
		FOR UPDATE`, projectID, input.ShiftDefinitionID, input.AestheticStoreID).Scan(&timezone, &startClock, &endClock, &spansNextDay, &shiftStatus, &storeStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	}
	if err != nil {
		return err
	}
	if requireActive && (shiftStatus != aesthetic.StoreStatusActive || storeStatus != aesthetic.StoreStatusActive) {
		return aesthetic.ErrInvalidTransition
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return aesthetic.ErrInvalidInput
	}
	date, err := time.ParseInLocation(time.DateOnly, input.ScheduleDate, location)
	if err != nil {
		return aesthetic.ErrInvalidInput
	}
	start, err := clockOnDate(date, startClock, location)
	if err != nil {
		return aesthetic.ErrInvalidInput
	}
	end, err := clockOnDate(date, endClock, location)
	if err != nil {
		return aesthetic.ErrInvalidInput
	}
	if spansNextDay {
		end = end.AddDate(0, 0, 1)
	}
	if input.ScheduledStart.UTC().Before(start.UTC()) || input.ScheduledEnd.UTC().After(end.UTC()) || input.ScheduledStart.In(location).Format(time.DateOnly) != input.ScheduleDate {
		return aesthetic.ErrInvalidInput
	}
	return nil
}

func clockOnDate(date time.Time, value string, location *time.Location) (time.Time, error) {
	var parsed time.Time
	var err error
	for _, layout := range []string{"15:04:05", "15:04"} {
		parsed, err = time.Parse(layout, value)
		if err == nil {
			return time.Date(date.Year(), date.Month(), date.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), 0, location), nil
		}
	}
	return time.Time{}, err
}
