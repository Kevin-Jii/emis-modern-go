// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：registrations.go
// 功能说明：负责登记相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package registrationstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/campusctx"
	"emis-unified-go/internal/model"
	registrationapp "emis-unified-go/internal/registration"
	"emis-unified-go/internal/storehelper"
	"errors"
	"fmt"
	"strings"
)

var _ registrationapp.Repository = (*Store)(nil)

const registrationBaseSelect = `
r.registration_id, r.project_id, r.registration_type, r.patient_name,
	r.identity_number, r.visit_card, r.medical_record_no, r.sex_code,
	COALESCE(DATE_FORMAT(r.birth_date, '%Y-%m-%d'), ''), r.age, r.age_unit,
	r.phone, r.current_address, r.household_address,
	DATE_FORMAT(r.registered_at, '%Y-%m-%d %H:%i:%s'),
	r.registered_by_user_id, r.registered_by_name, r.department_id,
	r.owner_user_id, r.status, r.version, r.remark,
	DATE_FORMAT(r.created_at, '%Y-%m-%d %H:%i:%s'),
	DATE_FORMAT(r.updated_at, '%Y-%m-%d %H:%i:%s')`

type registrationScanner interface {
	Scan(dest ...any) error
}

type registrationStoreSpec struct {
	resource      string
	from          string
	detailColumns string
	scan          func(registrationScanner) (any, error)
	filters       func(model.RegistrationListQuery) ([]string, []any)
}

// ListRegistrations 查询登记，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListRegistrations(ctx context.Context, resource string, projectID int64, user model.User, query model.RegistrationListQuery) (model.RegistrationPage, error) {
	spec, ok := registrationSpec(resource)
	if !ok {
		return model.RegistrationPage{}, fmt.Errorf("unsupported registration resource %q", resource)
	}
	normalizeRegistrationPage(&query)
	where, args := registrationWhere(user, projectID, spec.resource, query)
	if spec.filters != nil {
		filters, filterArgs := spec.filters(query)
		where = append(where, filters...)
		args = append(args, filterArgs...)
	}
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "registration_records", "r", campusID, narrowing, &where, &args)
	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+spec.from+" WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.RegistrationPage{}, err
	}
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+registrationBaseSelect+spec.detailColumns+" FROM "+spec.from+" WHERE "+whereSQL+" ORDER BY r.registered_at DESC, r.registration_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.RegistrationPage{}, err
	}
	defer rows.Close()
	result := make([]any, 0)
	for rows.Next() {
		item, scanErr := spec.scan(rows)
		if scanErr != nil {
			return model.RegistrationPage{}, scanErr
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return model.RegistrationPage{}, err
	}
	return model.RegistrationPage{Rows: result, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// GetRegistration 读取登记，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetRegistration(ctx context.Context, resource string, projectID, registrationID int64, user model.User) (any, error) {
	spec, ok := registrationSpec(resource)
	if !ok {
		return nil, fmt.Errorf("unsupported registration resource %q", resource)
	}
	row := s.db.QueryRowContext(ctx, "SELECT "+registrationBaseSelect+spec.detailColumns+" FROM "+spec.from+" WHERE r.project_id=? AND r.registration_type=? AND r.registration_id=?", projectID, resource, registrationID)
	item, err := spec.scan(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	base := registrationRecordFromValue(item)
	if base == nil || !authz.CanAccessRow(user, projectID, base.DepartmentID, base.OwnerUserID) {
		return nil, ErrNotFound
	}
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	if err := campusctx.EnsureVisible(ctx, s.db, ErrNotFound, "registration_records", campusID, narrowing,
		"registration_id=? AND project_id=?", registrationID, projectID); err != nil {
		return nil, err
	}
	return item, nil
}

// CreateRegistration 创建登记，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateRegistration(ctx context.Context, resource string, user model.User, value any) (any, error) {
	return s.CreateRegistrationAudited(ctx, resource, user, value, registrationapp.AuditEvent{})
}

// CreateRegistrationAudited 创建登记；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreateRegistrationAudited(ctx context.Context, resource string, user model.User, value any, event registrationapp.AuditEvent) (any, error) {
	base := registrationRecordFromValue(value)
	if base == nil {
		return nil, fmt.Errorf("invalid registration payload")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	registrationID, err := insertRegistrationBase(ctx, tx, resource, user, base)
	if err != nil {
		return nil, err
	}
	if err := writeRegistrationDetails(ctx, tx, resource, registrationID, value); err != nil {
		return nil, err
	}
	if err := writeRegistrationAudit(ctx, tx, user, event); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetRegistration(ctx, resource, base.ProjectID, registrationID, user)
}

// UpdateRegistration 更新登记，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateRegistration(ctx context.Context, resource string, projectID, registrationID int64, user model.User, value any) (any, error) {
	return s.UpdateRegistrationAudited(ctx, resource, projectID, registrationID, user, value, registrationapp.AuditEvent{})
}

// UpdateRegistrationAudited 更新登记；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateRegistrationAudited(ctx context.Context, resource string, projectID, registrationID int64, user model.User, value any, event registrationapp.AuditEvent) (any, error) {
	base := registrationRecordFromValue(value)
	if base == nil {
		return nil, fmt.Errorf("invalid registration payload")
	}
	if err := s.requireRegistrationRow(ctx, resource, projectID, registrationID, user); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	base.ID, base.ProjectID, base.RegistrationType = registrationID, projectID, resource
	result, err := tx.ExecContext(ctx, `UPDATE registration_records SET patient_name=?, identity_number=?, visit_card=?, medical_record_no=?, sex_code=?, birth_date=?, age=?, age_unit=?, phone=?, current_address=?, household_address=?, registered_at=?, status=?, version=version+1, remark=? WHERE registration_id=? AND project_id=? AND registration_type=? AND version=?`,
		base.PatientName, base.IdentityNumber, base.VisitCard, base.MedicalRecordNo, base.SexCode,
		nullIfBlank(base.BirthDate), base.Age, base.AgeUnit, base.Phone, base.CurrentAddress,
		base.HouseholdAddress, base.RegisteredAt, registrationStatus(base.Status), base.Remark,
		registrationID, projectID, resource, base.Version)
	if err != nil {
		return nil, err
	}
	if affected, rowsErr := result.RowsAffected(); rowsErr != nil {
		return nil, rowsErr
	} else if affected == 0 {
		return nil, ErrConflict
	}
	if err := writeRegistrationDetails(ctx, tx, resource, registrationID, value); err != nil {
		return nil, err
	}
	if err := writeRegistrationAudit(ctx, tx, user, event); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetRegistration(ctx, resource, projectID, registrationID, user)
}

// DeleteRegistration 删除登记，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteRegistration(ctx context.Context, resource string, projectID, registrationID int64, user model.User) error {
	return s.DeleteRegistrationAudited(ctx, resource, projectID, registrationID, user, registrationapp.AuditEvent{})
}

// DeleteRegistrationAudited 删除登记；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeleteRegistrationAudited(ctx context.Context, resource string, projectID, registrationID int64, user model.User, event registrationapp.AuditEvent) error {
	if err := s.requireRegistrationRow(ctx, resource, projectID, registrationID, user); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `DELETE FROM registration_records WHERE registration_id=? AND project_id=? AND registration_type=?`, registrationID, projectID, resource)
	if err != nil {
		return err
	}
	if err := storehelper.ExpectAffected(result); err != nil {
		return err
	}
	if err := writeRegistrationAudit(ctx, tx, user, event); err != nil {
		return err
	}
	return tx.Commit()
}
