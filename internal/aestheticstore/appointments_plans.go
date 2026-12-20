package aestheticstore

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/campusctx"
)

type resourceSlotConfig struct {
	id               int64
	slotMinutes      int
	resourceType     string
	externalUserID   int64
	departmentID     int64
	aestheticStoreID int64
}

type materializedSlot struct {
	Start time.Time
	End   time.Time
}

func requiredAppointmentResourceTypes(appointmentType string) (map[string]bool, error) {
	switch normalizeStatus(appointmentType, "") {
	case "CONSULTATION", "REVIEW":
		return map[string]bool{"STAFF": false, "ROOM": false}, nil
	case "TREATMENT":
		return map[string]bool{"STAFF": false, "ROOM": false, "EQUIPMENT": false}, nil
	default:
		return nil, aesthetic.ErrInvalidInput
	}
}

func materializeSlots(start, end time.Time, slotMinutes int) []materializedSlot {
	if slotMinutes <= 0 || !end.After(start) {
		return nil
	}
	duration := time.Duration(slotMinutes) * time.Minute
	start = start.UTC()
	end = end.UTC()
	anchor := time.Unix(0, 0).UTC()
	first := anchor.Add(start.Sub(anchor) / duration * duration)
	result := make([]materializedSlot, 0, int(end.Sub(first)/duration)+1)
	for cursor := first; cursor.Before(end); cursor = cursor.Add(duration) {
		result = append(result, materializedSlot{Start: cursor, End: cursor.Add(duration)})
	}
	return result
}

func (s *Store) CreateAppointment(ctx context.Context, actor aesthetic.Actor, input aesthetic.AppointmentInput) (aesthetic.Appointment, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.Appointment{}, err
	}
	if err := aesthetic.ValidateAppointment(input); err != nil {
		return aesthetic.Appointment{}, err
	}
	if input.ConsultantUserID <= 0 || input.DepartmentID <= 0 {
		return aesthetic.Appointment{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.Appointment{}, err
	}
	defer tx.Rollback()
	if err := ensureActiveStore(ctx, tx, actor.ProjectID, input.ServiceStoreID); err != nil {
		return aesthetic.Appointment{}, err
	}
	resourceIDs := slices.Clone(input.ResourceIDs)
	slices.Sort(resourceIDs)
	args := make([]any, 0, len(resourceIDs)+1)
	args = append(args, actor.ProjectID)
	for _, id := range resourceIDs {
		args = append(args, id)
	}
	rows, err := tx.QueryContext(ctx, `SELECT resource_id,slot_minutes,resource_type,external_user_id,department_id,COALESCE(aesthetic_store_id,0) FROM resources WHERE project_id=? AND resource_id IN (`+placeholders(len(resourceIDs))+`) AND status='ACTIVE' AND deleted_at IS NULL ORDER BY resource_id FOR UPDATE`, args...)
	if err != nil {
		return aesthetic.Appointment{}, err
	}
	var resources []resourceSlotConfig
	for rows.Next() {
		var resource resourceSlotConfig
		if err := rows.Scan(&resource.id, &resource.slotMinutes, &resource.resourceType, &resource.externalUserID, &resource.departmentID, &resource.aestheticStoreID); err != nil {
			rows.Close()
			return aesthetic.Appointment{}, err
		}
		resources = append(resources, resource)
	}
	if err := rows.Close(); err != nil {
		return aesthetic.Appointment{}, err
	}
	if len(resources) != len(resourceIDs) {
		return aesthetic.Appointment{}, aesthetic.ErrNotFound
	}
	appointmentType := normalizeStatus(input.AppointmentType, "")
	requiredTypes, err := requiredAppointmentResourceTypes(appointmentType)
	if err != nil {
		return aesthetic.Appointment{}, err
	}
	consultantMatched := false
	for _, resource := range resources {
		resourceType := normalizeStatus(resource.resourceType, "")
		if resource.aestheticStoreID != input.ServiceStoreID {
			return aesthetic.Appointment{}, aesthetic.ErrInvalidInput
		}
		if _, required := requiredTypes[resourceType]; required {
			requiredTypes[resourceType] = true
		}
		if resource.departmentID != 0 && resource.departmentID != input.DepartmentID {
			return aesthetic.Appointment{}, aesthetic.ErrInvalidInput
		}
		if resourceType == "STAFF" {
			if resource.externalUserID <= 0 || resource.departmentID != input.DepartmentID {
				return aesthetic.Appointment{}, aesthetic.ErrInvalidInput
			}
			if resource.externalUserID == input.ConsultantUserID {
				consultantMatched = true
			}
		}
	}
	for _, found := range requiredTypes {
		if !found {
			return aesthetic.Appointment{}, aesthetic.ErrInvalidInput
		}
	}
	if !consultantMatched {
		return aesthetic.Appointment{}, aesthetic.ErrInvalidInput
	}
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return aesthetic.Appointment{}, err
	}
	localStart := input.ScheduledStart.In(location)
	localEnd := input.ScheduledEnd.In(location)
	if localStart.Format(time.DateOnly) != localEnd.Format(time.DateOnly) {
		return aesthetic.Appointment{}, aesthetic.ErrAppointmentConflict
	}
	for _, resource := range resources {
		var scheduleID int64
		var scheduleQuery string
		var scheduleArgs []any
		if normalizeStatus(resource.resourceType, "") == "STAFF" {
			scheduleQuery = `
				SELECT ws.work_schedule_id
				FROM resource_work_schedules ws
				JOIN employee_schedules es
				  ON es.project_id=ws.project_id AND es.employee_schedule_id=ws.employee_schedule_id
				 AND es.aesthetic_store_id=ws.aesthetic_store_id AND es.shift_definition_id=ws.shift_definition_id
				JOIN shift_definitions sd
				  ON sd.project_id=ws.project_id AND sd.shift_definition_id=ws.shift_definition_id
				 AND sd.aesthetic_store_id=ws.aesthetic_store_id AND sd.status='ACTIVE'
				JOIN aesthetic_stores ast
				  ON ast.project_id=ws.project_id AND ast.aesthetic_store_id=ws.aesthetic_store_id
				 AND ast.status='ACTIVE' AND ast.deleted_at IS NULL
				WHERE ws.project_id=? AND ws.resource_id=? AND ws.schedule_date=? AND ws.status='AVAILABLE'
				  AND ws.aesthetic_store_id=? AND ws.shift_definition_id IS NOT NULL AND ws.employee_schedule_id IS NOT NULL
				  AND ws.start_time<=? AND ws.end_time>=?
				  AND es.external_employee_user_id=? AND es.external_department_id=? AND es.status='SCHEDULED'
				  AND es.scheduled_start<=? AND es.scheduled_end>=?
				ORDER BY ws.start_time LIMIT 1 FOR UPDATE`
			scheduleArgs = []any{actor.ProjectID, resource.id, localStart.Format(time.DateOnly), input.ServiceStoreID, localStart.Format(time.TimeOnly), localEnd.Format(time.TimeOnly), resource.externalUserID, resource.departmentID, input.ScheduledStart.UTC(), input.ScheduledEnd.UTC()}
		} else {
			scheduleQuery = `
				SELECT work_schedule_id
				FROM resource_work_schedules
				WHERE project_id=? AND resource_id=? AND schedule_date=? AND status='AVAILABLE'
				  AND aesthetic_store_id=?
				  AND start_time<=? AND end_time>=?
				ORDER BY start_time LIMIT 1 FOR UPDATE`
			scheduleArgs = []any{actor.ProjectID, resource.id, localStart.Format(time.DateOnly), input.ServiceStoreID, localStart.Format(time.TimeOnly), localEnd.Format(time.TimeOnly)}
		}
		err := tx.QueryRowContext(ctx, scheduleQuery, scheduleArgs...).Scan(&scheduleID)
		if errors.Is(err, sql.ErrNoRows) {
			return aesthetic.Appointment{}, aesthetic.ErrAppointmentConflict
		}
		if err != nil {
			return aesthetic.Appointment{}, err
		}
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO appointments(project_id,customer_id,service_store_id,appointment_no,appointment_type,scheduled_start,scheduled_end,provider_user_id,consultant_user_id,department_id,status,notes,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,'REQUESTED',?,1,?,?,?,?)`, actor.ProjectID, input.CustomerID, input.ServiceStoreID, input.AppointmentNo, appointmentType, input.ScheduledStart.UTC(), input.ScheduledEnd.UTC(), input.ConsultantUserID, input.ConsultantUserID, input.DepartmentID, input.Notes, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.Appointment{}, aesthetic.ErrConflict
		}
		return aesthetic.Appointment{}, err
	}
	appointmentID, _ := result.LastInsertId()
	if err := campusctx.Stamp(ctx, tx, "appointments",
		"appointment_id=? AND project_id=?", appointmentID, actor.ProjectID); err != nil {
		return aesthetic.Appointment{}, err
	}
	for _, resource := range resources {
		binding, err := tx.ExecContext(ctx, `
			INSERT INTO appointment_resources(project_id,appointment_id,service_store_id,resource_id,reservation_status,version,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,'BOOKED',1,?,?,?,?)`, actor.ProjectID, appointmentID, input.ServiceStoreID, resource.id, actor.UserID, actor.UserID, now, now)
		if err != nil {
			return aesthetic.Appointment{}, err
		}
		bindingID, _ := binding.LastInsertId()
		for _, slot := range materializeSlots(input.ScheduledStart, input.ScheduledEnd, resource.slotMinutes) {
			_, err := tx.ExecContext(ctx, `
				INSERT INTO appointment_resource_slots(project_id,appointment_resource_id,appointment_id,resource_id,slot_start,slot_end,version,created_at,updated_at)
				VALUES(?,?,?,?,?,?,1,?,?)`, actor.ProjectID, bindingID, appointmentID, resource.id, slot.Start, slot.End, now, now)
			if err != nil {
				if isDuplicate(err) {
					return aesthetic.Appointment{}, aesthetic.ErrAppointmentConflict
				}
				return aesthetic.Appointment{}, err
			}
		}
	}
	value := aesthetic.Appointment{ID: appointmentID, ProjectID: actor.ProjectID, CustomerID: input.CustomerID, ServiceStoreID: input.ServiceStoreID, AppointmentNo: input.AppointmentNo, AppointmentType: appointmentType, ScheduledStart: input.ScheduledStart.UTC(), ScheduledEnd: input.ScheduledEnd.UTC(), ConsultantUserID: input.ConsultantUserID, DepartmentID: input.DepartmentID, Status: "REQUESTED", Notes: input.Notes, ResourceIDs: resourceIDs, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "appointment", appointmentID, "created", nil, value); err != nil {
		return aesthetic.Appointment{}, err
	}
	if err := tx.Commit(); err != nil {
		if isDuplicate(err) {
			return aesthetic.Appointment{}, aesthetic.ErrAppointmentConflict
		}
		return aesthetic.Appointment{}, err
	}
	return value, nil
}

func (s *Store) TransitionAppointment(ctx context.Context, actor aesthetic.Actor, appointmentID, version int64, next string) (aesthetic.Appointment, error) {
	if err := validateActor(actor); err != nil || appointmentID <= 0 || version <= 0 {
		return aesthetic.Appointment{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Appointment{}, err
	}
	defer tx.Rollback()
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if err := campusctx.EnsureVisible(ctx, tx, aesthetic.ErrNotFound, "appointments", campusID, narrowing,
		"project_id=? AND appointment_id=?", actor.ProjectID, appointmentID); err != nil {
		return aesthetic.Appointment{}, err
	}
	before, err := scanAppointment(tx.QueryRowContext(ctx, `
		SELECT appointment_id,project_id,customer_id,service_store_id,appointment_no,appointment_type,scheduled_start,scheduled_end,consultant_user_id,department_id,status,notes,version,created_at,updated_at
		FROM appointments WHERE project_id=? AND appointment_id=? FOR UPDATE`, actor.ProjectID, appointmentID))
	if err != nil {
		return aesthetic.Appointment{}, err
	}
	if before.Version != version {
		return aesthetic.Appointment{}, aesthetic.ErrVersionConflict
	}
	next = normalizeStatus(next, "")
	if err := aesthetic.ValidateTransition("appointment", before.Status, next); err != nil {
		return aesthetic.Appointment{}, err
	}
	now := s.now()
	arrived, completed := any(nil), any(nil)
	switch next {
	case "ARRIVED":
		arrived = now
	case "COMPLETED":
		completed = now
	}
	err = rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE appointments SET status=?,checked_in_at=COALESCE(?,checked_in_at),completed_at=COALESCE(?,completed_at),version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND appointment_id=? AND version=?`, next, arrived, completed, actor.UserID, now, actor.ProjectID, appointmentID, version))
	if err != nil {
		return aesthetic.Appointment{}, err
	}
	after := before
	after.Status, after.Version, after.UpdatedAt = next, version+1, now
	if err := s.writeChange(ctx, tx, actor, "appointment", appointmentID, "status_changed", before, after); err != nil {
		return aesthetic.Appointment{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Appointment{}, err
	}
	return after, nil
}

func scanAppointment(row *sql.Row) (aesthetic.Appointment, error) {
	var value aesthetic.Appointment
	err := row.Scan(&value.ID, &value.ProjectID, &value.CustomerID, &value.ServiceStoreID, &value.AppointmentNo, &value.AppointmentType, &value.ScheduledStart, &value.ScheduledEnd, &value.ConsultantUserID, &value.DepartmentID, &value.Status, &value.Notes, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.Appointment{}, aesthetic.ErrNotFound
	}
	return value, err
}

func (s *Store) CreateConsultationPlan(ctx context.Context, actor aesthetic.Actor, input aesthetic.ConsultationPlanInput) (aesthetic.ConsultationPlan, error) {
	if err := validateActor(actor); err != nil || input.ConsultationID <= 0 || input.AppointmentID <= 0 || input.CustomerID <= 0 || strings.TrimSpace(input.PlanNo) == "" || strings.TrimSpace(input.Title) == "" || len(input.Items) == 0 {
		return aesthetic.ConsultationPlan{}, aesthetic.ErrInvalidInput
	}
	for _, item := range input.Items {
		if item.CatalogItemID <= 0 || item.Quantity <= 0 {
			return aesthetic.ConsultationPlan{}, aesthetic.ErrInvalidInput
		}
		if _, err := aesthetic.ParseMoney(item.UnitPrice); err != nil {
			return aesthetic.ConsultationPlan{}, err
		}
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.ConsultationPlan{}, err
	}
	defer tx.Rollback()
	var consultationID int64
	err = tx.QueryRowContext(ctx, `
			SELECT c.consultation_id
			FROM consultations c
			JOIN appointments a
			  ON a.project_id=c.project_id AND a.appointment_id=c.appointment_id AND a.customer_id=c.customer_id
			WHERE c.project_id=? AND c.consultation_id=? AND c.appointment_id=? AND c.customer_id=?
			  AND c.status='COMPLETED'
			FOR UPDATE`, actor.ProjectID, input.ConsultationID, input.AppointmentID, input.CustomerID).Scan(&consultationID)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ConsultationPlan{}, aesthetic.ErrInvalidInput
	}
	if err != nil {
		return aesthetic.ConsultationPlan{}, err
	}
	now := s.now()
	owner := input.OwnerUserID
	if owner <= 0 {
		owner = actor.UserID
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO treatment_plans(project_id,customer_id,consultation_id,appointment_id,plan_no,title,summary,status,owner_user_id,consultant_user_id,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,'DRAFT',?,?,1,?,?,?,?)`, actor.ProjectID, input.CustomerID, nullableID(input.ConsultationID), nullableID(input.AppointmentID), input.PlanNo, input.Title, input.Summary, owner, owner, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.ConsultationPlan{}, aesthetic.ErrConflict
		}
		return aesthetic.ConsultationPlan{}, err
	}
	id, _ := result.LastInsertId()
	for index, item := range input.Items {
		itemResult, err := tx.ExecContext(ctx, `
				INSERT INTO treatment_plan_items(project_id,treatment_plan_id,catalog_item_id,package_id,quantity,list_price,discount,final_price,notes,sort_order,version,created_by,updated_by,created_at,updated_at)
				VALUES(?,?,?,?,?,?,0.00,?,?,?,1,?,?,?,?)`, actor.ProjectID, id, item.CatalogItemID, nullableID(item.PackageID), item.Quantity, item.UnitPrice, item.UnitPrice, item.Description, index, actor.UserID, actor.UserID, now, now)
		if err != nil {
			return aesthetic.ConsultationPlan{}, err
		}
		input.Items[index].TreatmentPlanItemID, _ = itemResult.LastInsertId()
	}
	value := aesthetic.ConsultationPlan{ID: id, ProjectID: actor.ProjectID, ConsultationID: input.ConsultationID, AppointmentID: input.AppointmentID, CustomerID: input.CustomerID, PlanNo: input.PlanNo, Title: input.Title, Summary: input.Summary, OwnerUserID: owner, Status: "DRAFT", Version: 1, Items: input.Items, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "consultation_plan", id, "created", nil, value); err != nil {
		return aesthetic.ConsultationPlan{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.ConsultationPlan{}, err
	}
	return value, nil
}

func (s *Store) TransitionConsultationPlan(ctx context.Context, actor aesthetic.Actor, planID, version int64, next string) (aesthetic.ConsultationPlan, error) {
	if err := validateActor(actor); err != nil || planID <= 0 || version <= 0 {
		return aesthetic.ConsultationPlan{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.ConsultationPlan{}, err
	}
	defer tx.Rollback()
	var before aesthetic.ConsultationPlan
	err = tx.QueryRowContext(ctx, `SELECT treatment_plan_id,project_id,COALESCE(consultation_id,0),COALESCE(appointment_id,0),customer_id,plan_no,title,COALESCE(summary,''),owner_user_id,status,version,created_at,updated_at FROM treatment_plans WHERE project_id=? AND treatment_plan_id=? FOR UPDATE`, actor.ProjectID, planID).Scan(&before.ID, &before.ProjectID, &before.ConsultationID, &before.AppointmentID, &before.CustomerID, &before.PlanNo, &before.Title, &before.Summary, &before.OwnerUserID, &before.Status, &before.Version, &before.CreatedAt, &before.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ConsultationPlan{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.ConsultationPlan{}, err
	}
	if before.Version != version {
		return aesthetic.ConsultationPlan{}, aesthetic.ErrVersionConflict
	}
	next = normalizeStatus(next, "")
	if err := aesthetic.ValidateTransition("plan", before.Status, next); err != nil {
		return aesthetic.ConsultationPlan{}, err
	}
	now := s.now()
	var approved any
	if next == "APPROVED" {
		approved = now
	}
	err = rowsAffectedOne(tx.ExecContext(ctx, `UPDATE treatment_plans SET status=?,approved_at=COALESCE(?,approved_at),version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND treatment_plan_id=? AND version=?`, next, approved, actor.UserID, now, actor.ProjectID, planID, version))
	if err != nil {
		return aesthetic.ConsultationPlan{}, err
	}
	after := before
	after.Status, after.Version, after.UpdatedAt = next, version+1, now
	if err := s.writeChange(ctx, tx, actor, "consultation_plan", planID, "status_changed", before, after); err != nil {
		return aesthetic.ConsultationPlan{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.ConsultationPlan{}, err
	}
	return after, nil
}

func nullableID(value int64) any {
	if value <= 0 {
		return nil
	}
	return value
}
