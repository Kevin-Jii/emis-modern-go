package aestheticstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/campusctx"
)

func (s *Store) CreateCustomer(ctx context.Context, actor aesthetic.Actor, input aesthetic.CustomerInput) (aesthetic.Customer, error) {
	if err := validateActor(actor); err != nil || strings.TrimSpace(input.CustomerNo) == "" || strings.TrimSpace(input.FullName) == "" {
		return aesthetic.Customer{}, aesthetic.ErrInvalidInput
	}
	status := normalizeStatus(input.Status, "ACTIVE")
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Customer{}, err
	}
	defer tx.Rollback()
	if mobile := strings.TrimSpace(input.Mobile); mobile != "" {
		var existingID int64
		err := tx.QueryRowContext(ctx, `SELECT customer_id FROM customers WHERE project_id=? AND mobile=? AND deleted_at IS NULL LIMIT 1 FOR UPDATE`, actor.ProjectID, mobile).Scan(&existingID)
		if err == nil {
			return aesthetic.Customer{}, aesthetic.ErrConflict
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return aesthetic.Customer{}, err
		}
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO customers(project_id, customer_no, mpi_patient_id, full_name, preferred_name, mobile, wechat_id, gender, birth_date, source, allergy_notes, status, version, created_by, updated_by, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.CustomerNo, nullString(input.MPIPatientID), input.FullName, input.PreferredName, input.Mobile, input.WechatID, input.Gender, input.BirthDate, input.Source, input.AllergyNotes, status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.Customer{}, aesthetic.ErrConflict
		}
		return aesthetic.Customer{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return aesthetic.Customer{}, err
	}
	if err := campusctx.Stamp(ctx, tx, "customers",
		"customer_id=? AND project_id=?", id, actor.ProjectID); err != nil {
		return aesthetic.Customer{}, err
	}
	customer := aesthetic.Customer{ID: id, ProjectID: actor.ProjectID, CustomerNo: input.CustomerNo, MPIPatientID: input.MPIPatientID, FullName: input.FullName, PreferredName: input.PreferredName, Mobile: input.Mobile, WechatID: input.WechatID, Gender: input.Gender, BirthDate: input.BirthDate, Source: input.Source, AllergyNotes: input.AllergyNotes, Status: status, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "customer", id, "created", nil, customer); err != nil {
		return aesthetic.Customer{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Customer{}, err
	}
	return customer, nil
}

func (s *Store) GetCustomer(ctx context.Context, actor aesthetic.Actor, customerID int64) (aesthetic.Customer, error) {
	if err := validateActor(actor); err != nil || customerID <= 0 {
		return aesthetic.Customer{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Customer{}, err
	}
	defer tx.Rollback()
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if err := campusctx.EnsureVisible(ctx, tx, aesthetic.ErrNotFound, "customers", campusID, narrowing,
		"project_id=? AND customer_id=?", actor.ProjectID, customerID); err != nil {
		return aesthetic.Customer{}, err
	}
	value, err := scanCustomer(tx.QueryRowContext(ctx, `
		SELECT customer_id, project_id, customer_no, COALESCE(mpi_patient_id,''), full_name, preferred_name, mobile, wechat_id, gender, birth_date, source, allergy_notes, status, version, created_at, updated_at
		FROM customers WHERE project_id=? AND customer_id=? AND deleted_at IS NULL`, actor.ProjectID, customerID))
	if err != nil {
		return aesthetic.Customer{}, err
	}
	if err := s.writeChange(ctx, tx, actor, "customer", customerID, "sensitive_read", nil, map[string]any{"customerId": customerID}); err != nil {
		return aesthetic.Customer{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Customer{}, err
	}
	return value, nil
}

func (s *Store) UpdateCustomer(ctx context.Context, actor aesthetic.Actor, customerID int64, input aesthetic.CustomerInput) (aesthetic.Customer, error) {
	if err := validateActor(actor); err != nil || customerID <= 0 || input.Version <= 0 || strings.TrimSpace(input.CustomerNo) == "" || strings.TrimSpace(input.FullName) == "" {
		return aesthetic.Customer{}, aesthetic.ErrInvalidInput
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Customer{}, err
	}
	defer tx.Rollback()
	campusID, narrowing := campusctx.FilterWithoutUser(ctx)
	if err := campusctx.EnsureVisible(ctx, tx, aesthetic.ErrNotFound, "customers", campusID, narrowing,
		"project_id=? AND customer_id=?", actor.ProjectID, customerID); err != nil {
		return aesthetic.Customer{}, err
	}
	before, err := scanCustomer(tx.QueryRowContext(ctx, `
		SELECT customer_id, project_id, customer_no, COALESCE(mpi_patient_id,''), full_name, preferred_name, mobile, wechat_id, gender, birth_date, source, allergy_notes, status, version, created_at, updated_at
		FROM customers WHERE project_id=? AND customer_id=? AND deleted_at IS NULL FOR UPDATE`, actor.ProjectID, customerID))
	if err != nil {
		return aesthetic.Customer{}, err
	}
	if before.Version != input.Version {
		return aesthetic.Customer{}, aesthetic.ErrVersionConflict
	}
	status := normalizeStatus(input.Status, before.Status)
	now := s.now()
	err = rowsAffectedOne(tx.ExecContext(ctx, `
		UPDATE customers SET customer_no=?, mpi_patient_id=?, full_name=?, preferred_name=?, mobile=?, wechat_id=?, gender=?, birth_date=?, source=?, allergy_notes=?, status=?, version=version+1, updated_by=?, updated_at=?
		WHERE project_id=? AND customer_id=? AND version=? AND deleted_at IS NULL`, input.CustomerNo, nullString(input.MPIPatientID), input.FullName, input.PreferredName, input.Mobile, input.WechatID, input.Gender, input.BirthDate, input.Source, input.AllergyNotes, status, actor.UserID, now, actor.ProjectID, customerID, input.Version))
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.Customer{}, aesthetic.ErrConflict
		}
		return aesthetic.Customer{}, err
	}
	after := aesthetic.Customer{ID: customerID, ProjectID: actor.ProjectID, CustomerNo: input.CustomerNo, MPIPatientID: input.MPIPatientID, FullName: input.FullName, PreferredName: input.PreferredName, Mobile: input.Mobile, WechatID: input.WechatID, Gender: input.Gender, BirthDate: input.BirthDate, Source: input.Source, AllergyNotes: input.AllergyNotes, Status: status, Version: input.Version + 1, CreatedAt: before.CreatedAt, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "customer", customerID, "updated", before, after); err != nil {
		return aesthetic.Customer{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Customer{}, err
	}
	return after, nil
}

func scanCustomer(row *sql.Row) (aesthetic.Customer, error) {
	var value aesthetic.Customer
	var birthDate sql.NullTime
	err := row.Scan(&value.ID, &value.ProjectID, &value.CustomerNo, &value.MPIPatientID, &value.FullName, &value.PreferredName, &value.Mobile, &value.WechatID, &value.Gender, &birthDate, &value.Source, &value.AllergyNotes, &value.Status, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.Customer{}, aesthetic.ErrNotFound
	}
	if err != nil {
		return aesthetic.Customer{}, err
	}
	if birthDate.Valid {
		value.BirthDate = &birthDate.Time
	}
	return value, nil
}

func (s *Store) CreateCatalogItem(ctx context.Context, actor aesthetic.Actor, input aesthetic.CatalogItemInput) (aesthetic.CatalogItem, error) {
	if err := validateActor(actor); err != nil || strings.TrimSpace(input.ItemCode) == "" || strings.TrimSpace(input.Name) == "" || input.DurationMinutes <= 0 {
		return aesthetic.CatalogItem{}, aesthetic.ErrInvalidInput
	}
	if _, err := aesthetic.ParseMoney(input.Price); err != nil {
		return aesthetic.CatalogItem{}, err
	}
	status := normalizeStatus(input.Status, "ACTIVE")
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.CatalogItem{}, err
	}
	defer tx.Rollback()
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO catalog_items(project_id,item_code,item_name,category_code,price,duration_minutes,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.ItemCode, input.Name, input.Category, input.Price, input.DurationMinutes, status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.CatalogItem{}, aesthetic.ErrConflict
		}
		return aesthetic.CatalogItem{}, err
	}
	id, _ := result.LastInsertId()
	item := aesthetic.CatalogItem{ID: id, ProjectID: actor.ProjectID, ItemCode: input.ItemCode, Name: input.Name, Category: input.Category, Price: input.Price, DurationMinutes: input.DurationMinutes, Status: status, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "catalog_item", id, "created", nil, item); err != nil {
		return aesthetic.CatalogItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.CatalogItem{}, err
	}
	return item, nil
}

func (s *Store) CreatePackage(ctx context.Context, actor aesthetic.Actor, input aesthetic.PackageInput) (aesthetic.Package, error) {
	if err := validateActor(actor); err != nil || strings.TrimSpace(input.PackageCode) == "" || strings.TrimSpace(input.Name) == "" || len(input.Items) == 0 {
		return aesthetic.Package{}, aesthetic.ErrInvalidInput
	}
	if _, err := aesthetic.ParseMoney(input.Price); err != nil {
		return aesthetic.Package{}, err
	}
	for _, item := range input.Items {
		if item.CatalogItemID <= 0 || item.Quantity <= 0 {
			return aesthetic.Package{}, aesthetic.ErrInvalidInput
		}
		if _, err := aesthetic.ParseMoney(item.UnitPrice); err != nil {
			return aesthetic.Package{}, err
		}
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Package{}, err
	}
	defer tx.Rollback()
	ids := make([]any, 0, len(input.Items)+1)
	ids = append(ids, actor.ProjectID)
	for _, item := range input.Items {
		ids = append(ids, item.CatalogItemID)
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM catalog_items WHERE project_id=? AND catalog_item_id IN (`+placeholders(len(input.Items))+`) AND status='ACTIVE'`, ids...).Scan(&count); err != nil || count != len(input.Items) {
		if err != nil {
			return aesthetic.Package{}, err
		}
		return aesthetic.Package{}, aesthetic.ErrNotFound
	}
	status := normalizeStatus(input.Status, "ACTIVE")
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO packages(project_id,package_code,package_name,price,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.PackageCode, input.Name, input.Price, status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.Package{}, aesthetic.ErrConflict
		}
		return aesthetic.Package{}, err
	}
	id, _ := result.LastInsertId()
	for _, item := range input.Items {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO package_items(project_id,package_id,catalog_item_id,quantity,unit_price,version,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, id, item.CatalogItemID, item.Quantity, item.UnitPrice, actor.UserID, actor.UserID, now, now); err != nil {
			return aesthetic.Package{}, fmt.Errorf("create aesthetic package item: %w", err)
		}
	}
	value := aesthetic.Package{ID: id, ProjectID: actor.ProjectID, PackageCode: input.PackageCode, Name: input.Name, Price: input.Price, Status: status, Version: 1, Items: input.Items, CreatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "package", id, "created", nil, value); err != nil {
		return aesthetic.Package{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Package{}, err
	}
	return value, nil
}

func (s *Store) CreateResource(ctx context.Context, actor aesthetic.Actor, input aesthetic.ResourceInput) (aesthetic.Resource, error) {
	if err := validateActor(actor); err != nil || strings.TrimSpace(input.ResourceCode) == "" || strings.TrimSpace(input.Name) == "" || input.SlotMinutes <= 0 || input.SlotMinutes > 1440 {
		return aesthetic.Resource{}, aesthetic.ErrInvalidInput
	}
	resourceType := normalizeStatus(input.Type, "")
	if resourceType != "STAFF" && resourceType != "ROOM" && resourceType != "EQUIPMENT" {
		return aesthetic.Resource{}, aesthetic.ErrInvalidInput
	}
	if input.AestheticStoreID <= 0 || (resourceType == "STAFF" && (input.ExternalUserID <= 0 || input.DepartmentID <= 0)) {
		return aesthetic.Resource{}, aesthetic.ErrInvalidInput
	}
	status := normalizeStatus(input.Status, "ACTIVE")
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Resource{}, err
	}
	defer tx.Rollback()
	if err := ensureActiveStore(ctx, tx, actor.ProjectID, input.AestheticStoreID); err != nil {
		return aesthetic.Resource{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO resources(project_id,resource_code,resource_type,resource_name,slot_minutes,external_user_id,department_id,aesthetic_store_id,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.ResourceCode, resourceType, input.Name, input.SlotMinutes, input.ExternalUserID, input.DepartmentID, input.AestheticStoreID, status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.Resource{}, aesthetic.ErrConflict
		}
		return aesthetic.Resource{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.Resource{ID: id, ProjectID: actor.ProjectID, ResourceCode: input.ResourceCode, Type: resourceType, Name: input.Name, SlotMinutes: input.SlotMinutes, ExternalUserID: input.ExternalUserID, DepartmentID: input.DepartmentID, AestheticStoreID: input.AestheticStoreID, Status: status, Version: 1, CreatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "resource", id, "created", nil, value); err != nil {
		return aesthetic.Resource{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Resource{}, err
	}
	return value, nil
}

func nullString(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}
