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
