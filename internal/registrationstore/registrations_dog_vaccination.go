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

// ListDogVaccinations 查询犬伤注射，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDogVaccinations(ctx context.Context, projectID int64, user model.User, query model.RegistrationListQuery) (model.RegistrationPage, error) {
	normalizeRegistrationPage(&query)
	where := []string{"v.project_id=?", "r.registration_type=?"}
	args := []any{projectID, model.RegistrationDogInjury}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, "v"); scope != "" {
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
	// 犬伤注射本身不落 campus_id，按所属登记记录的院区收窄。
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	campusctx.AppendWhere(ctx, s.db, "registration_records", "r", campusID, narrowing, &where, &args)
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
	campusID, narrowing := authz.CampusFilter(ctx, user, projectID)
	if err := campusctx.EnsureVisible(ctx, s.db, ErrNotFound, "registration_records", campusID, narrowing,
		"registration_id=? AND project_id=?", item.DogInjuryID, projectID); err != nil {
		return model.DogVaccination{}, err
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
	if err := storehelper.ExpectAffected(result); err != nil {
		return err
	}
	if err := writeRegistrationAudit(ctx, tx, user, event); err != nil {
		return err
	}
	return tx.Commit()
}
