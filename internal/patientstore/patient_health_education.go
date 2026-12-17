package patientstore

import (
	"context"
	"database/sql"
	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/storehelper"
	"errors"
	"strings"
)

// ListPatientHealthEducation 查询患者健康宣教，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPatientHealthEducation(ctx context.Context, projectID, emgSeq int64, user model.User) ([]model.PatientHealthEducation, error) {
	if _, err := s.GetPatientByEmgSeq(ctx, projectID, emgSeq, user); err != nil {
		return nil, err
	}
	where := []string{"project_id=?", "emg_seq=?", "status='ACTIVE'"}
	args := []any{projectID, emgSeq}
	if scope, scopeArgs := storehelper.RegistrationScope(user, projectID, ""); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT education_id, project_id, emg_seq,
		DATE_FORMAT(education_at, '%Y-%m-%d %H:%i:%s'), education_content,
		education_item, education_object, education_timing, education_method,
		education_result, remark, department_id, owner_user_id, version,
		DATE_FORMAT(create_time, '%Y-%m-%d %H:%i:%s'),
		DATE_FORMAT(update_time, '%Y-%m-%d %H:%i:%s')
		FROM patient_health_education_records WHERE `+strings.Join(where, " AND ")+`
		ORDER BY education_at DESC, education_id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.PatientHealthEducation, 0)
	for rows.Next() {
		var item model.PatientHealthEducation
		if err := rows.Scan(&item.EducationID, &item.ProjectID, &item.EmgSeq, &item.EducationAt,
			&item.EducationContent, &item.EducationItem, &item.EducationObject, &item.EducationTiming,
			&item.EducationMethod, &item.EducationResult, &item.Remark, &item.DepartmentID,
			&item.OwnerUserID, &item.Version, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// ListPatientHealthEducationCatalog 查询患者健康宣教，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListPatientHealthEducationCatalog(ctx context.Context, projectID int64) (model.PatientHealthEducationCatalog, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT item_no, parent_no, item_name, content
		FROM patient_health_education_items
		WHERE project_id=? AND enable_state=1
		ORDER BY show_order, item_no`, projectID)
	if err != nil {
		return model.PatientHealthEducationCatalog{}, err
	}
	defer rows.Close()
	type catalogItem struct {
		itemNo, parentNo, itemName, content string
	}
	childrenByParent := make(map[string][]catalogItem)
	for rows.Next() {
		var item catalogItem
		if err := rows.Scan(&item.itemNo, &item.parentNo, &item.itemName, &item.content); err != nil {
			return model.PatientHealthEducationCatalog{}, err
		}
		childrenByParent[item.parentNo] = append(childrenByParent[item.parentNo], item)
	}
	if err := rows.Err(); err != nil {
		return model.PatientHealthEducationCatalog{}, err
	}
	var buildChildren func(string, map[string]bool) []model.PatientHealthEducationCatalogNode
	buildChildren = func(parentNo string, ancestors map[string]bool) []model.PatientHealthEducationCatalogNode {
		items := childrenByParent[parentNo]
		result := make([]model.PatientHealthEducationCatalogNode, 0, len(items))
		for _, item := range items {
			if ancestors[item.itemNo] {
				continue
			}
			nextAncestors := make(map[string]bool, len(ancestors)+1)
			for key, value := range ancestors {
				nextAncestors[key] = value
			}
			nextAncestors[item.itemNo] = true
			result = append(result, model.PatientHealthEducationCatalogNode{
				ID: item.itemNo, Label: item.itemName, Content: item.content,
				Children: buildChildren(item.itemNo, nextAncestors),
			})
		}
		return result
	}
	tree := make([]model.PatientHealthEducationCatalogNode, 0, 1)
	if children := buildChildren("00100", map[string]bool{"00100": true}); len(children) > 0 {
		tree = append(tree, model.PatientHealthEducationCatalogNode{
			ID: "00100", Label: "健康教育", Disabled: true, Children: children,
		})
	}
	dictionaries, err := s.dictionaries.ListRegistrationEditDictionaries(ctx, projectID, "")
	if err != nil {
		return model.PatientHealthEducationCatalog{}, err
	}
	options := make(map[string][]model.RegistrationEditDictionaryItem, 5)
	for _, key := range []string{"jynr", "jyff", "jyxg", "jysj", "jydx"} {
		items := dictionaries[key]
		if items == nil {
			items = []model.RegistrationEditDictionaryItem{}
		}
		options[key] = items
	}
	return model.PatientHealthEducationCatalog{Tree: tree, Options: options}, nil
}

// CreatePatientHealthEducationAudited 创建患者健康宣教；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) CreatePatientHealthEducationAudited(ctx context.Context, projectID, emgSeq int64, user model.User, input model.PatientHealthEducationInput, event model.PatientOperationAuditEvent) (model.PatientHealthEducation, error) {
	if err := model.ValidatePatientHealthEducationInput(input); err != nil {
		return model.PatientHealthEducation{}, err
	}
	educationAt, _ := model.NormalizePatientOperationTimestamp(input.EducationAt)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.PatientHealthEducation{}, err
	}
	defer func() { _ = tx.Rollback() }()
	patient, err := lockedPatientOperation(ctx, tx, projectID, emgSeq, user)
	if err != nil {
		return model.PatientHealthEducation{}, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO patient_health_education_records(
		project_id, emg_seq, education_at, education_content, education_item,
		education_object, education_timing, education_method, education_result,
		remark, department_id, owner_user_id
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		projectID, emgSeq, educationAt, strings.TrimSpace(input.EducationContent), strings.TrimSpace(input.EducationItem),
		strings.TrimSpace(input.EducationObject), strings.TrimSpace(input.EducationTiming), strings.TrimSpace(input.EducationMethod),
		strings.TrimSpace(input.EducationResult), strings.TrimSpace(input.Remark), patient.DepartmentID, user.ID)
	if err != nil {
		return model.PatientHealthEducation{}, err
	}
	educationID, err := result.LastInsertId()
	if err != nil {
		return model.PatientHealthEducation{}, err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"emgSeq": emgSeq, "educationId": educationID, "version": 1,
	}); err != nil {
		return model.PatientHealthEducation{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.PatientHealthEducation{}, err
	}
	return model.PatientHealthEducation{
		EducationID: educationID, ProjectID: projectID, EmgSeq: emgSeq, EducationAt: educationAt,
		EducationContent: strings.TrimSpace(input.EducationContent), EducationItem: strings.TrimSpace(input.EducationItem),
		EducationObject: strings.TrimSpace(input.EducationObject), EducationTiming: strings.TrimSpace(input.EducationTiming),
		EducationMethod: strings.TrimSpace(input.EducationMethod), EducationResult: strings.TrimSpace(input.EducationResult),
		Remark: strings.TrimSpace(input.Remark), DepartmentID: patient.DepartmentID, OwnerUserID: user.ID, Version: 1,
	}, nil
}

// DeletePatientHealthEducationAudited 删除患者健康宣教；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (s *Store) DeletePatientHealthEducationAudited(ctx context.Context, projectID, emgSeq, educationID, version int64, user model.User, event model.PatientOperationAuditEvent) error {
	if err := model.ValidatePatientVersion(version); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := lockedPatientOperation(ctx, tx, projectID, emgSeq, user); err != nil {
		return err
	}
	var persistedVersion, departmentID, ownerUserID int64
	err = tx.QueryRowContext(ctx, `SELECT version, department_id, owner_user_id
		FROM patient_health_education_records
		WHERE education_id=? AND project_id=? AND emg_seq=? AND status='ACTIVE' FOR UPDATE`,
		educationID, projectID, emgSeq).Scan(&persistedVersion, &departmentID, &ownerUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !authz.CanAccessRow(user, projectID, departmentID, ownerUserID) {
		return ErrAccessDenied
	}
	if persistedVersion != version {
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE patient_health_education_records
		SET status='DELETED', version=version+1
		WHERE education_id=? AND project_id=? AND emg_seq=? AND status='ACTIVE' AND version=?`,
		educationID, projectID, emgSeq, version)
	if err != nil {
		return err
	}
	if err := requirePatientOperationRow(result); err != nil {
		return err
	}
	if err := writePatientOperationAudit(ctx, tx, user, event, map[string]any{
		"emgSeq": emgSeq, "educationId": educationID, "version": version + 1,
	}); err != nil {
		return err
	}
	return tx.Commit()
}
