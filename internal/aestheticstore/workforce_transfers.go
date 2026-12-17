package aestheticstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/aesthetic"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

func (s *Store) TransferCustomerOwnership(ctx context.Context, actor aesthetic.Actor, input aesthetic.CustomerOwnershipTransferInput) (aesthetic.CustomerOwnershipTransfer, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	if err := aesthetic.ValidateCustomerOwnershipTransfer(input); err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	defer tx.Rollback()
	before, err := lockedCustomerOwnership(ctx, tx, actor.ProjectID, input.CurrentOwnershipID)
	if err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	if before.Status != aesthetic.OwnershipStatusActive || input.DestinationStoreID == before.AestheticStoreID || !input.EffectiveAt.After(before.EffectiveAt) {
		return aesthetic.CustomerOwnershipTransfer{}, aesthetic.ErrInvalidTransition
	}
	if err := lockActiveCustomerOwnerships(ctx, tx, actor.ProjectID, before.CustomerID, before.ID); err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	if err := ensureCustomerAndStore(ctx, tx, actor.ProjectID, before.CustomerID, input.DestinationStoreID, true); err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE customer_ownerships SET effective_until=?,status='ENDED',version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND customer_ownership_id=? AND version=? AND status='ACTIVE'`, input.EffectiveAt.UTC(), actor.UserID, now, actor.ProjectID, before.ID, before.Version)); err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	ended := before
	ended.EffectiveUntil = utcTimePointer(&input.EffectiveAt)
	ended.Status = aesthetic.OwnershipStatusEnded
	ended.Version++
	ended.UpdatedAt = now
	result, err := tx.ExecContext(ctx, `INSERT INTO customer_ownerships(project_id,customer_id,aesthetic_store_id,ownership_type,effective_at,effective_until,status,version,created_by,updated_by,created_at,updated_at) VALUES(?,?,?,?,?,NULL,'ACTIVE',1,?,?,?,?)`, actor.ProjectID, before.CustomerID, input.DestinationStoreID, normalizeStatus(input.OwnershipType, "PRIMARY"), input.EffectiveAt.UTC(), actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.CustomerOwnershipTransfer{}, aesthetic.ErrConflict
		}
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	newID, _ := result.LastInsertId()
	current := aesthetic.CustomerOwnership{ID: newID, ProjectID: actor.ProjectID, CustomerID: before.CustomerID, AestheticStoreID: input.DestinationStoreID, OwnershipType: normalizeStatus(input.OwnershipType, "PRIMARY"), EffectiveAt: input.EffectiveAt.UTC(), Status: aesthetic.OwnershipStatusActive, Version: 1, CreatedAt: now, UpdatedAt: now}
	if _, err := tx.ExecContext(ctx, `UPDATE customer_service_assignments SET effective_until=?,status='ENDED',version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND customer_id=? AND customer_ownership_id=? AND status='ACTIVE'`, input.EffectiveAt.UTC(), actor.UserID, now, actor.ProjectID, before.CustomerID, before.ID); err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	if err := s.writeChange(ctx, tx, actor, "customer_ownership", before.ID, "transferred_out", before, ended); err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	if err := s.writeChange(ctx, tx, actor, "customer_ownership", newID, "transferred_in", nil, current); err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.CustomerOwnershipTransfer{}, err
	}
	return aesthetic.CustomerOwnershipTransfer{Previous: ended, Current: current}, nil
}

func lockActiveCustomerOwnerships(ctx context.Context, tx *sql.Tx, projectID, customerID, allowedID int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT customer_ownership_id FROM customer_ownerships WHERE project_id=? AND customer_id=? AND status='ACTIVE' FOR UPDATE`, projectID, customerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		count++
		if allowedID > 0 && id != allowedID {
			return aesthetic.ErrConflict
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if allowedID == 0 && count > 0 {
		return aesthetic.ErrConflict
	}
	return nil
}

func (s *Store) ResolveStoreAccessScope(ctx context.Context, projectID int64, lookup aesthetic.StoreScopeLookup) (aesthetic.StoreAccessScope, error) {
	if projectID <= 0 {
		return aesthetic.StoreAccessScope{}, aesthetic.ErrInvalidInput
	}
	where := make([]string, 0, 3)
	args := make([]any, 0)
	if lookup.IncludeSelf {
		if lookup.PlatformUserID <= 0 {
			return aesthetic.StoreAccessScope{}, aesthetic.ErrInvalidInput
		}
		where = append(where, `SELECT aesthetic_store_id FROM aesthetic_employees WHERE project_id=? AND platform_user_id=? AND status='ACTIVE'`)
		args = append(args, projectID, lookup.PlatformUserID)
	}
	departmentIDs := uniquePositiveIDs(lookup.PlatformDepartmentIDs)
	if len(departmentIDs) > 0 {
		marks := placeholders(len(departmentIDs))
		where = append(where, `SELECT aesthetic_store_id FROM aesthetic_store_platform_mappings WHERE project_id=? AND platform_department_id IN (`+marks+`) AND status='ACTIVE'`)
		args = append(args, projectID)
		for _, id := range departmentIDs {
			args = append(args, id)
		}
		where = append(where, `SELECT aesthetic_store_id FROM aesthetic_departments WHERE project_id=? AND platform_department_id IN (`+marks+`) AND status='ACTIVE'`)
		args = append(args, projectID)
		for _, id := range departmentIDs {
			args = append(args, id)
		}
	}
	if len(where) == 0 {
		return aesthetic.StoreAccessScope{StoreIDs: []int64{}}, nil
	}
	rows, err := s.db.QueryContext(ctx, strings.Join(where, " UNION "), args...)
	if err != nil {
		return aesthetic.StoreAccessScope{}, err
	}
	defer rows.Close()
	ids := make([]int64, 0)
	seen := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return aesthetic.StoreAccessScope{}, err
		}
		if id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return aesthetic.StoreAccessScope{StoreIDs: ids}, rows.Err()
}

func uniquePositiveIDs(values []int64) []int64 {
	result := make([]int64, 0, len(values))
	seen := map[int64]bool{}
	for _, v := range values {
		if v > 0 && !seen[v] {
			seen[v] = true
			result = append(result, v)
		}
	}
	return result
}

func (s *Store) ResolveCustomerOwnershipStore(ctx context.Context, projectID, ownershipID int64) (int64, error) {
	if projectID <= 0 || ownershipID <= 0 {
		return 0, aesthetic.ErrInvalidInput
	}
	var storeID int64
	err := s.db.QueryRowContext(ctx, `SELECT aesthetic_store_id FROM customer_ownerships WHERE project_id=? AND customer_ownership_id=?`, projectID, ownershipID).Scan(&storeID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, aesthetic.ErrNotFound
	}
	return storeID, err
}

func (s *Store) ResolveAppointmentStore(ctx context.Context, projectID, appointmentID int64) (int64, error) {
	if projectID <= 0 || appointmentID <= 0 {
		return 0, aesthetic.ErrInvalidInput
	}
	var storeID int64
	err := s.db.QueryRowContext(ctx, `SELECT service_store_id FROM appointments WHERE project_id=? AND appointment_id=?`, projectID, appointmentID).Scan(&storeID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, aesthetic.ErrNotFound
	}
	return storeID, err
}

func (s *Store) TransferCustomerServiceAssignments(ctx context.Context, actor aesthetic.Actor, key string, input aesthetic.CustomerServiceAssignmentTransferInput) (aesthetic.CustomerServiceAssignmentTransfer, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.CustomerServiceAssignmentTransfer{}, err
	}
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 128 {
		return aesthetic.CustomerServiceAssignmentTransfer{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateCustomerServiceAssignmentTransfer(input); err != nil {
		return aesthetic.CustomerServiceAssignmentTransfer{}, err
	}
	hash, err := requestHash(input)
	if err != nil {
		return aesthetic.CustomerServiceAssignmentTransfer{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.CustomerServiceAssignmentTransfer{}, err
	}
	defer tx.Rollback()
	if replay, found, err := lockedAssignmentTransferReplay(ctx, tx, actor.ProjectID, key, hash); err != nil {
		return replay, err
	} else if found {
		if err := tx.Commit(); err != nil {
			return replay, err
		}
		return replay, nil
	}
	if err := lockTransferEmployees(ctx, tx, actor.ProjectID, input); err != nil {
		return aesthetic.CustomerServiceAssignmentTransfer{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `INSERT INTO customer_service_assignment_transfer_batches(project_id,idempotency_key,request_hash,from_employee_id,to_employee_id,ownership_store_id,effective_at,reason,transferred_count,status,version,created_by,created_at) VALUES(?,?,?,?,?,?,?,?,0,'PROCESSING',1,?,?)`, actor.ProjectID, key, hash, input.FromEmployeeID, input.ToEmployeeID, input.OwnershipStoreID, input.EffectiveAt.UTC(), strings.TrimSpace(input.Reason), actor.UserID, now)
	if err != nil {
		if isDuplicate(err) {
			_ = tx.Rollback()
			return s.assignmentTransferReplay(ctx, actor.ProjectID, key, hash)
		}
		return aesthetic.CustomerServiceAssignmentTransfer{}, err
	}
	batchID, _ := result.LastInsertId()
	rows, err := tx.QueryContext(ctx, `SELECT customer_service_assignment_id,customer_id,customer_ownership_id,effective_at,version,created_at,updated_at FROM customer_service_assignments WHERE project_id=? AND ownership_store_id=? AND aesthetic_employee_id=? AND service_role='STEWARD' AND is_primary=1 AND status='ACTIVE' FOR UPDATE`, actor.ProjectID, input.OwnershipStoreID, input.FromEmployeeID)
	if err != nil {
		return aesthetic.CustomerServiceAssignmentTransfer{}, err
	}
	type sourceAssignment struct {
		id, customerID, ownershipID, version int64
		effectiveAt, createdAt, updatedAt    time.Time
	}
	sources := make([]sourceAssignment, 0)
	for rows.Next() {
		var v sourceAssignment
		if err := rows.Scan(&v.id, &v.customerID, &v.ownershipID, &v.effectiveAt, &v.version, &v.createdAt, &v.updatedAt); err != nil {
			rows.Close()
			return aesthetic.CustomerServiceAssignmentTransfer{}, err
		}
		sources = append(sources, v)
	}
	if err := rows.Close(); err != nil {
		return aesthetic.CustomerServiceAssignmentTransfer{}, err
	}
	for _, source := range sources {
		if !input.EffectiveAt.After(source.effectiveAt) {
			return aesthetic.CustomerServiceAssignmentTransfer{}, aesthetic.ErrInvalidInput
		}
		before := aesthetic.CustomerServiceAssignment{ID: source.id, ProjectID: actor.ProjectID, CustomerID: source.customerID, CustomerOwnershipID: source.ownershipID, OwnershipStoreID: input.OwnershipStoreID, AestheticEmployeeID: input.FromEmployeeID, ServiceRole: "STEWARD", IsPrimary: true, EffectiveAt: source.effectiveAt, Status: aesthetic.AssignmentStatusActive, Version: source.version, CreatedAt: source.createdAt, UpdatedAt: source.updatedAt}
		if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE customer_service_assignments SET effective_until=?,status='ENDED',version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND customer_service_assignment_id=? AND version=? AND status='ACTIVE'`, input.EffectiveAt.UTC(), actor.UserID, now, actor.ProjectID, source.id, source.version)); err != nil {
			return aesthetic.CustomerServiceAssignmentTransfer{}, err
		}
		ended := before
		ended.Status = aesthetic.AssignmentStatusEnded
		ended.EffectiveUntil = utcTimePointer(&input.EffectiveAt)
		ended.Version++
		ended.UpdatedAt = now
		newInput := aesthetic.CustomerServiceAssignmentInput{CustomerID: source.customerID, CustomerOwnershipID: source.ownershipID, OwnershipStoreID: input.OwnershipStoreID, AestheticEmployeeID: input.ToEmployeeID, ServiceRole: "STEWARD", IsPrimary: true, EffectiveAt: input.EffectiveAt, Status: aesthetic.AssignmentStatusActive}
		if err := ensureSinglePrimaryAssignment(ctx, tx, actor.ProjectID, 0, newInput); err != nil {
			return aesthetic.CustomerServiceAssignmentTransfer{}, err
		}
		inserted, err := tx.ExecContext(ctx, `INSERT INTO customer_service_assignments(project_id,customer_id,customer_ownership_id,ownership_store_id,aesthetic_employee_id,service_role,is_primary,effective_at,effective_until,status,version,created_by,updated_by,created_at,updated_at) VALUES(?,?,?,?,?,'STEWARD',1,?,NULL,'ACTIVE',1,?,?,?,?)`, actor.ProjectID, source.customerID, source.ownershipID, input.OwnershipStoreID, input.ToEmployeeID, input.EffectiveAt.UTC(), actor.UserID, actor.UserID, now, now)
		if err != nil {
			return aesthetic.CustomerServiceAssignmentTransfer{}, err
		}
		newID, _ := inserted.LastInsertId()
		current := assignmentValue(newID, actor.ProjectID, newInput, 1, now, now)
		if err := s.writeChange(ctx, tx, actor, "customer_service_assignment", source.id, "transferred_out", before, ended); err != nil {
			return aesthetic.CustomerServiceAssignmentTransfer{}, err
		}
		if err := s.writeChange(ctx, tx, actor, "customer_service_assignment", newID, "transferred_in", nil, current); err != nil {
			return aesthetic.CustomerServiceAssignmentTransfer{}, err
		}
	}
	value := aesthetic.CustomerServiceAssignmentTransfer{TransferBatchID: batchID, ProjectID: actor.ProjectID, FromEmployeeID: input.FromEmployeeID, ToEmployeeID: input.ToEmployeeID, OwnershipStoreID: input.OwnershipStoreID, EffectiveAt: input.EffectiveAt.UTC(), Reason: strings.TrimSpace(input.Reason), TransferredCount: len(sources), Status: "COMPLETED", Version: 1}
	payload, err := json.Marshal(value)
	if err != nil {
		return value, err
	}
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE customer_service_assignment_transfer_batches SET transferred_count=?,result_json=?,status='COMPLETED' WHERE project_id=? AND transfer_batch_id=? AND status='PROCESSING'`, len(sources), payload, actor.ProjectID, batchID)); err != nil {
		return value, err
	}
	if err := s.writeChange(ctx, tx, actor, "customer_service_assignment_transfer", batchID, "completed", nil, value); err != nil {
		return value, err
	}
	if err := tx.Commit(); err != nil {
		return value, err
	}
	return value, nil
}

func lockTransferEmployees(ctx context.Context, tx *sql.Tx, projectID int64, input aesthetic.CustomerServiceAssignmentTransferInput) error {
	rows, err := tx.QueryContext(ctx, `SELECT aesthetic_employee_id,position_type,status FROM aesthetic_employees WHERE project_id=? AND aesthetic_store_id=? AND aesthetic_employee_id IN (?,?) ORDER BY aesthetic_employee_id FOR UPDATE`, projectID, input.OwnershipStoreID, input.FromEmployeeID, input.ToEmployeeID)
	if err != nil {
		return err
	}
	defer rows.Close()
	found := map[int64]struct{ position, status string }{}
	for rows.Next() {
		var id int64
		var position, status string
		if err := rows.Scan(&id, &position, &status); err != nil {
			return err
		}
		found[id] = struct{ position, status string }{position, status}
	}
	source, sourceOK := found[input.FromEmployeeID]
	target, targetOK := found[input.ToEmployeeID]
	if !sourceOK || !targetOK {
		return aesthetic.ErrNotFound
	}
	if source.position != "STEWARD" || target.position != "STEWARD" || target.status != aesthetic.EmployeeStatusActive {
		return aesthetic.ErrInvalidTransition
	}
	return rows.Err()
}

func lockedAssignmentTransferReplay(ctx context.Context, tx *sql.Tx, projectID int64, key, hash string) (aesthetic.CustomerServiceAssignmentTransfer, bool, error) {
	var storedHash string
	var payload []byte
	err := tx.QueryRowContext(ctx, `SELECT request_hash,result_json FROM customer_service_assignment_transfer_batches WHERE project_id=? AND idempotency_key=? AND status='COMPLETED' FOR UPDATE`, projectID, key).Scan(&storedHash, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.CustomerServiceAssignmentTransfer{}, false, nil
	}
	if err != nil {
		return aesthetic.CustomerServiceAssignmentTransfer{}, false, err
	}
	if storedHash != hash {
		return aesthetic.CustomerServiceAssignmentTransfer{}, true, aesthetic.ErrIdempotencyConflict
	}
	var value aesthetic.CustomerServiceAssignmentTransfer
	if err := json.Unmarshal(payload, &value); err != nil {
		return value, true, err
	}
	value.IdempotentReplay = true
	return value, true, nil
}

func (s *Store) assignmentTransferReplay(ctx context.Context, projectID int64, key, hash string) (aesthetic.CustomerServiceAssignmentTransfer, error) {
	var storedHash string
	var payload []byte
	err := s.db.QueryRowContext(ctx, `SELECT request_hash,result_json FROM customer_service_assignment_transfer_batches WHERE project_id=? AND idempotency_key=? AND status='COMPLETED'`, projectID, key).Scan(&storedHash, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.CustomerServiceAssignmentTransfer{}, aesthetic.ErrConflict
	}
	if err != nil {
		return aesthetic.CustomerServiceAssignmentTransfer{}, err
	}
	if storedHash != hash {
		return aesthetic.CustomerServiceAssignmentTransfer{}, aesthetic.ErrIdempotencyConflict
	}
	var value aesthetic.CustomerServiceAssignmentTransfer
	if err := json.Unmarshal(payload, &value); err != nil {
		return value, err
	}
	value.IdempotentReplay = true
	return value, nil
}
