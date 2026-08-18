package aestheticstore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"emis-unified-go/internal/aesthetic"
)

func generatedWorkforceCode(prefix string) (string, error) {
	buffer := make([]byte, 6)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return prefix + "-" + strings.ToUpper(hex.EncodeToString(buffer)), nil
}

func (s *Store) CreateOrganization(ctx context.Context, actor aesthetic.Actor, input aesthetic.OrganizationInput) (aesthetic.Organization, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.Organization{}, err
	}
	if err := aesthetic.ValidateOrganization(input); err != nil {
		return aesthetic.Organization{}, err
	}
	input.OrganizationType = normalizeStatus(input.OrganizationType, "")
	input.Status = normalizeStatus(input.Status, aesthetic.StoreStatusActive)
	code, err := generatedWorkforceCode("ORG")
	if err != nil {
		return aesthetic.Organization{}, err
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.Organization{}, err
	}
	defer tx.Rollback()
	if err := validateOrganizationParent(ctx, tx, actor.ProjectID, 0, input.ParentOrganizationID); err != nil {
		return aesthetic.Organization{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO aesthetic_organizations(project_id,parent_organization_id,organization_code,organization_name,organization_type,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, nullableID(input.ParentOrganizationID), code, strings.TrimSpace(input.OrganizationName), input.OrganizationType, input.Status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.Organization{}, aesthetic.ErrConflict
		}
		return aesthetic.Organization{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.Organization{ID: id, ProjectID: actor.ProjectID, ParentOrganizationID: input.ParentOrganizationID, OrganizationCode: code, OrganizationName: strings.TrimSpace(input.OrganizationName), OrganizationType: input.OrganizationType, Status: input.Status, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "aesthetic_organization", id, "created", nil, value); err != nil {
		return aesthetic.Organization{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Organization{}, err
	}
	return value, nil
}

func (s *Store) UpdateOrganization(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.OrganizationInput) (aesthetic.Organization, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.Organization{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateOrganization(input); err != nil {
		return aesthetic.Organization{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.Organization{}, err
	}
	defer tx.Rollback()
	before, err := lockedOrganization(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return aesthetic.Organization{}, err
	}
	if before.Version != version {
		return aesthetic.Organization{}, aesthetic.ErrVersionConflict
	}
	if err := validateOrganizationParent(ctx, tx, actor.ProjectID, id, input.ParentOrganizationID); err != nil {
		return aesthetic.Organization{}, err
	}
	input.OrganizationType = normalizeStatus(input.OrganizationType, "")
	input.Status = normalizeStatus(input.Status, before.Status)
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE aesthetic_organizations SET parent_organization_id=?,organization_name=?,organization_type=?,status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND organization_id=? AND version=?`, nullableID(input.ParentOrganizationID), strings.TrimSpace(input.OrganizationName), input.OrganizationType, input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		return aesthetic.Organization{}, err
	}
	after := before
	after.ParentOrganizationID, after.OrganizationName, after.OrganizationType, after.Status, after.Version, after.UpdatedAt = input.ParentOrganizationID, strings.TrimSpace(input.OrganizationName), input.OrganizationType, input.Status, version+1, now
	if err := s.writeChange(ctx, tx, actor, "aesthetic_organization", id, "updated", before, after); err != nil {
		return aesthetic.Organization{}, err
	}
	if err := tx.Commit(); err != nil {
		return aesthetic.Organization{}, err
	}
	return after, nil
}

func lockedOrganization(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.Organization, error) {
	var value aesthetic.Organization
	err := tx.QueryRowContext(ctx, `SELECT organization_id,project_id,COALESCE(parent_organization_id,0),organization_code,organization_name,organization_type,status,version,created_at,updated_at FROM aesthetic_organizations WHERE project_id=? AND organization_id=? FOR UPDATE`, projectID, id).Scan(&value.ID, &value.ProjectID, &value.ParentOrganizationID, &value.OrganizationCode, &value.OrganizationName, &value.OrganizationType, &value.Status, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return value, aesthetic.ErrNotFound
	}
	return value, err
}

func validateOrganizationParent(ctx context.Context, tx *sql.Tx, projectID, organizationID, parentID int64) error {
	if parentID == 0 {
		return nil
	}
	if parentID == organizationID {
		return aesthetic.ErrInvalidInput
	}
	seen := map[int64]bool{organizationID: true}
	current := parentID
	for current > 0 {
		if seen[current] {
			return aesthetic.ErrInvalidInput
		}
		seen[current] = true
		var next int64
		var status string
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(parent_organization_id,0),status FROM aesthetic_organizations WHERE project_id=? AND organization_id=? FOR UPDATE`, projectID, current).Scan(&next, &status)
		if errors.Is(err, sql.ErrNoRows) {
			return aesthetic.ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != aesthetic.StoreStatusActive {
			return aesthetic.ErrInvalidTransition
		}
		current = next
	}
	return nil
}

func (s *Store) CreateAestheticDepartment(ctx context.Context, actor aesthetic.Actor, input aesthetic.AestheticDepartmentInput) (aesthetic.AestheticDepartment, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.AestheticDepartment{}, err
	}
	if err := aesthetic.ValidateAestheticDepartment(input); err != nil {
		return aesthetic.AestheticDepartment{}, err
	}
	input.DepartmentType = normalizeStatus(input.DepartmentType, "")
	input.Status = normalizeStatus(input.Status, aesthetic.StoreStatusActive)
	code, err := generatedWorkforceCode("DEP")
	if err != nil {
		return aesthetic.AestheticDepartment{}, err
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.AestheticDepartment{}, err
	}
	defer tx.Rollback()
	if err := ensureDepartmentContainer(ctx, tx, actor.ProjectID, input, true); err != nil {
		return aesthetic.AestheticDepartment{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `INSERT INTO aesthetic_departments(project_id,organization_id,aesthetic_store_id,parent_department_id,department_code,department_name,department_type,platform_department_id,status,version,created_by,updated_by,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.OrganizationID, input.AestheticStoreID, nullableID(input.ParentDepartmentID), code, strings.TrimSpace(input.DepartmentName), input.DepartmentType, input.PlatformDepartmentID, input.Status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.AestheticDepartment{}, aesthetic.ErrConflict
		}
		return aesthetic.AestheticDepartment{}, err
	}
	id, _ := result.LastInsertId()
	value := aesthetic.AestheticDepartment{ID: id, ProjectID: actor.ProjectID, OrganizationID: input.OrganizationID, AestheticStoreID: input.AestheticStoreID, ParentDepartmentID: input.ParentDepartmentID, DepartmentCode: code, DepartmentName: strings.TrimSpace(input.DepartmentName), DepartmentType: input.DepartmentType, PlatformDepartmentID: input.PlatformDepartmentID, Status: input.Status, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "aesthetic_department", id, "created", nil, value); err != nil {
		return value, err
	}
	if err := tx.Commit(); err != nil {
		return value, err
	}
	return value, nil
}

func (s *Store) UpdateAestheticDepartment(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.AestheticDepartmentInput) (aesthetic.AestheticDepartment, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.AestheticDepartment{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateAestheticDepartment(input); err != nil {
		return aesthetic.AestheticDepartment{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.AestheticDepartment{}, err
	}
	defer tx.Rollback()
	before, err := lockedDepartment(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return before, err
	}
	if before.Version != version {
		return before, aesthetic.ErrVersionConflict
	}
	if input.OrganizationID != before.OrganizationID || input.AestheticStoreID != before.AestheticStoreID || input.ParentDepartmentID == id {
		return before, aesthetic.ErrInvalidInput
	}
	if err := ensureDepartmentContainer(ctx, tx, actor.ProjectID, input, false); err != nil {
		return before, err
	}
	if err := validateDepartmentParentChain(ctx, tx, actor.ProjectID, id, input.ParentDepartmentID); err != nil {
		return before, err
	}
	input.DepartmentType = normalizeStatus(input.DepartmentType, "")
	input.Status = normalizeStatus(input.Status, before.Status)
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE aesthetic_departments SET parent_department_id=?,department_name=?,department_type=?,platform_department_id=?,status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND aesthetic_department_id=? AND version=?`, nullableID(input.ParentDepartmentID), strings.TrimSpace(input.DepartmentName), input.DepartmentType, input.PlatformDepartmentID, input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		return before, err
	}
	after := before
	after.ParentDepartmentID = input.ParentDepartmentID
	after.DepartmentName = strings.TrimSpace(input.DepartmentName)
	after.DepartmentType = input.DepartmentType
	after.PlatformDepartmentID = input.PlatformDepartmentID
	after.Status = input.Status
	after.Version++
	after.UpdatedAt = now
	if err := s.writeChange(ctx, tx, actor, "aesthetic_department", id, "updated", before, after); err != nil {
		return after, err
	}
	if err := tx.Commit(); err != nil {
		return after, err
	}
	return after, nil
}

func lockedDepartment(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.AestheticDepartment, error) {
	var v aesthetic.AestheticDepartment
	err := tx.QueryRowContext(ctx, `SELECT aesthetic_department_id,project_id,organization_id,aesthetic_store_id,COALESCE(parent_department_id,0),department_code,department_name,department_type,platform_department_id,status,version,created_at,updated_at FROM aesthetic_departments WHERE project_id=? AND aesthetic_department_id=? FOR UPDATE`, projectID, id).Scan(&v.ID, &v.ProjectID, &v.OrganizationID, &v.AestheticStoreID, &v.ParentDepartmentID, &v.DepartmentCode, &v.DepartmentName, &v.DepartmentType, &v.PlatformDepartmentID, &v.Status, &v.Version, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return v, aesthetic.ErrNotFound
	}
	return v, err
}

func ensureDepartmentContainer(ctx context.Context, tx *sql.Tx, projectID int64, input aesthetic.AestheticDepartmentInput, active bool) error {
	var id int64
	query := `SELECT aesthetic_store_id FROM aesthetic_stores WHERE project_id=? AND aesthetic_store_id=? AND organization_id=? AND deleted_at IS NULL`
	if active {
		query += " AND status='ACTIVE'"
	}
	query += " FOR UPDATE"
	if err := tx.QueryRowContext(ctx, query, projectID, input.AestheticStoreID, input.OrganizationID).Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	} else if err != nil {
		return err
	}
	if input.ParentDepartmentID == 0 {
		return nil
	}
	query = `SELECT aesthetic_department_id FROM aesthetic_departments WHERE project_id=? AND aesthetic_department_id=? AND aesthetic_store_id=? AND organization_id=?`
	if active {
		query += " AND status='ACTIVE'"
	}
	query += " FOR UPDATE"
	if err := tx.QueryRowContext(ctx, query, projectID, input.ParentDepartmentID, input.AestheticStoreID, input.OrganizationID).Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	} else {
		return err
	}
}

func validateDepartmentParentChain(ctx context.Context, tx *sql.Tx, projectID, id, parentID int64) error {
	seen := map[int64]bool{id: true}
	current := parentID
	for current > 0 {
		if seen[current] {
			return aesthetic.ErrInvalidInput
		}
		seen[current] = true
		var next int64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(parent_department_id,0) FROM aesthetic_departments WHERE project_id=? AND aesthetic_department_id=? FOR UPDATE`, projectID, current).Scan(&next); errors.Is(err, sql.ErrNoRows) {
			return aesthetic.ErrNotFound
		} else if err != nil {
			return err
		}
		current = next
	}
	return nil
}

func (s *Store) CreateAestheticEmployee(ctx context.Context, actor aesthetic.Actor, input aesthetic.AestheticEmployeeInput) (aesthetic.AestheticEmployee, error) {
	if err := validateActor(actor); err != nil {
		return aesthetic.AestheticEmployee{}, err
	}
	if err := aesthetic.ValidateAestheticEmployee(input); err != nil {
		return aesthetic.AestheticEmployee{}, err
	}
	input.PositionType = normalizeStatus(input.PositionType, "")
	input.Status = normalizeStatus(input.Status, aesthetic.EmployeeStatusActive)
	code, err := generatedWorkforceCode("EMP")
	if err != nil {
		return aesthetic.AestheticEmployee{}, err
	}
	tx, err := s.begin(ctx, sql.LevelReadCommitted)
	if err != nil {
		return aesthetic.AestheticEmployee{}, err
	}
	defer tx.Rollback()
	if err := ensureEmployeeDepartment(ctx, tx, actor.ProjectID, input, true); err != nil {
		return aesthetic.AestheticEmployee{}, err
	}
	now := s.now()
	result, err := tx.ExecContext(ctx, `INSERT INTO aesthetic_employees(project_id,organization_id,aesthetic_store_id,aesthetic_department_id,platform_user_id,employee_no,employee_name,position_type,status,version,created_by,updated_by,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,1,?,?,?,?)`, actor.ProjectID, input.OrganizationID, input.AestheticStoreID, input.AestheticDepartmentID, input.PlatformUserID, code, strings.TrimSpace(input.EmployeeName), input.PositionType, input.Status, actor.UserID, actor.UserID, now, now)
	if err != nil {
		if isDuplicate(err) {
			return aesthetic.AestheticEmployee{}, aesthetic.ErrConflict
		}
		return aesthetic.AestheticEmployee{}, err
	}
	id, _ := result.LastInsertId()
	v := aesthetic.AestheticEmployee{ID: id, ProjectID: actor.ProjectID, OrganizationID: input.OrganizationID, AestheticStoreID: input.AestheticStoreID, AestheticDepartmentID: input.AestheticDepartmentID, PlatformUserID: input.PlatformUserID, EmployeeNo: code, EmployeeName: strings.TrimSpace(input.EmployeeName), PositionType: input.PositionType, Status: input.Status, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.writeChange(ctx, tx, actor, "aesthetic_employee", id, "created", nil, v); err != nil {
		return v, err
	}
	if err := tx.Commit(); err != nil {
		return v, err
	}
	return v, nil
}

func (s *Store) UpdateAestheticEmployee(ctx context.Context, actor aesthetic.Actor, id, version int64, input aesthetic.AestheticEmployeeInput) (aesthetic.AestheticEmployee, error) {
	if err := validateActor(actor); err != nil || id <= 0 || version <= 0 {
		return aesthetic.AestheticEmployee{}, aesthetic.ErrInvalidInput
	}
	if err := aesthetic.ValidateAestheticEmployee(input); err != nil {
		return aesthetic.AestheticEmployee{}, err
	}
	tx, err := s.begin(ctx, sql.LevelSerializable)
	if err != nil {
		return aesthetic.AestheticEmployee{}, err
	}
	defer tx.Rollback()
	before, err := lockedEmployee(ctx, tx, actor.ProjectID, id)
	if err != nil {
		return before, err
	}
	if before.Version != version {
		return before, aesthetic.ErrVersionConflict
	}
	if input.OrganizationID != before.OrganizationID || input.AestheticStoreID != before.AestheticStoreID {
		return before, aesthetic.ErrInvalidInput
	}
	if err := ensureEmployeeDepartment(ctx, tx, actor.ProjectID, input, input.Status == "" || strings.EqualFold(input.Status, aesthetic.EmployeeStatusActive)); err != nil {
		return before, err
	}
	input.PositionType = normalizeStatus(input.PositionType, "")
	input.Status = normalizeStatus(input.Status, before.Status)
	now := s.now()
	if err := rowsAffectedOne(tx.ExecContext(ctx, `UPDATE aesthetic_employees SET aesthetic_department_id=?,platform_user_id=?,employee_name=?,position_type=?,status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND aesthetic_employee_id=? AND version=?`, input.AestheticDepartmentID, input.PlatformUserID, strings.TrimSpace(input.EmployeeName), input.PositionType, input.Status, actor.UserID, now, actor.ProjectID, id, version)); err != nil {
		if isDuplicate(err) {
			return before, aesthetic.ErrConflict
		}
		return before, err
	}
	after := before
	after.AestheticDepartmentID = input.AestheticDepartmentID
	after.PlatformUserID = input.PlatformUserID
	after.EmployeeName = strings.TrimSpace(input.EmployeeName)
	after.PositionType = input.PositionType
	after.Status = input.Status
	after.Version++
	after.UpdatedAt = now
	if err := s.writeChange(ctx, tx, actor, "aesthetic_employee", id, "updated", before, after); err != nil {
		return after, err
	}
	if err := tx.Commit(); err != nil {
		return after, err
	}
	return after, nil
}

func lockedEmployee(ctx context.Context, tx *sql.Tx, projectID, id int64) (aesthetic.AestheticEmployee, error) {
	var v aesthetic.AestheticEmployee
	err := tx.QueryRowContext(ctx, `SELECT aesthetic_employee_id,project_id,organization_id,aesthetic_store_id,aesthetic_department_id,platform_user_id,employee_no,employee_name,position_type,status,version,created_at,updated_at FROM aesthetic_employees WHERE project_id=? AND aesthetic_employee_id=? FOR UPDATE`, projectID, id).Scan(&v.ID, &v.ProjectID, &v.OrganizationID, &v.AestheticStoreID, &v.AestheticDepartmentID, &v.PlatformUserID, &v.EmployeeNo, &v.EmployeeName, &v.PositionType, &v.Status, &v.Version, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return v, aesthetic.ErrNotFound
	}
	return v, err
}

func ensureEmployeeDepartment(ctx context.Context, tx *sql.Tx, projectID int64, input aesthetic.AestheticEmployeeInput, active bool) error {
	var id int64
	q := `SELECT aesthetic_department_id FROM aesthetic_departments WHERE project_id=? AND aesthetic_department_id=? AND aesthetic_store_id=? AND organization_id=?`
	if active {
		q += " AND status='ACTIVE'"
	}
	q += " FOR UPDATE"
	err := tx.QueryRowContext(ctx, q, projectID, input.AestheticDepartmentID, input.AestheticStoreID, input.OrganizationID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return aesthetic.ErrNotFound
	}
	return err
}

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
