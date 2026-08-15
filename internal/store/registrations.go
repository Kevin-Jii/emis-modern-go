// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：registrations.go
// 功能说明：负责登记相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/model"
	registrationapp "emis-unified-go/internal/registration"
)

var ErrAccessDenied = domainerr.ErrAccessDenied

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
	if err := expectAffected(result); err != nil {
		return err
	}
	if err := writeRegistrationAudit(ctx, tx, user, event); err != nil {
		return err
	}
	return tx.Commit()
}

// ListDogVaccinations 查询犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDogVaccinations(ctx context.Context, projectID int64, user model.User, query model.RegistrationListQuery) (model.RegistrationPage, error) {
	normalizeRegistrationPage(&query)
	where := []string{"v.project_id=?", "r.registration_type=?"}
	args := []any{projectID, model.RegistrationDogInjury}
	if scope, scopeArgs := registrationScope(user, projectID, "v"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if query.DogInjuryID > 0 {
		where = append(where, "v.dog_injury_id=?")
		args = append(args, query.DogInjuryID)
	}
	if query.StartDate != "" {
		where = append(where, "v.vaccination_date>=?")
		args = append(args, query.StartDate)
	}
	if query.EndDate != "" {
		where = append(where, "v.vaccination_date<=?")
		args = append(args, query.EndDate)
	}
	if query.PatientName != "" {
		where = append(where, "r.patient_name LIKE ?")
		args = append(args, "%"+query.PatientName+"%")
	}
	if query.Condition != "" {
		where = append(where, "(r.patient_name LIKE ? OR v.vaccine_batch_number LIKE ?)")
		value := "%" + query.Condition + "%"
		args = append(args, value, value)
	}
	if query.VaccineType != "" {
		where = append(where, "v.vaccine_type=?")
		args = append(args, query.VaccineType)
	}
	if query.VaccineBatchNumber != "" {
		where = append(where, "v.vaccine_batch_number LIKE ?")
		args = append(args, "%"+query.VaccineBatchNumber+"%")
	}
	from := `dog_vaccinations v JOIN registration_records r ON r.registration_id=v.dog_injury_id AND r.project_id=v.project_id JOIN dog_injury_details d ON d.registration_id=r.registration_id`
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+from+" WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return model.RegistrationPage{}, err
	}
	listArgs := append(append([]any{}, args...), query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, "SELECT "+dogVaccinationSelect+" FROM "+from+" WHERE "+whereSQL+" ORDER BY v.vaccination_date DESC, v.vaccination_id DESC LIMIT ? OFFSET ?", listArgs...)
	if err != nil {
		return model.RegistrationPage{}, err
	}
	defer rows.Close()
	result := make([]any, 0)
	for rows.Next() {
		item, scanErr := scanDogVaccination(rows)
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

// GetDogVaccination 读取犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetDogVaccination(ctx context.Context, projectID, vaccinationID int64, user model.User) (model.DogVaccination, error) {
	from := `dog_vaccinations v JOIN registration_records r ON r.registration_id=v.dog_injury_id AND r.project_id=v.project_id JOIN dog_injury_details d ON d.registration_id=r.registration_id`
	item, err := scanDogVaccination(s.db.QueryRowContext(ctx, "SELECT "+dogVaccinationSelect+" FROM "+from+" WHERE v.project_id=? AND v.vaccination_id=? AND r.registration_type=?", projectID, vaccinationID, model.RegistrationDogInjury))
	if errors.Is(err, sql.ErrNoRows) {
		return model.DogVaccination{}, ErrNotFound
	}
	if err != nil {
		return model.DogVaccination{}, err
	}
	if !authz.CanAccessRow(user, projectID, item.DepartmentID, item.OwnerUserID) {
		return model.DogVaccination{}, ErrNotFound
	}
	return item, nil
}

// CreateDogVaccination 创建犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateDogVaccination(ctx context.Context, projectID int64, user model.User, value model.DogVaccination) (model.DogVaccination, error) {
	return s.CreateDogVaccinationAudited(ctx, projectID, user, value, registrationapp.AuditEvent{})
}

// CreateDogVaccinationAudited 创建犬伤注射；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreateDogVaccinationAudited(ctx context.Context, projectID int64, user model.User, value model.DogVaccination, event registrationapp.AuditEvent) (model.DogVaccination, error) {
	created, err := s.CreateDogVaccinationsAudited(ctx, projectID, user, []model.DogVaccination{value}, event)
	if err != nil {
		return model.DogVaccination{}, err
	}
	return created[0], nil
}

// CreateDogVaccinations 创建犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateDogVaccinations(ctx context.Context, projectID int64, user model.User, values []model.DogVaccination) ([]model.DogVaccination, error) {
	return s.CreateDogVaccinationsAudited(ctx, projectID, user, values, registrationapp.AuditEvent{})
}

// CreateDogVaccinationsAudited 创建犬伤注射；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreateDogVaccinationsAudited(ctx context.Context, projectID int64, user model.User, values []model.DogVaccination, event registrationapp.AuditEvent) ([]model.DogVaccination, error) {
	if len(values) == 0 || len(values) > 3 {
		return nil, fmt.Errorf("vaccination batch size must be between 1 and 3")
	}
	dogInjuryID := values[0].DogInjuryID
	if err := s.requireRegistrationRow(ctx, model.RegistrationDogInjury, projectID, dogInjuryID, user); err != nil {
		return nil, err
	}
	departmentID, err := projectDepartmentID(ctx, s.db, projectID, user.DeptID)
	if err != nil {
		return nil, err
	}
	if !authz.CanAccessRow(user, projectID, departmentID, user.ID) {
		return nil, ErrAccessDenied
	}
	for _, value := range values {
		if value.DogInjuryID != dogInjuryID {
			return nil, fmt.Errorf("all vaccinations must belong to the same dog injury")
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		result, execErr := tx.ExecContext(ctx, `INSERT INTO dog_vaccinations(project_id, dog_injury_id, vaccination_date, vaccine_type, vaccine_batch_number, nurse_name, department_id, owner_user_id) VALUES(?,?,?,?,?,?,?,?)`,
			projectID, dogInjuryID, value.VaccinationDate, value.VaccineType,
			value.VaccineBatchNumber, value.NurseName, departmentID, user.ID)
		if execErr != nil {
			return nil, execErr
		}
		id, idErr := result.LastInsertId()
		if idErr != nil {
			return nil, idErr
		}
		ids = append(ids, id)
	}
	if err := writeRegistrationAudit(ctx, tx, user, event); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	created := make([]model.DogVaccination, 0, len(ids))
	for _, id := range ids {
		value, getErr := s.GetDogVaccination(ctx, projectID, id, user)
		if getErr != nil {
			return nil, getErr
		}
		created = append(created, value)
	}
	return created, nil
}

// UpdateDogVaccination 更新犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateDogVaccination(ctx context.Context, projectID, vaccinationID int64, user model.User, value model.DogVaccination) (model.DogVaccination, error) {
	return s.UpdateDogVaccinationAudited(ctx, projectID, vaccinationID, user, value, registrationapp.AuditEvent{})
}

// UpdateDogVaccinationAudited 更新犬伤注射；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) UpdateDogVaccinationAudited(ctx context.Context, projectID, vaccinationID int64, user model.User, value model.DogVaccination, event registrationapp.AuditEvent) (model.DogVaccination, error) {
	current, err := s.GetDogVaccination(ctx, projectID, vaccinationID, user)
	if err != nil {
		return model.DogVaccination{}, err
	}
	dogInjuryID := value.DogInjuryID
	if dogInjuryID == 0 {
		dogInjuryID = current.DogInjuryID
	}
	if err := s.requireRegistrationRow(ctx, model.RegistrationDogInjury, projectID, dogInjuryID, user); err != nil {
		return model.DogVaccination{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.DogVaccination{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE dog_vaccinations SET dog_injury_id=?, vaccination_date=?, vaccine_type=?, vaccine_batch_number=?, nurse_name=?, version=version+1 WHERE vaccination_id=? AND project_id=? AND version=?`,
		dogInjuryID, value.VaccinationDate, value.VaccineType, value.VaccineBatchNumber,
		value.NurseName, vaccinationID, projectID, value.Version)
	if err != nil {
		return model.DogVaccination{}, err
	}
	if affected, rowsErr := result.RowsAffected(); rowsErr != nil {
		return model.DogVaccination{}, rowsErr
	} else if affected == 0 {
		return model.DogVaccination{}, ErrConflict
	}
	if err := writeRegistrationAudit(ctx, tx, user, event); err != nil {
		return model.DogVaccination{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.DogVaccination{}, err
	}
	return s.GetDogVaccination(ctx, projectID, vaccinationID, user)
}

// DeleteDogVaccination 删除犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteDogVaccination(ctx context.Context, projectID, vaccinationID int64, user model.User) error {
	return s.DeleteDogVaccinationAudited(ctx, projectID, vaccinationID, user, registrationapp.AuditEvent{})
}

// DeleteDogVaccinationAudited 删除犬伤注射；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeleteDogVaccinationAudited(ctx context.Context, projectID, vaccinationID int64, user model.User, event registrationapp.AuditEvent) error {
	if _, err := s.GetDogVaccination(ctx, projectID, vaccinationID, user); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `DELETE FROM dog_vaccinations WHERE vaccination_id=? AND project_id=?`, vaccinationID, projectID)
	if err != nil {
		return err
	}
	if err := expectAffected(result); err != nil {
		return err
	}
	if err := writeRegistrationAudit(ctx, tx, user, event); err != nil {
		return err
	}
	return tx.Commit()
}

// GetEpidemiologySurvey 先校验发热登记的数据访问权，再读取并拆分关联的流行病学调查症状编码。
func (s *Store) GetEpidemiologySurvey(ctx context.Context, projectID, feverID int64, user model.User) (model.EpidemiologySurvey, error) {
	if err := s.requireRegistrationRow(ctx, model.RegistrationFever, projectID, feverID, user); err != nil {
		return model.EpidemiologySurvey{}, err
	}
	row := s.db.QueryRowContext(ctx, `SELECT fever_registration_id, patient_name, temperature, phone, current_address, household_address, domestic_risk_travel, overseas_travel, risk_area_contact, infected_person_contact, cluster_case, cohabitant_case, cold_chain_food_worker, observation_site_worker, covid_care_worker, border_contact_worker, community_health_monitoring, recent_covid_symptoms, patient_signature, COALESCE(DATE_FORMAT(patient_signed_at, '%Y-%m-%d %H:%i:%s'), ''), clinician_signature, COALESCE(DATE_FORMAT(clinician_signed_at, '%Y-%m-%d %H:%i:%s'), ''), version, DATE_FORMAT(created_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM epidemiology_surveys WHERE fever_registration_id=?`, feverID)
	var value model.EpidemiologySurvey
	var symptoms string
	err := row.Scan(&value.FeverRegistrationID, &value.PatientName, &value.Temperature,
		&value.Phone, &value.CurrentAddress, &value.HouseholdAddress,
		&value.DomesticRiskTravel, &value.OverseasTravel, &value.RiskAreaContact,
		&value.InfectedPersonContact, &value.ClusterCase, &value.CohabitantCase,
		&value.ColdChainFoodWorker, &value.ObservationSiteWorker, &value.COVIDCareWorker,
		&value.BorderContactWorker, &value.CommunityHealthMonitoring, &symptoms,
		&value.PatientSignature, &value.PatientSignedAt, &value.ClinicianSignature,
		&value.ClinicianSignedAt, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.EpidemiologySurvey{}, ErrNotFound
	}
	value.RecentCOVIDSymptoms = splitCodes(symptoms)
	return value, err
}

// PutEpidemiologySurvey 使用空审计事件保存流行病学调查，供不需要审计元数据的内部调用复用。
func (s *Store) PutEpidemiologySurvey(ctx context.Context, projectID, feverID int64, user model.User, value model.EpidemiologySurvey) (model.EpidemiologySurvey, error) {
	return s.PutEpidemiologySurveyAudited(ctx, projectID, feverID, user, value, registrationapp.AuditEvent{})
}

// PutEpidemiologySurveyAudited 校验发热登记访问权并按版本新增或更新调查；业务写入与审计记录同事务提交，任一步失败都会回滚。
func (s *Store) PutEpidemiologySurveyAudited(ctx context.Context, projectID, feverID int64, user model.User, value model.EpidemiologySurvey, event registrationapp.AuditEvent) (model.EpidemiologySurvey, error) {
	if err := s.requireRegistrationRow(ctx, model.RegistrationFever, projectID, feverID, user); err != nil {
		return model.EpidemiologySurvey{}, err
	}
	current, currentErr := s.GetEpidemiologySurvey(ctx, projectID, feverID, user)
	if currentErr != nil && !errors.Is(currentErr, ErrNotFound) {
		return model.EpidemiologySurvey{}, currentErr
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.EpidemiologySurvey{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if errors.Is(currentErr, ErrNotFound) {
		_, err := tx.ExecContext(ctx, `INSERT INTO epidemiology_surveys(fever_registration_id, patient_name, temperature, phone, current_address, household_address, domestic_risk_travel, overseas_travel, risk_area_contact, infected_person_contact, cluster_case, cohabitant_case, cold_chain_food_worker, observation_site_worker, covid_care_worker, border_contact_worker, community_health_monitoring, recent_covid_symptoms, patient_signature, patient_signed_at, clinician_signature, clinician_signed_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			feverID, value.PatientName, value.Temperature, value.Phone, value.CurrentAddress,
			value.HouseholdAddress, value.DomesticRiskTravel, value.OverseasTravel,
			value.RiskAreaContact, value.InfectedPersonContact, value.ClusterCase,
			value.CohabitantCase, value.ColdChainFoodWorker, value.ObservationSiteWorker,
			value.COVIDCareWorker, value.BorderContactWorker, value.CommunityHealthMonitoring,
			joinCodes(value.RecentCOVIDSymptoms), value.PatientSignature,
			nullIfBlank(value.PatientSignedAt), value.ClinicianSignature,
			nullIfBlank(value.ClinicianSignedAt))
		if err != nil {
			return model.EpidemiologySurvey{}, err
		}
		if err := writeRegistrationAudit(ctx, tx, user, event); err != nil {
			return model.EpidemiologySurvey{}, err
		}
		if err := tx.Commit(); err != nil {
			return model.EpidemiologySurvey{}, err
		}
		return s.GetEpidemiologySurvey(ctx, projectID, feverID, user)
	}
	if value.Version == 0 || value.Version != current.Version {
		return model.EpidemiologySurvey{}, ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE epidemiology_surveys SET patient_name=?, temperature=?, phone=?, current_address=?, household_address=?, domestic_risk_travel=?, overseas_travel=?, risk_area_contact=?, infected_person_contact=?, cluster_case=?, cohabitant_case=?, cold_chain_food_worker=?, observation_site_worker=?, covid_care_worker=?, border_contact_worker=?, community_health_monitoring=?, recent_covid_symptoms=?, patient_signature=?, patient_signed_at=?, clinician_signature=?, clinician_signed_at=?, version=version+1 WHERE fever_registration_id=? AND version=?`,
		value.PatientName, value.Temperature, value.Phone, value.CurrentAddress,
		value.HouseholdAddress, value.DomesticRiskTravel, value.OverseasTravel,
		value.RiskAreaContact, value.InfectedPersonContact, value.ClusterCase,
		value.CohabitantCase, value.ColdChainFoodWorker, value.ObservationSiteWorker,
		value.COVIDCareWorker, value.BorderContactWorker, value.CommunityHealthMonitoring,
		joinCodes(value.RecentCOVIDSymptoms), value.PatientSignature,
		nullIfBlank(value.PatientSignedAt), value.ClinicianSignature,
		nullIfBlank(value.ClinicianSignedAt), feverID, value.Version)
	if err != nil {
		return model.EpidemiologySurvey{}, err
	}
	if affected, rowsErr := result.RowsAffected(); rowsErr != nil {
		return model.EpidemiologySurvey{}, rowsErr
	} else if affected == 0 {
		return model.EpidemiologySurvey{}, ErrConflict
	}
	if err := writeRegistrationAudit(ctx, tx, user, event); err != nil {
		return model.EpidemiologySurvey{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.EpidemiologySurvey{}, err
	}
	return s.GetEpidemiologySurvey(ctx, projectID, feverID, user)
}

// writeRegistrationAudit 写入登记审计，并保持调用方约定的输入、输出和错误边界。
func writeRegistrationAudit(ctx context.Context, executor sqlExecutor, user model.User, event registrationapp.AuditEvent) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return nil
	}
	detail, err := json.Marshal(map[string]string{"message": event.Detail})
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}

// registrationSpec 执行登记，并保持调用方约定的输入、输出和错误边界。
func registrationSpec(resource string) (registrationStoreSpec, bool) {
	switch resource {
	case model.RegistrationGeneral:
		return registrationStoreSpec{
			resource:      resource,
			from:          `registration_records r JOIN general_registration_details d ON d.registration_id=r.registration_id`,
			detailColumns: `, d.emergency_sequence, d.patient_source_id, d.temperature, d.pulse, d.respiratory_rate, d.systolic_pressure, d.diastolic_pressure, d.oxygen_saturation, d.symptoms, d.destination_code`,
			scan:          scanGeneralRegistration,
			filters:       func(query model.RegistrationListQuery) ([]string, []any) { return nil, nil },
		}, true
	case model.RegistrationDogInjury:
		return registrationStoreSpec{
			resource:      resource,
			from:          `registration_records r JOIN dog_injury_details d ON d.registration_id=r.registration_id`,
			detailColumns: `, DATE_FORMAT(d.work_date, '%Y-%m-%d'), DATE_FORMAT(d.hurt_date, '%Y-%m-%d'), d.hurt_site, d.hurt_animal_code, d.hurt_animal_other, d.hurt_location, d.profession_code, d.hurt_count_code, d.exposure_grade, d.wound_treatment_code, d.vaccine_required, d.immunoglobulin_needed, d.antiserum_needed, d.treatment_count, d.worker_name`,
			scan:          scanDogInjuryRegistration,
			filters: func(query model.RegistrationListQuery) ([]string, []any) {
				if query.TreatmentCount == "" {
					return nil, nil
				}
				return []string{"d.treatment_count=?"}, []any{query.TreatmentCount}
			},
		}, true
	case model.RegistrationFever:
		return registrationStoreSpec{
			resource:      resource,
			from:          `registration_records r JOIN fever_registration_details d ON d.registration_id=r.registration_id`,
			detailColumns: `, d.temperature, d.respiratory_symptoms, d.gastrointestinal_symptoms, d.other_symptoms, d.other_symptom_description, d.body_pain, d.similar_symptom_exposure, d.similar_case_contact, d.recent_travel_abroad, d.poultry_contact, d.suspected_infectious, d.triage_destination, d.other_triage_destination, d.precheck_employee_no, d.precheck_employee_name, d.visit_type, d.from_risk_area, d.health_code_color`,
			scan:          scanFeverRegistration,
			filters:       symptomFilters(true),
		}, true
	case model.RegistrationInfectious:
		return registrationStoreSpec{
			resource:      resource,
			from:          `registration_records r JOIN infectious_registration_details d ON d.registration_id=r.registration_id`,
			detailColumns: `, d.temperature, d.respiratory_symptoms, d.gastrointestinal_symptoms, d.other_symptoms, d.other_symptom_description, d.body_pain, d.similar_symptom_exposure, d.similar_case_contact, d.recent_travel_abroad, d.poultry_contact, d.suspected_infectious, d.triage_destination, d.other_triage_destination, d.precheck_employee_no, d.precheck_employee_name, d.occupation, d.workplace, d.vector_bite_exposure, d.mask_worn`,
			scan:          scanInfectiousRegistration,
			filters:       symptomFilters(false),
		}, true
	default:
		return registrationStoreSpec{}, false
	}
}

// symptomFilters 执行筛选，并保持调用方约定的输入、输出和错误边界。
func symptomFilters(includeVisitType bool) func(model.RegistrationListQuery) ([]string, []any) {
	return func(query model.RegistrationListQuery) ([]string, []any) {
		where := make([]string, 0, 2)
		args := make([]any, 0, 2)
		if query.TriageDestination != "" {
			where, args = append(where, "d.triage_destination=?"), append(args, query.TriageDestination)
		}
		if includeVisitType && query.VisitType != "" {
			where, args = append(where, "d.visit_type=?"), append(args, query.VisitType)
		}
		return where, args
	}
}

// registrationWhere 执行登记筛选条件，并保持调用方约定的输入、输出和错误边界。
func registrationWhere(user model.User, projectID int64, resource string, query model.RegistrationListQuery) ([]string, []any) {
	where := []string{"r.project_id=?", "r.registration_type=?"}
	args := []any{projectID, resource}
	if scope, scopeArgs := registrationScope(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	if query.StartDate != "" {
		where, args = append(where, "r.registered_at>=?"), append(args, query.StartDate)
	}
	if query.EndDate != "" {
		end := query.EndDate
		if len(end) == 10 {
			end += " 23:59:59"
		}
		where, args = append(where, "r.registered_at<=?"), append(args, end)
	}
	if query.PatientName != "" {
		where, args = append(where, "r.patient_name LIKE ?"), append(args, "%"+query.PatientName+"%")
	}
	if query.Condition != "" {
		value := "%" + query.Condition + "%"
		where = append(where, "(r.patient_name LIKE ? OR r.identity_number LIKE ? OR r.visit_card LIKE ? OR r.medical_record_no LIKE ?)")
		args = append(args, value, value, value, value)
	}
	return where, args
}

// registrationScope 执行登记数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func registrationScope(user model.User, projectID int64, alias string) (string, []any) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return "", nil
	}
	grants := user.ProjectDataScopes[projectID]
	if len(grants) == 0 {
		return "1=0", nil
	}
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	clauses := make([]string, 0)
	args := make([]any, 0)
	for _, grant := range grants {
		switch grant.Scope {
		case "ALL":
			return "", nil
		case "SELF":
			clauses, args = append(clauses, prefix+"owner_user_id=?"), append(args, user.ID)
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			if len(grant.DepartmentIDs) == 0 {
				continue
			}
			placeholders := make([]string, len(grant.DepartmentIDs))
			for index, departmentID := range grant.DepartmentIDs {
				placeholders[index] = "?"
				args = append(args, departmentID)
			}
			clauses = append(clauses, prefix+"department_id IN ("+strings.Join(placeholders, ",")+")")
		}
	}
	if len(clauses) == 0 {
		return "1=0", nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}

// normalizeRegistrationPage 归一化登记页面，并保持调用方约定的输入、输出和错误边界。
func normalizeRegistrationPage(query *model.RegistrationListQuery) {
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 {
		query.PageSize = 20
	}
	if query.PageSize > 100 {
		query.PageSize = 100
	}
}

// registrationBaseDestinations 执行登记基础，并保持调用方约定的输入、输出和错误边界。
func registrationBaseDestinations(value *model.RegistrationRecord) []any {
	return []any{
		&value.ID, &value.ProjectID, &value.RegistrationType, &value.PatientName,
		&value.IdentityNumber, &value.VisitCard, &value.MedicalRecordNo, &value.SexCode,
		&value.BirthDate, &value.Age, &value.AgeUnit, &value.Phone,
		&value.CurrentAddress, &value.HouseholdAddress, &value.RegisteredAt,
		&value.RegisteredByUserID, &value.RegisteredByName, &value.DepartmentID,
		&value.OwnerUserID, &value.Status, &value.Version, &value.Remark, &value.CreatedAt, &value.UpdatedAt,
	}
}

// scanGeneralRegistration 扫描并转换登记，并保持调用方约定的输入、输出和错误边界。
func scanGeneralRegistration(scanner registrationScanner) (any, error) {
	var value model.GeneralRegistration
	destinations := registrationBaseDestinations(&value.RegistrationRecord)
	destinations = append(destinations, &value.EmergencySequence, &value.PatientSourceID,
		&value.Temperature, &value.Pulse, &value.RespiratoryRate, &value.SystolicPressure,
		&value.DiastolicPressure, &value.OxygenSaturation, &value.Symptoms, &value.DestinationCode)
	err := scanner.Scan(destinations...)
	return value, err
}

// scanDogInjuryRegistration 扫描并转换登记，并保持调用方约定的输入、输出和错误边界。
func scanDogInjuryRegistration(scanner registrationScanner) (any, error) {
	var value model.DogInjuryRegistration
	destinations := registrationBaseDestinations(&value.RegistrationRecord)
	destinations = append(destinations, &value.WorkDate, &value.HurtDate, &value.HurtSite,
		&value.HurtAnimalCode, &value.HurtAnimalOther, &value.HurtLocation,
		&value.ProfessionCode, &value.HurtCountCode, &value.ExposureGrade,
		&value.WoundTreatmentCode, &value.VaccineRequired, &value.ImmunoglobulinNeeded,
		&value.AntiserumNeeded, &value.TreatmentCount, &value.WorkerName)
	err := scanner.Scan(destinations...)
	return value, err
}

// symptomDestinations 按查询列顺序组装症状登记扫描目标，三个多选症状先落到临时字符串供后续拆分。
func symptomDestinations(value *model.SymptomRegistration, respiratory, gastrointestinal, other *string) []any {
	return []any{
		&value.Temperature, respiratory, gastrointestinal, other,
		&value.OtherSymptomDescription, &value.BodyPain, &value.SimilarSymptomExposure,
		&value.SimilarCaseContact, &value.RecentTravelAbroad, &value.PoultryContact,
		&value.SuspectedInfectious, &value.TriageDestination,
		&value.OtherTriageDestination, &value.PrecheckEmployeeNo, &value.PrecheckEmployeeName,
	}
}

// setSymptomCodes 设置编码，并保持调用方约定的输入、输出和错误边界。
func setSymptomCodes(value *model.SymptomRegistration, respiratory, gastrointestinal, other string) {
	value.RespiratorySymptoms = splitCodes(respiratory)
	value.GastrointestinalSymptoms = splitCodes(gastrointestinal)
	value.OtherSymptoms = splitCodes(other)
}

// scanFeverRegistration 扫描并转换登记，并保持调用方约定的输入、输出和错误边界。
func scanFeverRegistration(scanner registrationScanner) (any, error) {
	var value model.FeverRegistration
	var respiratory, gastrointestinal, other string
	destinations := registrationBaseDestinations(&value.RegistrationRecord)
	destinations = append(destinations, symptomDestinations(&value.SymptomRegistration, &respiratory, &gastrointestinal, &other)...)
	destinations = append(destinations, &value.VisitType, &value.FromRiskArea, &value.HealthCodeColor)
	err := scanner.Scan(destinations...)
	setSymptomCodes(&value.SymptomRegistration, respiratory, gastrointestinal, other)
	return value, err
}

// scanInfectiousRegistration 扫描并转换登记，并保持调用方约定的输入、输出和错误边界。
func scanInfectiousRegistration(scanner registrationScanner) (any, error) {
	var value model.InfectiousRegistration
	var respiratory, gastrointestinal, other string
	destinations := registrationBaseDestinations(&value.RegistrationRecord)
	destinations = append(destinations, symptomDestinations(&value.SymptomRegistration, &respiratory, &gastrointestinal, &other)...)
	destinations = append(destinations, &value.Occupation, &value.Workplace, &value.VectorBiteExposure, &value.MaskWorn)
	err := scanner.Scan(destinations...)
	setSymptomCodes(&value.SymptomRegistration, respiratory, gastrointestinal, other)
	return value, err
}

const dogVaccinationSelect = `v.vaccination_id, v.project_id, v.dog_injury_id, DATE_FORMAT(v.vaccination_date, '%Y-%m-%d'), v.vaccine_type, r.patient_name, r.sex_code, d.profession_code, r.phone, v.vaccine_batch_number, v.nurse_name, v.department_id, v.owner_user_id, v.version, DATE_FORMAT(v.created_at, '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(v.updated_at, '%Y-%m-%d %H:%i:%s')`

// scanDogVaccination 扫描并转换犬伤注射，并保持调用方约定的输入、输出和错误边界。
func scanDogVaccination(scanner registrationScanner) (model.DogVaccination, error) {
	var value model.DogVaccination
	err := scanner.Scan(&value.ID, &value.ProjectID, &value.DogInjuryID,
		&value.VaccinationDate, &value.VaccineType, &value.PatientName, &value.SexCode,
		&value.ProfessionCode, &value.Phone, &value.VaccineBatchNumber, &value.NurseName,
		&value.DepartmentID, &value.OwnerUserID, &value.Version, &value.CreatedAt, &value.UpdatedAt)
	return value, err
}

// registrationRecordFromValue 执行登记记录，并保持调用方约定的输入、输出和错误边界。
func registrationRecordFromValue(value any) *model.RegistrationRecord {
	switch typed := value.(type) {
	case *model.GeneralRegistration:
		return &typed.RegistrationRecord
	case model.GeneralRegistration:
		return &typed.RegistrationRecord
	case *model.DogInjuryRegistration:
		return &typed.RegistrationRecord
	case model.DogInjuryRegistration:
		return &typed.RegistrationRecord
	case *model.FeverRegistration:
		return &typed.RegistrationRecord
	case model.FeverRegistration:
		return &typed.RegistrationRecord
	case *model.InfectiousRegistration:
		return &typed.RegistrationRecord
	case model.InfectiousRegistration:
		return &typed.RegistrationRecord
	default:
		return nil
	}
}

// insertRegistrationBase 执行登记基础，并保持调用方约定的输入、输出和错误边界。
func insertRegistrationBase(ctx context.Context, tx *sql.Tx, resource string, user model.User, value *model.RegistrationRecord) (int64, error) {
	value.RegistrationType = resource
	value.RegisteredByUserID = user.ID
	value.RegisteredByName = strings.TrimSpace(user.RealName)
	if value.RegisteredByName == "" {
		value.RegisteredByName = user.Username
	}
	departmentID, err := projectDepartmentID(ctx, tx, value.ProjectID, user.DeptID)
	if err != nil {
		return 0, err
	}
	if !authz.CanAccessRow(user, value.ProjectID, departmentID, user.ID) {
		return 0, ErrAccessDenied
	}
	value.DepartmentID, value.OwnerUserID = departmentID, user.ID
	value.Status = registrationStatus(value.Status)
	if value.RegisteredAt == "" {
		value.RegisteredAt = time.Now().Format("2006-01-02 15:04:05")
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO registration_records(project_id, registration_type, patient_name, identity_number, visit_card, medical_record_no, sex_code, birth_date, age, age_unit, phone, current_address, household_address, registered_at, registered_by_user_id, registered_by_name, department_id, owner_user_id, status, remark) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		value.ProjectID, resource, value.PatientName, value.IdentityNumber, value.VisitCard,
		value.MedicalRecordNo, value.SexCode, nullIfBlank(value.BirthDate), value.Age,
		value.AgeUnit, value.Phone, value.CurrentAddress, value.HouseholdAddress,
		value.RegisteredAt, value.RegisteredByUserID, value.RegisteredByName,
		value.DepartmentID, value.OwnerUserID, value.Status, value.Remark)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// projectDepartmentID 执行部门标识，并保持调用方约定的输入、输出和错误边界。
func projectDepartmentID(ctx context.Context, executor sqlExecutor, projectID, departmentID int64) (int64, error) {
	if projectID <= 0 || departmentID <= 0 {
		return 0, nil
	}
	var id int64
	err := executor.QueryRowContext(ctx, `SELECT dept_id FROM departments WHERE dept_id=? AND project_id=?`, departmentID, projectID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// writeRegistrationDetails 写入登记详情，并保持调用方约定的输入、输出和错误边界。
func writeRegistrationDetails(ctx context.Context, tx *sql.Tx, resource string, registrationID int64, value any) error {
	switch resource {
	case model.RegistrationGeneral:
		item, ok := value.(*model.GeneralRegistration)
		if !ok {
			return fmt.Errorf("invalid general registration payload")
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO general_registration_details(registration_id, emergency_sequence, patient_source_id, temperature, pulse, respiratory_rate, systolic_pressure, diastolic_pressure, oxygen_saturation, symptoms, destination_code) VALUES(?,?,?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE emergency_sequence=VALUES(emergency_sequence), patient_source_id=VALUES(patient_source_id), temperature=VALUES(temperature), pulse=VALUES(pulse), respiratory_rate=VALUES(respiratory_rate), systolic_pressure=VALUES(systolic_pressure), diastolic_pressure=VALUES(diastolic_pressure), oxygen_saturation=VALUES(oxygen_saturation), symptoms=VALUES(symptoms), destination_code=VALUES(destination_code)`,
			registrationID, item.EmergencySequence, item.PatientSourceID, item.Temperature,
			item.Pulse, item.RespiratoryRate, item.SystolicPressure, item.DiastolicPressure,
			item.OxygenSaturation, item.Symptoms, item.DestinationCode)
		return err
	case model.RegistrationDogInjury:
		item, ok := value.(*model.DogInjuryRegistration)
		if !ok {
			return fmt.Errorf("invalid dog injury payload")
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO dog_injury_details(registration_id, work_date, hurt_date, hurt_site, hurt_animal_code, hurt_animal_other, hurt_location, profession_code, hurt_count_code, exposure_grade, wound_treatment_code, vaccine_required, immunoglobulin_needed, antiserum_needed, treatment_count, worker_name) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE work_date=VALUES(work_date), hurt_date=VALUES(hurt_date), hurt_site=VALUES(hurt_site), hurt_animal_code=VALUES(hurt_animal_code), hurt_animal_other=VALUES(hurt_animal_other), hurt_location=VALUES(hurt_location), profession_code=VALUES(profession_code), hurt_count_code=VALUES(hurt_count_code), exposure_grade=VALUES(exposure_grade), wound_treatment_code=VALUES(wound_treatment_code), vaccine_required=VALUES(vaccine_required), immunoglobulin_needed=VALUES(immunoglobulin_needed), antiserum_needed=VALUES(antiserum_needed), treatment_count=VALUES(treatment_count), worker_name=VALUES(worker_name)`,
			registrationID, item.WorkDate, item.HurtDate, item.HurtSite, item.HurtAnimalCode,
			item.HurtAnimalOther, item.HurtLocation, item.ProfessionCode, item.HurtCountCode,
			item.ExposureGrade, item.WoundTreatmentCode, item.VaccineRequired,
			item.ImmunoglobulinNeeded, item.AntiserumNeeded, item.TreatmentCount, item.WorkerName)
		return err
	case model.RegistrationFever:
		item, ok := value.(*model.FeverRegistration)
		if !ok {
			return fmt.Errorf("invalid fever registration payload")
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO fever_registration_details(registration_id, temperature, respiratory_symptoms, gastrointestinal_symptoms, other_symptoms, other_symptom_description, body_pain, similar_symptom_exposure, similar_case_contact, recent_travel_abroad, poultry_contact, suspected_infectious, visit_type, from_risk_area, health_code_color, triage_destination, other_triage_destination, precheck_employee_no, precheck_employee_name) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE temperature=VALUES(temperature), respiratory_symptoms=VALUES(respiratory_symptoms), gastrointestinal_symptoms=VALUES(gastrointestinal_symptoms), other_symptoms=VALUES(other_symptoms), other_symptom_description=VALUES(other_symptom_description), body_pain=VALUES(body_pain), similar_symptom_exposure=VALUES(similar_symptom_exposure), similar_case_contact=VALUES(similar_case_contact), recent_travel_abroad=VALUES(recent_travel_abroad), poultry_contact=VALUES(poultry_contact), suspected_infectious=VALUES(suspected_infectious), visit_type=VALUES(visit_type), from_risk_area=VALUES(from_risk_area), health_code_color=VALUES(health_code_color), triage_destination=VALUES(triage_destination), other_triage_destination=VALUES(other_triage_destination), precheck_employee_no=VALUES(precheck_employee_no), precheck_employee_name=VALUES(precheck_employee_name)`,
			registrationID, item.Temperature, joinCodes(item.RespiratorySymptoms),
			joinCodes(item.GastrointestinalSymptoms), joinCodes(item.OtherSymptoms),
			item.OtherSymptomDescription, item.BodyPain, item.SimilarSymptomExposure,
			item.SimilarCaseContact, item.RecentTravelAbroad, item.PoultryContact,
			item.SuspectedInfectious, item.VisitType, item.FromRiskArea,
			item.HealthCodeColor, item.TriageDestination, item.OtherTriageDestination,
			item.PrecheckEmployeeNo, item.PrecheckEmployeeName)
		return err
	case model.RegistrationInfectious:
		item, ok := value.(*model.InfectiousRegistration)
		if !ok {
			return fmt.Errorf("invalid infectious registration payload")
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO infectious_registration_details(registration_id, temperature, respiratory_symptoms, gastrointestinal_symptoms, other_symptoms, other_symptom_description, body_pain, similar_symptom_exposure, similar_case_contact, recent_travel_abroad, poultry_contact, suspected_infectious, triage_destination, other_triage_destination, precheck_employee_no, precheck_employee_name, occupation, workplace, vector_bite_exposure, mask_worn) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE temperature=VALUES(temperature), respiratory_symptoms=VALUES(respiratory_symptoms), gastrointestinal_symptoms=VALUES(gastrointestinal_symptoms), other_symptoms=VALUES(other_symptoms), other_symptom_description=VALUES(other_symptom_description), body_pain=VALUES(body_pain), similar_symptom_exposure=VALUES(similar_symptom_exposure), similar_case_contact=VALUES(similar_case_contact), recent_travel_abroad=VALUES(recent_travel_abroad), poultry_contact=VALUES(poultry_contact), suspected_infectious=VALUES(suspected_infectious), triage_destination=VALUES(triage_destination), other_triage_destination=VALUES(other_triage_destination), precheck_employee_no=VALUES(precheck_employee_no), precheck_employee_name=VALUES(precheck_employee_name), occupation=VALUES(occupation), workplace=VALUES(workplace), vector_bite_exposure=VALUES(vector_bite_exposure), mask_worn=VALUES(mask_worn)`,
			registrationID, item.Temperature, joinCodes(item.RespiratorySymptoms),
			joinCodes(item.GastrointestinalSymptoms), joinCodes(item.OtherSymptoms),
			item.OtherSymptomDescription, item.BodyPain, item.SimilarSymptomExposure,
			item.SimilarCaseContact, item.RecentTravelAbroad, item.PoultryContact,
			item.SuspectedInfectious, item.TriageDestination, item.OtherTriageDestination,
			item.PrecheckEmployeeNo, item.PrecheckEmployeeName, item.Occupation,
			item.Workplace, item.VectorBiteExposure, item.MaskWorn)
		return err
	default:
		return fmt.Errorf("unsupported registration resource %q", resource)
	}
}

// requireRegistrationRow 校验并取得登记，并保持调用方约定的输入、输出和错误边界。
func (s *Store) requireRegistrationRow(ctx context.Context, resource string, projectID, registrationID int64, user model.User) error {
	var departmentID, ownerUserID int64
	err := s.db.QueryRowContext(ctx, `SELECT department_id, owner_user_id FROM registration_records WHERE registration_id=? AND project_id=? AND registration_type=?`, registrationID, projectID, resource).Scan(&departmentID, &ownerUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !authz.CanAccessRow(user, projectID, departmentID, ownerUserID) {
		return ErrAccessDenied
	}
	return nil
}

// registrationStatus 执行登记状态，并保持调用方约定的输入、输出和错误边界。
func registrationStatus(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return "ACTIVE"
	}
	return value
}

// nullIfBlank 把空白文本转换为数据库 NULL，非空值保持原样。
func nullIfBlank(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

// splitCodes 执行编码，并保持调用方约定的输入、输出和错误边界。
func splitCodes(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

// joinCodes 执行编码，并保持调用方约定的输入、输出和错误边界。
func joinCodes(values []string) string {
	clean := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			clean = append(clean, value)
		}
	}
	return strings.Join(clean, ",")
}

// expectAffected 校验写操作至少影响一行，零行时转换为记录不存在错误。
func expectAffected(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}
