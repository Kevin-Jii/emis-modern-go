package aestheticstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/aesthetic"
	"errors"
	"strings"
)

func (s *Store) CreateCustomerServiceRelation(ctx context.Context, actor aesthetic.Actor, input aesthetic.CustomerServiceRelationInput) (aesthetic.CustomerServiceRelation, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	if err := aesthetic.ValidateCustomerServiceRelation(input); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	input.Status = normalizeStatus(input.Status, aesthetic.ServiceStatusActive)
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	defer tx.Rollback()
	if err := ensureServiceRelationReferences(ctx, tx, actor.ProjectID, input, true); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO customer_service_relations(project_id,customer_id,customer_ownership_id,ownership_store_id,service_store_id,business_type,business_id,external_served_by_user_id,served_at,ended_at,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.CustomerID, nullableID(input.CustomerOwnershipID), nullableID(input.OwnershipStoreID), input.ServiceStoreID, normalizeStatus(input.BusinessType, "VISIT"), strings.TrimSpace(input.BusinessID), input.ExternalServedByUserID, input.ServedAt.UTC(), nullableTime(input.EndedAt), input.Status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.CustomerServiceRelation{}, aesthetic.ErrConflict
		}
		return aesthetic.CustomerServiceRelation{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.CustomerServiceRelation{ID: id, ProjectID: actor.ProjectID, CustomerID: input.CustomerID, CustomerOwnershipID: input.CustomerOwnershipID, OwnershipStoreID: input.OwnershipStoreID, ServiceStoreID: input.ServiceStoreID, BusinessType: normalizeStatus(input.BusinessType, "VISIT"), BusinessID: strings.TrimSpace(input.BusinessID), ExternalServedByUserID: input.ExternalServedByUserID, ServedAt: input.ServedAt.UTC(), EndedAt: utcTimePointer(input.EndedAt), Status: input.Status, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "customer_service_relation", id, "created", nil, value); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	return value, nil
}

func (s *Store) UpdateCustomerServiceRelation(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.CustomerServiceRelationInput) (aesthetic.CustomerServiceRelation, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.CustomerServiceRelation{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateCustomerServiceRelation(input); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	defer tx.Rollback()
	before, err := lockedCustomerServiceRelation(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	if before.Version != version {
		return aesthetic.CustomerServiceRelation{}, aesthetic.ErrVersionConflict
	}
	if input.CustomerID != before.CustomerID || input.CustomerOwnershipID != before.CustomerOwnershipID || input.OwnershipStoreID != before.OwnershipStoreID || input.ServiceStoreID != before.ServiceStoreID {
		return aesthetic.CustomerServiceRelation{}, aesthetic.ErrInvalidInput
	}
	input.Status = normalizeStatus(input.Status, before.Status)
	if err := aesthetic.ValidateCustomerServiceRelation(input); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	if err := ensureServiceRelationReferences(ctx, tx, actor.ProjectID, input, false); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE customer_service_relations SET customer_id=?,customer_ownership_id=?,ownership_store_id=?,service_store_id=?,business_type=?,business_id=?,external_served_by_user_id=?,served_at=?,ended_at=?,status=?,version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND customer_service_relation_id=? AND version=?`, input.CustomerID, nullableID(input.CustomerOwnershipID), nullableID(input.OwnershipStoreID), input.ServiceStoreID, normalizeStatus(input.BusinessType, "VISIT"), strings.TrimSpace(input.BusinessID), input.ExternalServedByUserID, input.ServedAt.UTC(), nullableTime(input.EndedAt), input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	after := aesthetic.CustomerServiceRelation{ID: id, ProjectID: actor.ProjectID, CustomerID: input.CustomerID, CustomerOwnershipID: input.CustomerOwnershipID, OwnershipStoreID: input.OwnershipStoreID, ServiceStoreID: input.ServiceStoreID, BusinessType: normalizeStatus(input.BusinessType, "VISIT"), BusinessID: strings.TrimSpace(input.BusinessID), ExternalServedByUserID: input.ExternalServedByUserID, ServedAt: input.ServedAt.UTC(), EndedAt: utcTimePointer(input.EndedAt), Status: input.Status, Version: version + 1, CreatedAt: before.CreatedAt, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "customer_service_relation", id, "updated", before, after); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	return after, nil
}

func lockedCustomerServiceRelation(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.CustomerServiceRelation, error) {
	var value aesthetic.CustomerServiceRelation
	var endedAt sql.NullTime
	err := tx.QueryRowContext(ctx, `
		SELECT customer_service_relation_id,project_id,customer_id,COALESCE(customer_ownership_id,0),COALESCE(ownership_store_id,0),service_store_id,business_type,business_id,external_served_by_user_id,served_at,ended_at,status,version,created_at,updated_at
		FROM customer_service_relations WHERE project_id=? AND customer_service_relation_id=? FOR UPDATE`, projectID, id).Scan(&value.ID, &value.ProjectID, &value.CustomerID, &value.CustomerOwnershipID, &value.OwnershipStoreID, &value.ServiceStoreID, &value.BusinessType, &value.BusinessID, &value.ExternalServedByUserID, &value.ServedAt, &endedAt, &value.Status, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.CustomerServiceRelation{}, aesthetic.ErrNotFound
	}
	if err == nil && endedAt.Valid {
		value.EndedAt = &endedAt.Time
	}
	return value, err
}

func ensureServiceRelationReferences(ctx context.Context, tx *sql.Tx, projectID int64, input aesthetic.CustomerServiceRelationInput, requireActiveOwnership bool) error {
	if err := ensureCustomerAndStore(ctx, tx, projectID, input.CustomerID, input.ServiceStoreID, requireActiveOwnership); err != nil {
		return err
	}
	if input.CustomerOwnershipID == 0 {
		return nil
	}
	query := `
		SELECT customer_ownership_id
		FROM customer_ownerships
		WHERE project_id=? AND customer_ownership_id=? AND customer_id=? AND aesthetic_store_id=?
		  AND effective_at<=? AND (effective_until IS NULL OR effective_until>?)`
	if requireActiveOwnership {
		query += " AND status='ACTIVE'"
	}
	query += " FOR UPDATE"
	var id int64
	err := tx.QueryRowContext(ctx, query, projectID, input.CustomerOwnershipID, input.CustomerID, input.OwnershipStoreID, input.ServedAt.UTC(), input.ServedAt.UTC()).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	}
	return err
}

func (s *Store) CreateVisitReception(ctx context.Context, actor aesthetic.Actor, input aesthetic.VisitReceptionInput) (aesthetic.VisitReception, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.VisitReception{}, err
	}
	if err := aesthetic.ValidateVisitReception(input); err != nil {
		return aesthetic.VisitReception{}, err
	}
	input.Status = normalizeStatus(input.Status, aesthetic.ReceptionStatusWaiting)
	if input.Status != aesthetic.ReceptionStatusWaiting {
		return aesthetic.VisitReception{}, aesthetic.ErrInvalidTransition
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.VisitReception{}, err
	}
	defer tx.Rollback()
	if err := prepareReceptionEmployees(ctx, tx, actor.ProjectID, &input); err != nil {
		return aesthetic.VisitReception{}, err
	}
	if input.CustomerServiceRelationID == 0 {
		relation, err := s.createVisitServiceRelation(ctx, tx, actor, input)
		if err != nil {
			return aesthetic.VisitReception{}, err
		}
		input.CustomerServiceRelationID = relation.ID
	} else if err := ensureReceptionReferences(ctx, tx, actor.ProjectID, input, true); err != nil {
		return aesthetic.VisitReception{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO visit_receptions(project_id,reception_no,customer_id,customer_service_relation_id,service_store_id,appointment_id,receptionist_employee_id,temporary_steward_employee_id,external_receptionist_user_id,external_department_id,arrived_at,completed_at,status,notes,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,NULL,'WAITING',?,1,?,?,?,?)`, actor.ProjectID, strings.TrimSpace(input.ReceptionNo), input.CustomerID, input.CustomerServiceRelationID, input.ServiceStoreID, nullableID(input.AppointmentID), nullableID(input.ReceptionistEmployeeID), nullableID(input.TemporaryStewardEmployeeID), input.ExternalReceptionistUserID, input.ExternalDepartmentID, input.ArrivedAt.UTC(), strings.TrimSpace(input.Notes), actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.VisitReception{}, aesthetic.ErrConflict
		}
		return aesthetic.VisitReception{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.VisitReception{ID: id, ProjectID: actor.ProjectID, ReceptionNo: strings.TrimSpace(input.ReceptionNo), CustomerID: input.CustomerID, CustomerServiceRelationID: input.CustomerServiceRelationID, ServiceStoreID: input.ServiceStoreID, AppointmentID: input.AppointmentID, ReceptionistEmployeeID: input.ReceptionistEmployeeID, TemporaryStewardEmployeeID: input.TemporaryStewardEmployeeID, ExternalReceptionistUserID: input.ExternalReceptionistUserID, ExternalDepartmentID: input.ExternalDepartmentID, ArrivedAt: input.ArrivedAt.UTC(), Status: aesthetic.ReceptionStatusWaiting, Notes: strings.TrimSpace(input.Notes), Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "visit_reception", id, "created", nil, value); err != nil {
		return aesthetic.VisitReception{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.VisitReception{}, err
	}
	return value, nil
}

func (s *Store) UpdateVisitReception(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.VisitReceptionInput) (aesthetic.VisitReception, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.VisitReception{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateVisitReception(input); err != nil {
		return aesthetic.VisitReception{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.VisitReception{}, err
	}
	defer tx.Rollback()
	before, err := lockedVisitReception(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return aesthetic.VisitReception{}, err
	}
	if before.Version != version {
		return aesthetic.VisitReception{}, aesthetic.ErrVersionConflict
	}
	if input.CustomerID != before.CustomerID || input.CustomerServiceRelationID != before.CustomerServiceRelationID || input.ServiceStoreID != before.ServiceStoreID || input.AppointmentID != before.AppointmentID {
		return aesthetic.VisitReception{}, aesthetic.ErrInvalidInput
	}
	input.Status = normalizeStatus(input.Status, before.Status)
	if err := aesthetic.ValidateVisitReception(input); err != nil {
		return aesthetic.VisitReception{}, err
	}
	if err := aesthetic.ValidateVisitReceptionTransition(before.Status, input.Status); err != nil {
		return aesthetic.VisitReception{}, err
	}
	if err := ensureReceptionReferences(ctx, tx, actor.ProjectID, input, false); err != nil {
		return aesthetic.VisitReception{}, err
	}
	if err := prepareReceptionEmployees(ctx, tx, actor.ProjectID, &input); err != nil {
		return aesthetic.VisitReception{}, err
	}
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE visit_receptions SET reception_no=?,customer_id=?,customer_service_relation_id=?,service_store_id=?,appointment_id=?,receptionist_employee_id=?,temporary_steward_employee_id=?,external_receptionist_user_id=?,external_department_id=?,arrived_at=?,completed_at=?,status=?,notes=?,version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND visit_reception_id=? AND version=?`, strings.TrimSpace(input.ReceptionNo), input.CustomerID, input.CustomerServiceRelationID, input.ServiceStoreID, nullableID(input.AppointmentID), nullableID(input.ReceptionistEmployeeID), nullableID(input.TemporaryStewardEmployeeID), input.ExternalReceptionistUserID, input.ExternalDepartmentID, input.ArrivedAt.UTC(), nullableTime(input.CompletedAt), input.Status, strings.TrimSpace(input.Notes), actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		return aesthetic.VisitReception{}, err
	}
	after := aesthetic.VisitReception{ID: id, ProjectID: actor.ProjectID, ReceptionNo: strings.TrimSpace(input.ReceptionNo), CustomerID: input.CustomerID, CustomerServiceRelationID: input.CustomerServiceRelationID, ServiceStoreID: input.ServiceStoreID, AppointmentID: input.AppointmentID, ReceptionistEmployeeID: input.ReceptionistEmployeeID, TemporaryStewardEmployeeID: input.TemporaryStewardEmployeeID, ExternalReceptionistUserID: input.ExternalReceptionistUserID, ExternalDepartmentID: input.ExternalDepartmentID, ArrivedAt: input.ArrivedAt.UTC(), CompletedAt: utcTimePointer(input.CompletedAt), Status: input.Status, Notes: strings.TrimSpace(input.Notes), Version: version + 1, CreatedAt: before.CreatedAt, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "visit_reception", id, "updated", before, after); err != nil {
		return aesthetic.VisitReception{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.VisitReception{}, err
	}
	return after, nil
}

func lockedVisitReception(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.VisitReception, error) {
	var value aesthetic.VisitReception
	var completedAt sql.NullTime
	err := tx.QueryRowContext(ctx, `
		SELECT visit_reception_id,project_id,reception_no,customer_id,customer_service_relation_id,service_store_id,COALESCE(appointment_id,0),COALESCE(receptionist_employee_id,0),COALESCE(temporary_steward_employee_id,0),external_receptionist_user_id,external_department_id,arrived_at,completed_at,status,notes,version,created_at,updated_at
		FROM visit_receptions WHERE project_id=? AND visit_reception_id=? FOR UPDATE`, projectID, id).Scan(&value.ID, &value.ProjectID, &value.ReceptionNo, &value.CustomerID, &value.CustomerServiceRelationID, &value.ServiceStoreID, &value.AppointmentID, &value.ReceptionistEmployeeID, &value.TemporaryStewardEmployeeID, &value.ExternalReceptionistUserID, &value.ExternalDepartmentID, &value.ArrivedAt, &completedAt, &value.Status, &value.Notes, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.VisitReception{}, aesthetic.ErrNotFound
	}
	if err == nil && completedAt.Valid {
		value.CompletedAt = &completedAt.Time
	}
	return value, err
}

func ensureReceptionReferences(ctx context.Context, tx *sql.Tx, projectID int64, input aesthetic.VisitReceptionInput, requireActive bool) error {
	query := `
		SELECT customer_service_relation_id
		FROM customer_service_relations
		WHERE project_id=? AND customer_service_relation_id=? AND customer_id=? AND service_store_id=?`
	if requireActive {
		query += " AND status='ACTIVE'"
	}
	query += " FOR UPDATE"
	var id int64
	err := tx.QueryRowContext(ctx, query, projectID, input.CustomerServiceRelationID, input.CustomerID, input.ServiceStoreID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	}
	if err != nil || input.AppointmentID == 0 {
		return err
	}
	err = tx.QueryRowContext(ctx, `SELECT appointment_id FROM appointments WHERE project_id=? AND appointment_id=? AND customer_id=? FOR UPDATE`, projectID, input.AppointmentID, input.CustomerID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	}
	return err
}

func prepareReceptionEmployees(ctx context.Context, tx *sql.Tx, projectID int64, input *aesthetic.VisitReceptionInput) error {
	if input.ReceptionistEmployeeID > 0 {
		var platformUserID, platformDepartmentID int64
		err := tx.QueryRowContext(ctx, `
			SELECT e.platform_user_id,d.platform_department_id
			FROM aesthetic_employees e
			JOIN aesthetic_departments d ON d.project_id=e.project_id AND d.aesthetic_department_id=e.aesthetic_department_id
			WHERE e.project_id=? AND e.aesthetic_employee_id=? AND e.aesthetic_store_id=? AND e.status='ACTIVE'
			FOR UPDATE`, projectID, input.ReceptionistEmployeeID, input.ServiceStoreID).Scan(&platformUserID, &platformDepartmentID)
		if errors.Is(err, sql.ErrNoRows) {
			return aesthetic.ErrNotFound
		}
		if err != nil {
			return err
		}
		input.ExternalReceptionistUserID = platformUserID
		input.ExternalDepartmentID = platformDepartmentID
	}
	if input.TemporaryStewardEmployeeID == 0 {
		return nil
	}
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT e.aesthetic_employee_id
		FROM aesthetic_employees e
		JOIN employee_schedules es ON es.project_id=e.project_id AND es.aesthetic_employee_id=e.aesthetic_employee_id AND es.aesthetic_store_id=e.aesthetic_store_id
		WHERE e.project_id=? AND e.aesthetic_employee_id=? AND e.aesthetic_store_id=?
		  AND e.position_type='STEWARD' AND e.status='ACTIVE' AND es.status='SCHEDULED'
		  AND es.scheduled_start<=? AND es.scheduled_end>?
		LIMIT 1 FOR UPDATE`, projectID, input.TemporaryStewardEmployeeID, input.ServiceStoreID, input.ArrivedAt.UTC(), input.ArrivedAt.UTC()).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrInvalidTransition
	}
	return err
}

func (s *Store) createVisitServiceRelation(ctx context.Context, tx *sql.Tx, actor aesthetic.Actor, input aesthetic.VisitReceptionInput) (aesthetic.CustomerServiceRelation, error) {
	if err := ensureCustomerAndStore(ctx, tx, actor.ProjectID, input.CustomerID, input.ServiceStoreID, true); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	var ownershipID, ownershipStoreID int64
	query := `SELECT customer_ownership_id,aesthetic_store_id FROM customer_ownerships WHERE project_id=? AND customer_id=? AND status='ACTIVE' AND effective_at<=? AND (effective_until IS NULL OR effective_until>?)`
	args := []any{actor.ProjectID, input.CustomerID, input.ArrivedAt.UTC(), input.ArrivedAt.UTC()}
	if input.CustomerOwnershipID > 0 {
		query += " AND customer_ownership_id=? AND aesthetic_store_id=?"
		args = append(args, input.CustomerOwnershipID, input.OwnershipStoreID)
	}
	query += " FOR UPDATE"
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		return aesthetic.CustomerServiceRelation{}, aesthetic.ErrNotFound
	}
	if err := rows.Scan(&ownershipID, &ownershipStoreID); err != nil {
		return aesthetic.CustomerServiceRelation{}, err
	}
	if rows.Next() {
		return aesthetic.CustomerServiceRelation{}, aesthetic.ErrConflict
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `INSERT INTO customer_service_relations(project_id,customer_id,customer_ownership_id,ownership_store_id,service_store_id,business_type,business_id,external_served_by_user_id,served_at,ended_at,status,version,created_by,updated_by,created_at,updated_at) VALUES(?,?,?,?,?,'VISIT',?,?,?,NULL,'ACTIVE',1,?,?,?,?)`, actor.ProjectID, input.CustomerID, ownershipID, ownershipStoreID, input.ServiceStoreID, strings.TrimSpace(input.ReceptionNo), input.ExternalReceptionistUserID, input.ArrivedAt.UTC(), actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.CustomerServiceRelation{}, aesthetic.ErrConflict
		}
		return aesthetic.CustomerServiceRelation{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.CustomerServiceRelation{ID: id, ProjectID: actor.ProjectID, CustomerID: input.CustomerID, CustomerOwnershipID: ownershipID, OwnershipStoreID: ownershipStoreID, ServiceStoreID: input.ServiceStoreID, BusinessType: "VISIT", BusinessID: strings.TrimSpace(input.ReceptionNo), ExternalServedByUserID: input.ExternalReceptionistUserID, ServedAt: input.ArrivedAt.UTC(), Status: aesthetic.ServiceStatusActive, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "customer_service_relation", id, "created", nil, value); err != nil {
		return value, err
	}
	return value, nil
}
