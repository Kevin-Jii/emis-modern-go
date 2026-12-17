package aestheticstore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"emis-unified-go/internal/aesthetic"
	"encoding/hex"
	"errors"
	"strings"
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
