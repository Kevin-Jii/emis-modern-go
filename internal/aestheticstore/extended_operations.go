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

func (s *Store) CreateConsultation(ctx context.Context, actor aesthetic.Actor, input aesthetic.ConsultationInput) (aesthetic.Consultation, error) {
	if err := validateActor(actor); err != nil || strings.TrimSpace(input.ConsultationNo) == "" || input.CustomerID <= 0 || input.AppointmentID <= 0 || input.ConsultantUserID <= 0 || strings.TrimSpace(input.NeedsSummary) == "" {
		return aesthetic.Consultation{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Consultation{}, err
	}
	defer tx.Rollback()
	var appointmentCustomerID, appointmentConsultantUserID int64
	var appointmentStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT customer_id,consultant_user_id,status
		FROM appointments
		WHERE project_id=? AND appointment_id=?
		FOR UPDATE`, actor.ProjectID, input.AppointmentID).Scan(
		&appointmentCustomerID, &appointmentConsultantUserID, &appointmentStatus,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.Consultation{}, aesthetic.ErrInvalidInput
	}
	if err != nil {
		return aesthetic.Consultation{}, err
	}
	if appointmentCustomerID != input.CustomerID || appointmentConsultantUserID != input.ConsultantUserID ||
		(appointmentStatus != "ARRIVED" && appointmentStatus != "IN_SERVICE") {
		return aesthetic.Consultation{}, aesthetic.ErrInvalidInput
	}
	var existingConsultationID int64
	err = tx.QueryRowContext(ctx, `
		SELECT consultation_id
		FROM consultations
		WHERE project_id=? AND appointment_id=?
		LIMIT 1`, actor.ProjectID, input.AppointmentID).Scan(&existingConsultationID)
	if err == nil {
		return aesthetic.Consultation{}, aesthetic.ErrConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return aesthetic.Consultation{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `INSERT INTO consultations(project_id,consultation_no,customer_id,appointment_id,consultant_user_id,needs_summary,contraindications,recommendation,status,version,created_by,updated_by,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,'DRAFT',1,?,?,?,?)`, actor.ProjectID, input.ConsultationNo, input.CustomerID, input.AppointmentID, input.ConsultantUserID, input.NeedsSummary, input.Contraindications, input.Recommendation, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.Consultation{}, aesthetic.ErrConflict
		}
		return aesthetic.Consultation{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.Consultation{ID: id, ProjectID: actor.ProjectID, ConsultationNo: input.ConsultationNo, CustomerID: input.CustomerID, AppointmentID: input.AppointmentID, ConsultantUserID: input.ConsultantUserID, NeedsSummary: input.NeedsSummary, Contraindications: input.Contraindications, Recommendation: input.Recommendation, Status: "DRAFT", Version: 1, CreatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "consultation", id, "created", nil, value); err != nil {
		return aesthetic.Consultation{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Consultation{}, err
	}
	return value, nil
}

func (s *Store) CreateWorkSchedule(ctx context.Context, actor aesthetic.Actor, input aesthetic.WorkScheduleInput) (aesthetic.WorkSchedule, error) {
	if err := validateActor(actor); err != nil || input.ResourceID <= 0 || input.AestheticStoreID <= 0 || input.Capacity <= 0 {
		return aesthetic.WorkSchedule{}, aesthetic.ErrInvalidInput
	}
	if _, err := time.Parse(time.DateOnly, input.ScheduleDate); err != nil {
		return aesthetic.WorkSchedule{}, aesthetic.ErrInvalidInput
	}
	start, err := time.Parse("15:04", input.StartTime)
	if err != nil {
		return aesthetic.WorkSchedule{}, aesthetic.ErrInvalidInput
	}
	end, err := time.Parse("15:04", input.EndTime)
	if err != nil || !end.After(start) {
		return aesthetic.WorkSchedule{}, aesthetic.ErrInvalidInput
	}
	association := aesthetic.ResourceScheduleAssociation{
		AestheticStoreID:   input.AestheticStoreID,
		ShiftDefinitionID:  input.ShiftDefinitionID,
		EmployeeScheduleID: input.EmployeeScheduleID,
	}
	if err := aesthetic.ValidateResourceScheduleAssociation(association); err != nil {
		return aesthetic.WorkSchedule{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.WorkSchedule{}, err
	}
	defer tx.Rollback()
	var resourceType string
	var externalUserID, departmentID, resourceStoreID int64
	err = tx.QueryRowContext(ctx, `
		SELECT resource_type,external_user_id,department_id,COALESCE(aesthetic_store_id,0)
		FROM resources
		WHERE project_id=? AND resource_id=? AND status='ACTIVE' AND deleted_at IS NULL
		FOR UPDATE`, actor.ProjectID, input.ResourceID).Scan(&resourceType, &externalUserID, &departmentID, &resourceStoreID)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.WorkSchedule{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.WorkSchedule{}, err
	}
	if resourceStoreID <= 0 || input.AestheticStoreID != resourceStoreID {
		return aesthetic.WorkSchedule{}, aesthetic.ErrInvalidInput
	}
	if err := ensureActiveStore(ctx, tx, actor.ProjectID, input.AestheticStoreID); err != nil {
		return aesthetic.WorkSchedule{}, err
	}
	if normalizeStatus(resourceType, "") == "STAFF" {
		if externalUserID <= 0 || departmentID <= 0 || input.ShiftDefinitionID <= 0 || input.EmployeeScheduleID <= 0 {
			return aesthetic.WorkSchedule{}, aesthetic.ErrInvalidInput
		}
		var employeeScheduleID int64
		err = tx.QueryRowContext(ctx, `
			SELECT es.employee_schedule_id
			FROM employee_schedules es
			JOIN shift_definitions sd
			  ON sd.project_id=es.project_id AND sd.shift_definition_id=es.shift_definition_id
			 AND sd.aesthetic_store_id=es.aesthetic_store_id AND sd.status='ACTIVE'
			JOIN aesthetic_stores ast
			  ON ast.project_id=es.project_id AND ast.aesthetic_store_id=es.aesthetic_store_id
			 AND ast.status='ACTIVE' AND ast.deleted_at IS NULL
			WHERE es.project_id=? AND es.employee_schedule_id=? AND es.aesthetic_store_id=?
			  AND es.shift_definition_id=? AND es.external_employee_user_id=?
			  AND es.external_department_id=? AND es.schedule_date=? AND es.status='SCHEDULED'
			  AND TIME(es.scheduled_start)<=? AND TIME(es.scheduled_end)>=?
			FOR UPDATE`, actor.ProjectID, input.EmployeeScheduleID, input.AestheticStoreID, input.ShiftDefinitionID, externalUserID, departmentID, input.ScheduleDate, input.StartTime, input.EndTime).Scan(&employeeScheduleID)
		if errors.Is(err, sql.ErrNoRows) {
			return aesthetic.WorkSchedule{}, aesthetic.ErrInvalidInput
		}
		if err != nil {
			return aesthetic.WorkSchedule{}, err
		}
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO resource_work_schedules(project_id,resource_id,aesthetic_store_id,shift_definition_id,employee_schedule_id,schedule_date,start_time,end_time,capacity,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,'AVAILABLE',1,?,?,?,?)`, actor.ProjectID, input.ResourceID, input.AestheticStoreID, nullableID(input.ShiftDefinitionID), nullableID(input.EmployeeScheduleID), input.ScheduleDate, input.StartTime, input.EndTime, input.Capacity, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.WorkSchedule{}, aesthetic.ErrConflict
		}
		return aesthetic.WorkSchedule{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.WorkSchedule{ID: id, ProjectID: actor.ProjectID, ResourceID: input.ResourceID, AestheticStoreID: input.AestheticStoreID, ShiftDefinitionID: input.ShiftDefinitionID, EmployeeScheduleID: input.EmployeeScheduleID, ScheduleDate: input.ScheduleDate, StartTime: input.StartTime, EndTime: input.EndTime, Capacity: input.Capacity, Status: "AVAILABLE", Version: 1}
	if err := s.writeChange(ctx, tx, actor, "work_schedule", id, "created", nil, value); err != nil {
		return aesthetic.WorkSchedule{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.WorkSchedule{}, err
	}
	return value, nil
}

func (s *Store) CreateConsentTemplate(ctx context.Context, actor aesthetic.Actor, input aesthetic.ConsentTemplateInput) (aesthetic.ConsentTemplate, error) {
	if err := validateActor(actor); err != nil || strings.TrimSpace(input.TemplateCode) == "" || strings.TrimSpace(input.TemplateName) == "" || input.TemplateRevision <= 0 {
		return aesthetic.ConsentTemplate{}, aesthetic.ErrInvalidInput
	}
	isDynamic := strings.TrimSpace(input.DynamicFormID) != ""
	if (!isDynamic && input.FileID <= 0) || (isDynamic && (input.DynamicFormVersion <= 0 || len(input.DefinitionSnapshot) == 0 || input.DefinitionSHA256 == "")) {
		return aesthetic.ConsentTemplate{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.ConsentTemplate{}, err
	}
	defer tx.Rollback()
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO consent_templates(
			project_id,template_code,template_name,template_revision,file_id,file_sha256,
			dynamic_form_id,dynamic_form_version,definition_snapshot,definition_sha256,
			status,version,created_by,updated_by,created_at,updated_at
		) VALUES(?,?,?,?,?,?,?,?,?,?,'ACTIVE',1,?,?,?,?)`,
		actor.ProjectID, strings.TrimSpace(input.TemplateCode), strings.TrimSpace(input.TemplateName), input.TemplateRevision,
		nullableID(input.FileID), nullableConsentText(input.FileSHA256), nullableConsentText(input.DynamicFormID),
		nullableConsentInt(input.DynamicFormVersion), nullableConsentJSON(input.DefinitionSnapshot), nullableConsentText(input.DefinitionSHA256),
		actor.UserID, actor.UserID, now, now,
	)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.ConsentTemplate{}, aesthetic.ErrConflict
		}
		return aesthetic.ConsentTemplate{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.ConsentTemplate{
		ID: id, ProjectID: actor.ProjectID,
		TemplateCode: strings.TrimSpace(input.TemplateCode), TemplateName: strings.TrimSpace(input.TemplateName), TemplateRevision: input.TemplateRevision,
		FileID: input.FileID, FileSHA256: input.FileSHA256,
		DynamicFormID: input.DynamicFormID, DynamicFormVersion: input.DynamicFormVersion,
		DefinitionSnapshot: input.DefinitionSnapshot, DefinitionSHA256: input.DefinitionSHA256,
		Status: "ACTIVE", Version: 1,
	}
	if err := s.writeChange(ctx, tx, actor, "consent_template", id, "created", nil, value); err != nil {
		return aesthetic.ConsentTemplate{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.ConsentTemplate{}, err
	}
	return value, nil
}

func (s *Store) SignConsent(ctx context.Context, actor aesthetic.Actor, input aesthetic.ConsentSignatureInput) (aesthetic.ConsentSignature, error) {
	if err := validateActor(actor); err != nil || input.ConsentTemplateID <= 0 || input.CustomerID <= 0 || input.TemplateVersion <= 0 {
		return aesthetic.ConsentSignature{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.ConsentSignature{}, err
	}
	defer tx.Rollback()
	var templateVersion int64
	var templateFileHash, definitionHash, dynamicFormID sql.NullString
	var dynamicFormVersion sql.NullInt64
	var definitionSnapshot []byte
	err = tx.QueryRowContext(ctx, `
		SELECT version,file_sha256,dynamic_form_id,dynamic_form_version,definition_snapshot,definition_sha256
		FROM consent_templates
		WHERE project_id=? AND consent_template_id=? AND status='ACTIVE'
		FOR UPDATE`, actor.ProjectID, input.ConsentTemplateID).Scan(
		&templateVersion, &templateFileHash, &dynamicFormID, &dynamicFormVersion, &definitionSnapshot, &definitionHash,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ConsentSignature{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.ConsentSignature{}, err
	}
	if templateVersion != input.TemplateVersion {
		return aesthetic.ConsentSignature{}, aesthetic.ErrVersionConflict
	}
	if dynamicFormID.Valid {
		if len(input.FormData) == 0 || input.FormDataSHA256 == "" || !strings.EqualFold(aesthetic.ConsentContentHash(definitionHash.String, input.FormDataSHA256), input.Evidence.SignedContentHash) {
			return aesthetic.ConsentSignature{}, aesthetic.ErrSignatureEvidence
		}
	} else if input.FileID <= 0 || !strings.EqualFold(templateFileHash.String, input.Evidence.SignedContentHash) {
		return aesthetic.ConsentSignature{}, aesthetic.ErrSignatureEvidence
	}
	now := s.now()
	e := input.Evidence
	result, err := tx.ExecContext(ctx, `
		INSERT INTO consent_signatures(
			project_id,consent_template_id,customer_id,treatment_record_id,file_id,file_sha256,
			dynamic_form_id,dynamic_form_version,definition_snapshot,definition_sha256,form_data,form_data_sha256,
			signer_user_id,signer_name,signer_role,signature_method,signature_digest,signed_content_hash,
			signer_ip,user_agent,signed_at,status,version,created_at
		) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'VALID',1,?)`,
		actor.ProjectID, input.ConsentTemplateID, input.CustomerID, nullableID(input.TreatmentRecordID),
		nullableID(input.FileID), nullableConsentText(input.FileSHA256), nullableConsentText(dynamicFormID.String),
		nullableConsentInt(int(dynamicFormVersion.Int64)), nullableConsentJSON(definitionSnapshot), nullableConsentText(definitionHash.String),
		nullableConsentJSON(input.FormData), nullableConsentText(input.FormDataSHA256),
		e.SignerUserID, e.SignerName, e.SignerRole, e.Method, e.SignatureDigest, e.SignedContentHash,
		e.IPAddress, e.UserAgent, e.SignedAt.UTC(), now,
	)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.ConsentSignature{}, aesthetic.ErrConflict
		}
		return aesthetic.ConsentSignature{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.ConsentSignature{
		ID: id, ProjectID: actor.ProjectID, ConsentTemplateID: input.ConsentTemplateID,
		CustomerID: input.CustomerID, TreatmentRecordID: input.TreatmentRecordID,
		FileID: input.FileID, FileSHA256: input.FileSHA256,
		DynamicFormID: dynamicFormID.String, DynamicFormVersion: int(dynamicFormVersion.Int64),
		DefinitionSnapshot: json.RawMessage(definitionSnapshot), DefinitionSHA256: definitionHash.String,
		FormData: input.FormData, FormDataSHA256: input.FormDataSHA256,
		Evidence: e, Status: "VALID", Version: 1,
	}
	if err := s.writeChange(ctx, tx, actor, "consent_signature", id, "created", nil, value); err != nil {
		return aesthetic.ConsentSignature{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.ConsentSignature{}, err
	}
	return value, nil
}

func nullableConsentText(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.TrimSpace(value)
}

func nullableConsentInt(value int) any {
	if value <= 0 {
		return nil
	}
	return value
}

func nullableConsentJSON(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return value
}

func (s *Store) TransitionConsultation(ctx context.Context, actor aesthetic.Actor, consultationID, version int64, next string) (aesthetic.Consultation, error) {
	if err := validateActor(actor); err != nil || consultationID <= 0 || version <= 0 {
		return aesthetic.Consultation{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Consultation{}, err
	}
	defer tx.Rollback()
	var before aesthetic.Consultation
	err = tx.QueryRowContext(ctx, `SELECT consultation_id,project_id,consultation_no,customer_id,COALESCE(appointment_id,0),consultant_user_id,needs_summary,contraindications,recommendation,status,version,created_at FROM consultations WHERE project_id=? AND consultation_id=? FOR UPDATE`, actor.ProjectID, consultationID).Scan(&before.ID, &before.ProjectID, &before.ConsultationNo, &before.CustomerID, &before.AppointmentID, &before.ConsultantUserID, &before.NeedsSummary, &before.Contraindications, &before.Recommendation, &before.Status, &before.Version, &before.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.Consultation{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.Consultation{}, err
	}
	if before.Version != version {
		return aesthetic.Consultation{}, aesthetic.ErrVersionConflict
	}
	next = normalizeStatus(next, "")
	if err := aesthetic.ValidateTransition("consultation", before.Status, next); err != nil {
		return aesthetic.Consultation{}, err
	}
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE consultations SET status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND consultation_id=? AND version=?`, next, actor.UserID, now, actor.ProjectID, consultationID, version)); err != nil {
		return aesthetic.Consultation{}, err
	}
	after := before
	after.Status = next
	after.Version = version + 1
	if err := s.writeChange(ctx, tx, actor, "consultation", consultationID, "status_changed", before, after); err != nil {
		return aesthetic.Consultation{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Consultation{}, err
	}
	return after, nil
}
