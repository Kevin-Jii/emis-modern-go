package aestheticstore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
)

func (s *Store) CreateAestheticStore(ctx context.Context, actor aesthetic.Actor, input aesthetic.AestheticStoreInput) (aesthetic.AestheticStore, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.AestheticStore{}, err
	}
	if err := aesthetic.ValidateAestheticStore(input); err != nil {
		return aesthetic.AestheticStore{}, err
	}
	input.Status = normalizeStatus(input.Status, aesthetic.StoreStatusActive)
	storeCode, err := generatedStoreCode()
	if err != nil {
		return aesthetic.AestheticStore{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.AestheticStore{}, err
	}
	defer tx.Rollback()
	organization, err := lockedOrganization(ctx, tx, actor.ProjectID, input.OrganizationID)
	if err != nil {
		return aesthetic.AestheticStore{}, err
	}
	if organization.Status != aesthetic.StoreStatusActive {
		return aesthetic.AestheticStore{}, aesthetic.ErrInvalidTransition
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO aesthetic_stores(project_id,organization_id,store_code,store_name,external_store_id,external_org_id,external_department_id,timezone,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,NULL,0,0,'Asia/Shanghai',?,1,?,?,?,?)`, actor.ProjectID, input.OrganizationID, storeCode, strings.TrimSpace(input.StoreName), input.Status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.AestheticStore{}, aesthetic.ErrConflict
		}
		return aesthetic.AestheticStore{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.AestheticStore{ID: id, ProjectID: actor.ProjectID, OrganizationID: input.OrganizationID, StoreCode: storeCode, StoreName: strings.TrimSpace(input.StoreName), Timezone: "Asia/Shanghai", Status: input.Status, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "aesthetic_store", id, "created", nil, value); err != nil {
		return aesthetic.AestheticStore{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.AestheticStore{}, err
	}
	return value, nil
}

func (s *Store) UpdateAestheticStore(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.AestheticStoreInput) (aesthetic.AestheticStore, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.AestheticStore{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateAestheticStore(input); err != nil {
		return aesthetic.AestheticStore{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.AestheticStore{}, err
	}
	defer tx.Rollback()
	before, err := lockedAestheticStore(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return aesthetic.AestheticStore{}, err
	}
	if before.Version != version {
		return aesthetic.AestheticStore{}, aesthetic.ErrVersionConflict
	}
	if input.OrganizationID != before.OrganizationID {
		return aesthetic.AestheticStore{}, aesthetic.ErrInvalidInput
	}
	input.Status = normalizeStatus(input.Status, before.Status)
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE aesthetic_stores SET store_name=?,status=?,version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND aesthetic_store_id=? AND version=? AND deleted_at IS NULL`, strings.TrimSpace(input.StoreName), input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		if isDuplicate(err) {
			return aesthetic.AestheticStore{}, aesthetic.ErrConflict
		}
		return aesthetic.AestheticStore{}, err
	}
	after := before
	after.StoreName = strings.TrimSpace(input.StoreName)
	after.Status = input.Status
	after.Version = version + 1
	after.UpdatedAt = now
	if err := s.writeChange(ctx, tx, actor, "aesthetic_store", id, "updated", before, after); err != nil {
		return aesthetic.AestheticStore{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.AestheticStore{}, err
	}
	return after, nil
}

func lockedAestheticStore(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.AestheticStore, error) {
	var value aesthetic.AestheticStore
	err := tx.QueryRowContext(ctx, `
		SELECT aesthetic_store_id,project_id,organization_id,store_code,store_name,COALESCE(external_store_id,0),external_org_id,external_department_id,timezone,status,version,created_at,updated_at
		FROM aesthetic_stores WHERE project_id=? AND aesthetic_store_id=? AND deleted_at IS NULL FOR UPDATE`, projectID, id).Scan(&value.ID, &value.ProjectID, &value.OrganizationID, &value.StoreCode, &value.StoreName, &value.ExternalStoreID, &value.ExternalOrgID, &value.ExternalDepartmentID, &value.Timezone, &value.Status, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.AestheticStore{}, aesthetic.ErrNotFound
	}
	return value, err
}

func generatedStoreCode() (string, error) {
	buffer := make([]byte, 6)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return "MS-" + strings.ToUpper(hex.EncodeToString(buffer)), nil
}

func (s *Store) CreatePlatformStoreMapping(ctx context.Context, actor aesthetic.Actor, input aesthetic.PlatformStoreMappingInput) (aesthetic.PlatformStoreMapping, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	if err := aesthetic.ValidatePlatformStoreMapping(input); err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	input.Status = normalizeStatus(input.Status, aesthetic.StoreStatusActive)
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	defer tx.Rollback()
	if err := ensureActiveStore(ctx, tx, actor.ProjectID, input.AestheticStoreID); err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO aesthetic_store_platform_mappings(project_id,aesthetic_store_id,platform_store_id,platform_org_id,platform_department_id,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.AestheticStoreID, input.PlatformStoreID, input.PlatformOrgID, input.PlatformDepartmentID, input.Status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.PlatformStoreMapping{}, aesthetic.ErrConflict
		}
		return aesthetic.PlatformStoreMapping{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.PlatformStoreMapping{ID: id, ProjectID: actor.ProjectID, AestheticStoreID: input.AestheticStoreID, PlatformStoreID: input.PlatformStoreID, PlatformOrgID: input.PlatformOrgID, PlatformDepartmentID: input.PlatformDepartmentID, Status: input.Status, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "platform_store_mapping", id, "created", nil, value); err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	return value, nil
}

func (s *Store) UpdatePlatformStoreMapping(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.PlatformStoreMappingInput) (aesthetic.PlatformStoreMapping, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.PlatformStoreMapping{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidatePlatformStoreMapping(input); err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	defer tx.Rollback()
	before, err := lockedPlatformStoreMapping(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	if before.Version != version {
		return aesthetic.PlatformStoreMapping{}, aesthetic.ErrVersionConflict
	}
	if input.AestheticStoreID != before.AestheticStoreID {
		return aesthetic.PlatformStoreMapping{}, aesthetic.ErrInvalidInput
	}
	input.Status = normalizeStatus(input.Status, before.Status)
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE aesthetic_store_platform_mappings
		SET platform_store_id=?,platform_org_id=?,platform_department_id=?,status=?,version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND platform_store_mapping_id=? AND version=?`, input.PlatformStoreID, input.PlatformOrgID, input.PlatformDepartmentID, input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		if isDuplicate(err) {
			return aesthetic.PlatformStoreMapping{}, aesthetic.ErrConflict
		}
		return aesthetic.PlatformStoreMapping{}, err
	}
	after := before
	after.PlatformStoreID = input.PlatformStoreID
	after.PlatformOrgID = input.PlatformOrgID
	after.PlatformDepartmentID = input.PlatformDepartmentID
	after.Status = input.Status
	after.Version = version + 1
	after.UpdatedAt = now
	if err := s.writeChange(ctx, tx, actor, "platform_store_mapping", id, "updated", before, after); err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.PlatformStoreMapping{}, err
	}
	return after, nil
}

func lockedPlatformStoreMapping(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.PlatformStoreMapping, error) {
	var value aesthetic.PlatformStoreMapping
	err := tx.QueryRowContext(ctx, `
		SELECT platform_store_mapping_id,project_id,aesthetic_store_id,platform_store_id,platform_org_id,platform_department_id,status,version,created_at,updated_at
		FROM aesthetic_store_platform_mappings
		WHERE project_id=? AND platform_store_mapping_id=? FOR UPDATE`, projectID, id).Scan(&value.ID, &value.ProjectID, &value.AestheticStoreID, &value.PlatformStoreID, &value.PlatformOrgID, &value.PlatformDepartmentID, &value.Status, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.PlatformStoreMapping{}, aesthetic.ErrNotFound
	}
	return value, err
}

func (s *Store) CreateCustomerOwnership(ctx context.Context, actor aesthetic.Actor, input aesthetic.CustomerOwnershipInput) (aesthetic.CustomerOwnership, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	if err := aesthetic.ValidateCustomerOwnership(input); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	input.Status = normalizeStatus(input.Status, aesthetic.OwnershipStatusActive)
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	defer tx.Rollback()
	if err := ensureCustomerAndStore(ctx, tx, actor.ProjectID, input.CustomerID, input.AestheticStoreID, true); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	if input.Status == aesthetic.OwnershipStatusActive {
		if err := lockActiveCustomerOwnerships(ctx, tx, actor.ProjectID, input.CustomerID, 0); err != nil {
			return aesthetic.CustomerOwnership{}, err
		}
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO customer_ownerships(project_id,customer_id,aesthetic_store_id,ownership_type,effective_at,effective_until,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.CustomerID, input.AestheticStoreID, normalizeStatus(input.OwnershipType, "PRIMARY"), input.EffectiveAt.UTC(), nullableTime(input.EffectiveUntil), input.Status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.CustomerOwnership{}, aesthetic.ErrConflict
		}
		return aesthetic.CustomerOwnership{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.CustomerOwnership{ID: id, ProjectID: actor.ProjectID, CustomerID: input.CustomerID, AestheticStoreID: input.AestheticStoreID, OwnershipType: normalizeStatus(input.OwnershipType, "PRIMARY"), EffectiveAt: input.EffectiveAt.UTC(), EffectiveUntil: utcTimePointer(input.EffectiveUntil), Status: input.Status, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "customer_ownership", id, "created", nil, value); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	return value, nil
}

func (s *Store) UpdateCustomerOwnership(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.CustomerOwnershipInput) (aesthetic.CustomerOwnership, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.CustomerOwnership{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateCustomerOwnership(input); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	defer tx.Rollback()
	before, err := lockedCustomerOwnership(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	if before.Version != version {
		return aesthetic.CustomerOwnership{}, aesthetic.ErrVersionConflict
	}
	if input.CustomerID != before.CustomerID || input.AestheticStoreID != before.AestheticStoreID {
		return aesthetic.CustomerOwnership{}, aesthetic.ErrInvalidInput
	}
	input.Status = normalizeStatus(input.Status, before.Status)
	if before.Status == aesthetic.OwnershipStatusEnded && input.Status != before.Status {
		return aesthetic.CustomerOwnership{}, aesthetic.ErrInvalidTransition
	}
	if err := aesthetic.ValidateCustomerOwnership(input); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	if err := ensureCustomerAndStore(ctx, tx, actor.ProjectID, input.CustomerID, input.AestheticStoreID, input.Status == aesthetic.OwnershipStatusActive); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	if input.Status == aesthetic.OwnershipStatusActive {
		if err := lockActiveCustomerOwnerships(ctx, tx, actor.ProjectID, input.CustomerID, id); err != nil {
			return aesthetic.CustomerOwnership{}, err
		}
	}
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE customer_ownerships SET customer_id=?,aesthetic_store_id=?,ownership_type=?,effective_at=?,effective_until=?,status=?,version=version+1,updated_by=?,updated_at=?
		WHERE project_id=? AND customer_ownership_id=? AND version=?`, input.CustomerID, input.AestheticStoreID, normalizeStatus(input.OwnershipType, "PRIMARY"), input.EffectiveAt.UTC(), nullableTime(input.EffectiveUntil), input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	after := aesthetic.CustomerOwnership{ID: id, ProjectID: actor.ProjectID, CustomerID: input.CustomerID, AestheticStoreID: input.AestheticStoreID, OwnershipType: normalizeStatus(input.OwnershipType, "PRIMARY"), EffectiveAt: input.EffectiveAt.UTC(), EffectiveUntil: utcTimePointer(input.EffectiveUntil), Status: input.Status, Version: version + 1, CreatedAt: before.CreatedAt, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "customer_ownership", id, "updated", before, after); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.CustomerOwnership{}, err
	}
	return after, nil
}

func lockedCustomerOwnership(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.CustomerOwnership, error) {
	var value aesthetic.CustomerOwnership
	var effectiveUntil sql.NullTime
	err := tx.QueryRowContext(ctx, `
		SELECT customer_ownership_id,project_id,customer_id,aesthetic_store_id,ownership_type,effective_at,effective_until,status,version,created_at,updated_at
		FROM customer_ownerships WHERE project_id=? AND customer_ownership_id=? FOR UPDATE`, projectID, id).Scan(&value.ID, &value.ProjectID, &value.CustomerID, &value.AestheticStoreID, &value.OwnershipType, &value.EffectiveAt, &effectiveUntil, &value.Status, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.CustomerOwnership{}, aesthetic.ErrNotFound
	}
	if err == nil && effectiveUntil.Valid {
		value.EffectiveUntil = &effectiveUntil.Time
	}
	return value, err
}

func ensureCustomerAndStore(ctx context.Context, tx *sql.Tx, projectID, customerID, storeID int64, requireActive bool) error {
	var foundCustomer, foundStore int64
	query := `
		SELECT c.customer_id,s.aesthetic_store_id
		FROM customers c
		JOIN aesthetic_stores s ON s.project_id=c.project_id AND s.aesthetic_store_id=? AND s.deleted_at IS NULL
		WHERE c.project_id=? AND c.customer_id=? AND c.deleted_at IS NULL`
	if requireActive {
		query += " AND c.status='ACTIVE' AND s.status='ACTIVE'"
	}
	query += " FOR UPDATE"
	err := tx.QueryRowContext(ctx, query, storeID, projectID, customerID).Scan(&foundCustomer, &foundStore)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	}
	return err
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UTC()
}

func utcTimePointer(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	utc := value.UTC()
	return &utc
}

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
