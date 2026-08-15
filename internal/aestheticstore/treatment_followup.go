package aestheticstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
)

func (s *Store) CreateTreatment(ctx context.Context, actor aesthetic.Actor, input aesthetic.TreatmentInput) (aesthetic.TreatmentRecord, error) {
	if err := validateActor(actor); err != nil || input.CustomerID <= 0 || input.OrderID <= 0 || input.OrderItemID <= 0 || input.TreatmentPlanItemID <= 0 || input.CatalogItemID <= 0 || input.AppointmentID <= 0 || strings.TrimSpace(input.TreatmentNo) == "" || strings.TrimSpace(input.ProcedureName) == "" || input.PerformedBy != actor.UserID || input.PerformedAt.IsZero() || strings.TrimSpace(input.ClinicalNotes) == "" {
		return aesthetic.TreatmentRecord{}, aesthetic.ErrInvalidInput
	}
	if input.TreatmentEndedAt != nil && input.TreatmentEndedAt.Before(input.PerformedAt) {
		return aesthetic.TreatmentRecord{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	defer tx.Rollback()

	var facts aesthetic.TreatmentExecutionContext
	var appointmentDepartmentID int64
	err = tx.QueryRowContext(ctx, `
		SELECT tp.status,o.status,o.total,o.paid,oi.quantity,oi.fulfilled_quantity,
		       a.status,a.scheduled_start,a.scheduled_end,a.department_id
		FROM treatment_plan_items tpi
		JOIN treatment_plans tp
		  ON tp.project_id=tpi.project_id AND tp.treatment_plan_id=tpi.treatment_plan_id
		JOIN orders o
		  ON o.project_id=tp.project_id AND o.treatment_plan_id=tp.treatment_plan_id
		JOIN order_items oi
		  ON oi.project_id=o.project_id AND oi.order_id=o.order_id
		 AND oi.treatment_plan_item_id=tpi.treatment_plan_item_id
		 AND ((oi.catalog_item_id=tpi.catalog_item_id AND oi.package_id IS NULL)
		      OR (oi.package_id=tpi.package_id AND oi.catalog_item_id IS NULL))
		JOIN appointments a
		  ON a.project_id=tp.project_id AND a.appointment_id=tp.appointment_id
		WHERE tpi.project_id=? AND tpi.treatment_plan_item_id=? AND tpi.catalog_item_id=?
		  AND o.order_id=? AND oi.order_item_id=? AND a.appointment_id=?
		  AND tp.customer_id=? AND o.customer_id=? AND a.customer_id=?
		FOR UPDATE`, actor.ProjectID, input.TreatmentPlanItemID, input.CatalogItemID,
		input.OrderID, input.OrderItemID, input.AppointmentID,
		input.CustomerID, input.CustomerID, input.CustomerID).Scan(
		&facts.PlanStatus, &facts.OrderStatus, &facts.OrderTotal, &facts.OrderPaid,
		&facts.OrderItemQuantity, &facts.OrderItemFulfilled, &facts.AppointmentStatus,
		&facts.AppointmentStart, &facts.AppointmentEnd, &appointmentDepartmentID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.TreatmentRecord{}, aesthetic.ErrInvalidInput
	}
	if err != nil {
		return aesthetic.TreatmentRecord{}, err
	}

	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	localStart := facts.AppointmentStart.In(location)
	localEnd := facts.AppointmentEnd.In(location)
	err = tx.QueryRowContext(ctx, `
		SELECT r.resource_id,r.external_user_id,ws.employee_schedule_id
		FROM appointment_resources ar
		JOIN resources r
		  ON r.project_id=ar.project_id AND r.resource_id=ar.resource_id
		 AND r.resource_type='STAFF' AND r.status='ACTIVE' AND r.deleted_at IS NULL
		JOIN resource_work_schedules ws
		  ON ws.project_id=r.project_id AND ws.resource_id=r.resource_id
		 AND ws.aesthetic_store_id=r.aesthetic_store_id AND ws.status='AVAILABLE'
		JOIN employee_schedules es
		  ON es.project_id=ws.project_id AND es.employee_schedule_id=ws.employee_schedule_id
		 AND es.aesthetic_store_id=ws.aesthetic_store_id
		 AND es.shift_definition_id=ws.shift_definition_id
		JOIN shift_definitions sd
		  ON sd.project_id=ws.project_id AND sd.shift_definition_id=ws.shift_definition_id
		 AND sd.aesthetic_store_id=ws.aesthetic_store_id AND sd.status='ACTIVE'
		JOIN aesthetic_stores ast
		  ON ast.project_id=ws.project_id AND ast.aesthetic_store_id=ws.aesthetic_store_id
		 AND ast.status='ACTIVE' AND ast.deleted_at IS NULL
		WHERE ar.project_id=? AND ar.appointment_id=? AND ar.reservation_status='BOOKED'
		  AND r.external_user_id=? AND r.department_id=? AND r.aesthetic_store_id IS NOT NULL
		  AND ws.shift_definition_id IS NOT NULL AND ws.employee_schedule_id IS NOT NULL
		  AND ws.schedule_date=? AND ws.start_time<=? AND ws.end_time>=?
		  AND es.external_employee_user_id=r.external_user_id
		  AND es.external_department_id=r.department_id AND es.status='SCHEDULED'
		  AND es.scheduled_start<=? AND es.scheduled_end>=?
		ORDER BY r.resource_id
		LIMIT 1 FOR UPDATE`, actor.ProjectID, input.AppointmentID, input.PerformedBy,
		appointmentDepartmentID, localStart.Format(time.DateOnly), localStart.Format(time.TimeOnly),
		localEnd.Format(time.TimeOnly), facts.AppointmentStart.UTC(), facts.AppointmentEnd.UTC()).Scan(
		&facts.PractitionerResourceID, &facts.PractitionerUserID, &facts.EmployeeScheduleID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.TreatmentRecord{}, aesthetic.ErrInvalidInput
	}
	if err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if err := aesthetic.ValidateTreatmentExecution(actor, input, facts); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}

	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO treatment_records(project_id,record_no,customer_id,appointment_id,order_item_id,treatment_plan_item_id,catalog_item_id,procedure_name,practitioner_user_id,treatment_started_at,treatment_ended_at,treatment_site,procedure_notes,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,'DRAFT',1,?,?,?,?)`, actor.ProjectID, input.TreatmentNo, input.CustomerID, input.AppointmentID, input.OrderItemID, input.TreatmentPlanItemID, input.CatalogItemID, input.ProcedureName, input.PerformedBy, input.PerformedAt.UTC(), input.TreatmentEndedAt, input.TreatmentSite, input.ClinicalNotes, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.TreatmentRecord{}, aesthetic.ErrConflict
		}
		return aesthetic.TreatmentRecord{}, err
	}
	id, _ := result.LastInsertId()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE order_items
		SET fulfilled_quantity=fulfilled_quantity+1.00,version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND order_item_id=? AND order_id=? AND treatment_plan_item_id=?
		  AND fulfilled_quantity+1.00<=quantity`, actor.UserID, now, actor.ProjectID,
		input.OrderItemID, input.OrderID, input.TreatmentPlanItemID)); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	value := aesthetic.TreatmentRecord{ID: id, ProjectID: actor.ProjectID, CustomerID: input.CustomerID, OrderID: input.OrderID, AppointmentID: input.AppointmentID, OrderItemID: input.OrderItemID, TreatmentPlanItemID: input.TreatmentPlanItemID, CatalogItemID: input.CatalogItemID, TreatmentNo: input.TreatmentNo, ProcedureName: input.ProcedureName, PerformedBy: input.PerformedBy, PerformedAt: input.PerformedAt.UTC(), TreatmentEndedAt: input.TreatmentEndedAt, TreatmentSite: input.TreatmentSite, ClinicalNotes: input.ClinicalNotes, Status: "DRAFT", Version: 1, CreatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "treatment", id, "created", nil, value); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if err := s.writeChange(ctx, tx, actor, "order_item", input.OrderItemID, "treatment_fulfilled",
		map[string]any{"fulfilledQuantity": facts.OrderItemFulfilled},
		map[string]any{"fulfilledQuantity": addOneMoney(facts.OrderItemFulfilled), "treatmentRecordId": id}); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	return value, nil
}

func addOneMoney(value aesthetic.Money) aesthetic.Money {
	minor, err := aesthetic.ParseMoney(value)
	if err != nil {
		return value
	}
	return aesthetic.FormatMoney(minor + 100)
}

func lockedTreatment(ctx context.Context, tx *sql.Tx, projectID, treatmentID int64) (aesthetic.TreatmentRecord, error) {
	var value aesthetic.TreatmentRecord
	var treatmentEndedAt, signedAt sql.NullTime
	err := tx.QueryRowContext(ctx, `
		SELECT tr.treatment_record_id,tr.project_id,tr.customer_id,COALESCE(oi.order_id,0),
		       COALESCE(tr.appointment_id,0),COALESCE(tr.order_item_id,0),COALESCE(tr.treatment_plan_item_id,0),
		       tr.catalog_item_id,tr.record_no,tr.procedure_name,tr.practitioner_user_id,tr.treatment_started_at,
		       tr.treatment_ended_at,tr.treatment_site,COALESCE(tr.procedure_notes,''),tr.status,tr.version,tr.signed_at,tr.created_at
		FROM treatment_records tr
		LEFT JOIN order_items oi ON oi.project_id=tr.project_id AND oi.order_item_id=tr.order_item_id
		WHERE tr.project_id=? AND tr.treatment_record_id=? FOR UPDATE`, projectID, treatmentID).Scan(
		&value.ID, &value.ProjectID, &value.CustomerID, &value.OrderID, &value.AppointmentID, &value.OrderItemID,
		&value.TreatmentPlanItemID, &value.CatalogItemID, &value.TreatmentNo, &value.ProcedureName, &value.PerformedBy,
		&value.PerformedAt, &treatmentEndedAt, &value.TreatmentSite, &value.ClinicalNotes, &value.Status, &value.Version,
		&signedAt, &value.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.TreatmentRecord{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if treatmentEndedAt.Valid {
		value.TreatmentEndedAt = &treatmentEndedAt.Time
	}
	if signedAt.Valid {
		value.SignedAt = &signedAt.Time
	}
	return value, nil
}

func (s *Store) SignTreatment(ctx context.Context, actor aesthetic.Actor, treatmentID, version int64, evidence aesthetic.SignatureEvidence) (aesthetic.TreatmentRecord, error) {
	if err := validateActor(actor); err != nil || treatmentID <= 0 || version <= 0 || evidence.SignerUserID != actor.UserID {
		return aesthetic.TreatmentRecord{}, aesthetic.ErrSignatureEvidence
	}
	if err := aesthetic.ValidateSignatureEvidence(evidence); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	defer tx.Rollback()
	before, err := lockedTreatment(ctx, tx, actor.ProjectID, treatmentID)
	if err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if before.Version != version {
		return aesthetic.TreatmentRecord{}, aesthetic.ErrVersionConflict
	}
	if err := aesthetic.ValidateTransition("treatment", before.Status, "SIGNED"); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	now := s.now()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO treatment_signatures(project_id,treatment_record_id,signer_role,signer_user_id,signer_name,signature_method,signature_digest,signed_content_hash,signer_ip,user_agent,status,signed_at,version,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,'VALID',?,1,?,?)`, actor.ProjectID, treatmentID, evidence.SignerRole, evidence.SignerUserID, evidence.SignerName, evidence.Method, strings.ToLower(evidence.SignatureDigest), strings.ToLower(evidence.SignedContentHash), evidence.IPAddress, evidence.UserAgent, evidence.SignedAt.UTC(), now, now); err != nil {
		if isDuplicate(err) {
			return aesthetic.TreatmentRecord{}, aesthetic.ErrConflict
		}
		return aesthetic.TreatmentRecord{}, err
	}
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE treatment_records SET status='SIGNED',signed_at=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND treatment_record_id=? AND version=?`, evidence.SignedAt.UTC(), actor.UserID, now, actor.ProjectID, treatmentID, version)); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	followUpDue := now.AddDate(0, 0, 7)
	followUpResult, err := tx.ExecContext(ctx, `
		INSERT INTO follow_ups(project_id,customer_id,treatment_record_id,follow_up_type,channel,due_at,assignee_user_id,status,outcome,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,'POST_TREATMENT','PHONE',?,?,'PENDING','',1,?,?,?,?)`, actor.ProjectID, before.CustomerID, treatmentID, followUpDue, before.PerformedBy, actor.UserID, actor.UserID, now, now)
	if err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	followUpID, _ := followUpResult.LastInsertId()
	followUp := aesthetic.FollowUp{ID: followUpID, ProjectID: actor.ProjectID, CustomerID: before.CustomerID, TreatmentRecordID: treatmentID, ScheduledAt: followUpDue, Channel: "PHONE", AssigneeUserID: before.PerformedBy, Status: "PENDING", Version: 1}
	after := before
	after.Status, after.Version, after.SignedAt = "SIGNED", version+1, &evidence.SignedAt
	if err := s.writeChange(ctx, tx, actor, "treatment", treatmentID, "signed", before, map[string]any{"record": after, "evidence": evidence}); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if err := s.writeChange(ctx, tx, actor, "follow_up", followUpID, "auto_created", nil, followUp); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	return after, nil
}

func (s *Store) CorrectTreatment(ctx context.Context, actor aesthetic.Actor, treatmentID int64, input aesthetic.TreatmentCorrectionInput) (aesthetic.TreatmentRecord, error) {
	if err := validateActor(actor); err != nil || treatmentID <= 0 || input.Version <= 0 || strings.TrimSpace(input.Reason) == "" || strings.TrimSpace(input.CorrectedNotes) == "" {
		return aesthetic.TreatmentRecord{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	defer tx.Rollback()
	before, err := lockedTreatment(ctx, tx, actor.ProjectID, treatmentID)
	if err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if before.Version != input.Version {
		return aesthetic.TreatmentRecord{}, aesthetic.ErrVersionConflict
	}
	if err := aesthetic.ValidateTransition("treatment", before.Status, "AMENDED"); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	now := s.now()
	after := before
	after.ClinicalNotes, after.Status, after.Version = input.CorrectedNotes, "AMENDED", input.Version+1
	beforeJSON, _ := json.Marshal(before)
	afterJSON, _ := json.Marshal(after)
	correctionNo := "COR-" + newEventID()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO treatment_corrections(project_id,treatment_record_id,correction_no,reason,before_json,after_json,requested_by,approved_by,status,requested_at,approved_at,version,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,'APPROVED',?,?,1,?,?)`, actor.ProjectID, treatmentID, correctionNo, input.Reason, beforeJSON, afterJSON, actor.UserID, actor.UserID, now, now, now, now); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE treatment_records SET procedure_notes=?,status='AMENDED',version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND treatment_record_id=? AND version=?`, input.CorrectedNotes, actor.UserID, now, actor.ProjectID, treatmentID, input.Version)); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if err := s.writeChange(ctx, tx, actor, "treatment", treatmentID, "amended", before, map[string]any{"record": after, "reason": input.Reason}); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.TreatmentRecord{}, err
	}
	return after, nil
}

func (s *Store) AttachTreatmentFile(ctx context.Context, actor aesthetic.Actor, treatmentID int64, input aesthetic.TreatmentAttachmentInput) (aesthetic.TreatmentAttachment, error) {
	if err := validateActor(actor); err != nil || treatmentID <= 0 || input.FileID <= 0 || input.Version <= 0 {
		return aesthetic.TreatmentAttachment{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.TreatmentAttachment{}, err
	}
	defer tx.Rollback()
	record, err := lockedTreatment(ctx, tx, actor.ProjectID, treatmentID)
	if err != nil {
		return aesthetic.TreatmentAttachment{}, err
	}
	if record.Version != input.Version {
		return aesthetic.TreatmentAttachment{}, aesthetic.ErrVersionConflict
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO treatment_attachments(project_id,treatment_record_id,file_id,file_sha256,purpose,business_type,business_id,version,created_by,created_at)
		VALUES(?,?,?,?,?,'TREATMENT',?,1,?,?)`, actor.ProjectID, treatmentID, input.FileID, input.SHA256, input.Purpose, treatmentID, actor.UserID, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.TreatmentAttachment{}, aesthetic.ErrConflict
		}
		return aesthetic.TreatmentAttachment{}, err
	}
	id, _ := result.LastInsertId()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE treatment_records SET version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND treatment_record_id=? AND version=?`, actor.UserID, now, actor.ProjectID, treatmentID, input.Version)); err != nil {
		return aesthetic.TreatmentAttachment{}, err
	}
	value := aesthetic.TreatmentAttachment{ID: id, ProjectID: actor.ProjectID, TreatmentRecordID: treatmentID, FileID: input.FileID, SHA256: input.SHA256, Purpose: input.Purpose, Version: 1, TreatmentVersion: input.Version + 1, CreatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "treatment_attachment", id, "created", nil, value); err != nil {
		return aesthetic.TreatmentAttachment{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.TreatmentAttachment{}, err
	}
	return value, nil
}

func (s *Store) CreateFollowUp(ctx context.Context, actor aesthetic.Actor, input aesthetic.FollowUpInput) (aesthetic.FollowUp, error) {
	if err := validateActor(actor); err != nil || input.CustomerID <= 0 || input.ScheduledAt.IsZero() || strings.TrimSpace(input.Channel) == "" || input.AssigneeUserID <= 0 {
		return aesthetic.FollowUp{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.FollowUp{}, err
	}
	defer tx.Rollback()
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO follow_ups(project_id,customer_id,treatment_record_id,follow_up_type,channel,due_at,assignee_user_id,status,outcome,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,'POST_TREATMENT',?, ?,?,'PENDING','',1,?,?,?,?)`, actor.ProjectID, input.CustomerID, nullableID(input.TreatmentRecordID), input.Channel, input.ScheduledAt.UTC(), input.AssigneeUserID, actor.UserID, actor.UserID, now, now)
	if err != nil {
		return aesthetic.FollowUp{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.FollowUp{ID: id, ProjectID: actor.ProjectID, CustomerID: input.CustomerID, TreatmentRecordID: input.TreatmentRecordID, ScheduledAt: input.ScheduledAt.UTC(), Channel: input.Channel, AssigneeUserID: input.AssigneeUserID, Status: "PENDING", Notes: input.Notes, Version: 1}
	if err := s.writeChange(ctx, tx, actor, "follow_up", id, "created", nil, value); err != nil {
		return aesthetic.FollowUp{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.FollowUp{}, err
	}
	return value, nil
}

func (s *Store) TransitionFollowUp(ctx context.Context, actor aesthetic.Actor, followUpID, version int64, next, outcome string) (aesthetic.FollowUp, error) {
	if err := validateActor(actor); err != nil || followUpID <= 0 || version <= 0 {
		return aesthetic.FollowUp{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.FollowUp{}, err
	}
	defer tx.Rollback()
	var before aesthetic.FollowUp
	var completedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT follow_up_id,project_id,customer_id,COALESCE(treatment_record_id,0),due_at,channel,assignee_user_id,status,outcome,completed_at,version FROM follow_ups WHERE project_id=? AND follow_up_id=? FOR UPDATE`, actor.ProjectID, followUpID).Scan(&before.ID, &before.ProjectID, &before.CustomerID, &before.TreatmentRecordID, &before.ScheduledAt, &before.Channel, &before.AssigneeUserID, &before.Status, &before.Outcome, &completedAt, &before.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.FollowUp{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.FollowUp{}, err
	}
	if before.Version != version {
		return aesthetic.FollowUp{}, aesthetic.ErrVersionConflict
	}
	next = normalizeStatus(next, "")
	if err := aesthetic.ValidateTransition("follow_up", before.Status, next); err != nil {
		return aesthetic.FollowUp{}, err
	}
	if next == "COMPLETED" && strings.TrimSpace(outcome) == "" {
		return aesthetic.FollowUp{}, aesthetic.ErrInvalidInput
	}
	now := s.now()
	var completed any
	if next == "COMPLETED" {
		completed = now
	}
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE follow_ups SET status=?,outcome=?,completed_at=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND follow_up_id=? AND version=?`, next, outcome, completed, actor.UserID, now, actor.ProjectID, followUpID, version)); err != nil {
		return aesthetic.FollowUp{}, err
	}
	after := before
	after.Status, after.Outcome, after.Version = next, outcome, version+1
	if next == "COMPLETED" {
		after.CompletedAt = &now
	}
	if err := s.writeChange(ctx, tx, actor, "follow_up", followUpID, "status_changed", before, after); err != nil {
		return aesthetic.FollowUp{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.FollowUp{}, err
	}
	return after, nil
}
