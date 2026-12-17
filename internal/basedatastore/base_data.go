// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：base_data.go
// 功能说明：负责基础数据相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package basedatastore

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/model"
)

const (
	baseDataMaxPayloadBytes = 1 << 20
	baseDataMaxUnpagedRows  = 5000
)

var (
	ErrBaseDataInvalidModelCode      = errors.New("invalid base-data model code")
	ErrBaseDataInvalidMetadata       = errors.New("invalid base-data model metadata")
	ErrBaseDataInvalidConditions     = errors.New("invalid base-data list conditions")
	ErrBaseDataInvalidPayload        = errors.New("invalid base-data payload")
	ErrBaseDataRecordNotEditable     = errors.New("base-data record is not editable")
	ErrBaseDataApprovalNotConfigured = errors.New("base-data approval is not configured")
	ErrBaseDataApprovalUnavailable   = errors.New("base-data approval dependency is unavailable")
	baseDataCodePattern              = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
	baseDataReservedFields           = map[string]struct{}{
		"id": {}, "row_id": {}, "state": {}, "version": {}, "modelcode": {},
		"createdat": {}, "updatedat": {},
	}
)

type baseDataQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// GetBaseDataModel 读取基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetBaseDataModel(ctx context.Context, projectID int64, modelCode string) (model.BaseDataModel, error) {
	return loadBaseDataModel(ctx, s.db, projectID, modelCode)
}

// ListBaseDataConditions 查询基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListBaseDataConditions(ctx context.Context, projectID int64, modelCode string) ([]model.BaseDataListCondition, error) {
	metadata, err := s.GetBaseDataModel(ctx, projectID, modelCode)
	if err != nil {
		return nil, err
	}
	conditions := make([]model.BaseDataListCondition, 0)
	for _, field := range metadata.Fields {
		if field.ListConditionType == "" {
			continue
		}
		conditions = append(conditions, model.BaseDataListCondition{
			AttributeField:     field.Code,
			AttributeName:      field.Name,
			ListConditionType:  field.ListConditionType,
			ListDictionaryCode: field.ListDictionaryCode,
		})
	}
	return conditions, nil
}

// ListBaseData 查询基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListBaseData(ctx context.Context, projectID int64, modelCode string, user model.User, query model.BaseDataListQuery) (model.BaseDataPage, model.BaseDataModel, error) {
	metadata, err := s.GetBaseDataModel(ctx, projectID, modelCode)
	if err != nil {
		return model.BaseDataPage{}, model.BaseDataModel{}, err
	}
	where, args, err := baseDataListWhere(metadata, projectID, user, query.Conditions)
	if err != nil {
		return model.BaseDataPage{}, model.BaseDataModel{}, err
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM base_data_records r WHERE `+where, args...).Scan(&total); err != nil {
		return model.BaseDataPage{}, model.BaseDataModel{}, fmt.Errorf("count base-data records: %w", err)
	}

	limit, offset := baseDataMaxUnpagedRows, 0
	if query.IsNeedPage {
		if query.PageNum <= 0 || query.PageSize <= 0 || query.PageSize > 200 {
			return model.BaseDataPage{}, model.BaseDataModel{}, ErrBaseDataInvalidConditions
		}
		limit = query.PageSize
		offset = (query.PageNum - 1) * query.PageSize
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.record_id, r.project_id, r.model_id, r.department_id, r.owner_user_id,
		CAST(r.data_json AS CHAR), r.approval_state, r.version,
		DATE_FORMAT(r.create_time, '%Y-%m-%dT%H:%i:%s'), DATE_FORMAT(r.update_time, '%Y-%m-%dT%H:%i:%s')
		FROM base_data_records r WHERE `+where+` ORDER BY r.record_id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return model.BaseDataPage{}, model.BaseDataModel{}, fmt.Errorf("list base-data records: %w", err)
	}
	defer rows.Close()

	result := make([]map[string]any, 0)
	for rows.Next() {
		record, scanErr := scanBaseDataRecord(rows)
		if scanErr != nil {
			return model.BaseDataPage{}, model.BaseDataModel{}, scanErr
		}
		result = append(result, baseDataRecordMap(record, metadata, true))
	}
	if err := rows.Err(); err != nil {
		return model.BaseDataPage{}, model.BaseDataModel{}, err
	}
	return model.BaseDataPage{Rows: result, Total: total}, metadata, nil
}

// GetBaseData 读取基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetBaseData(ctx context.Context, projectID int64, modelCode string, recordID int64, user model.User) (map[string]any, model.BaseDataModel, error) {
	metadata, err := s.GetBaseDataModel(ctx, projectID, modelCode)
	if err != nil {
		return nil, model.BaseDataModel{}, err
	}
	where := "r.project_id=? AND r.model_id=? AND r.record_id=? AND r.status='ACTIVE'"
	args := []any{projectID, metadata.ID, recordID}
	if scope, scopeArgs := baseDataScopeClause(user, projectID, "r"); scope != "" {
		where += " AND " + scope
		args = append(args, scopeArgs...)
	}
	record, err := queryBaseDataRecord(ctx, s.db, where, args, false)
	if err != nil {
		return nil, model.BaseDataModel{}, err
	}
	return baseDataRecordMap(record, metadata, false), metadata, nil
}

// CreateBaseData 创建基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateBaseData(ctx context.Context, projectID int64, modelCode string, user model.User, values map[string]any, event model.BaseDataAuditEvent) (map[string]any, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	metadata, err := loadBaseDataModel(ctx, tx, projectID, modelCode)
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeBaseDataPayload(metadata, values)
	if err != nil {
		return nil, err
	}
	if !authz.CanAccessRow(user, projectID, user.DeptID, user.ID) {
		return nil, ErrAccessDenied
	}
	encoded, err := json.Marshal(normalized)
	if err != nil || len(encoded) > baseDataMaxPayloadBytes {
		return nil, ErrBaseDataInvalidPayload
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO base_data_records(
		project_id, model_id, department_id, owner_user_id, data_json, version, created_by, updated_by
	) VALUES (?, ?, ?, ?, ?, 1, ?, ?)`, projectID, metadata.ID, user.DeptID, user.ID, encoded, user.ID, user.ID)
	if err != nil {
		return nil, fmt.Errorf("create base-data record: %w", err)
	}
	recordID, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	if err := writeBaseDataAudit(ctx, tx, user, event, metadata.Code, recordID, 1); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	created, _, err := s.GetBaseData(ctx, projectID, metadata.Code, recordID, user)
	return created, err
}

// UpdateBaseData 更新基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateBaseData(ctx context.Context, projectID int64, modelCode string, recordID, version int64, user model.User, values map[string]any, event model.BaseDataAuditEvent) (map[string]any, error) {
	if recordID <= 0 || version <= 0 {
		return nil, ErrBaseDataInvalidPayload
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	metadata, err := loadBaseDataModel(ctx, tx, projectID, modelCode)
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeBaseDataPayload(metadata, values)
	if err != nil {
		return nil, err
	}
	record, err := queryBaseDataRecord(ctx, tx, "r.project_id=? AND r.model_id=? AND r.record_id=? AND r.status='ACTIVE'", []any{projectID, metadata.ID, recordID}, true)
	if err != nil {
		return nil, err
	}
	if !authz.CanAccessRow(user, projectID, record.DepartmentID, record.OwnerUserID) {
		return nil, ErrAccessDenied
	}
	if record.Version != version {
		return nil, ErrConflict
	}
	if !baseDataEditableState(record.ApprovalState) {
		return nil, ErrBaseDataRecordNotEditable
	}
	encoded, err := json.Marshal(normalized)
	if err != nil || len(encoded) > baseDataMaxPayloadBytes {
		return nil, ErrBaseDataInvalidPayload
	}
	result, err := tx.ExecContext(ctx, `UPDATE base_data_records SET data_json=?, version=version+1, updated_by=?
		WHERE project_id=? AND model_id=? AND record_id=? AND status='ACTIVE' AND version=?`, encoded, user.ID, projectID, metadata.ID, recordID, version)
	if err != nil {
		return nil, fmt.Errorf("update base-data record: %w", err)
	}
	if err := requireBaseDataRow(result); err != nil {
		return nil, err
	}
	if err := writeBaseDataAudit(ctx, tx, user, event, metadata.Code, recordID, version+1); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	updated, _, err := s.GetBaseData(ctx, projectID, metadata.Code, recordID, user)
	return updated, err
}

// DeleteBaseData 删除基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Store) DeleteBaseData(ctx context.Context, projectID int64, modelCode string, recordID, version int64, user model.User, event model.BaseDataAuditEvent) error {
	if recordID <= 0 {
		return ErrBaseDataInvalidPayload
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	metadata, err := loadBaseDataModel(ctx, tx, projectID, modelCode)
	if err != nil {
		return err
	}
	record, err := queryBaseDataRecord(ctx, tx, "r.project_id=? AND r.model_id=? AND r.record_id=? AND r.status='ACTIVE'", []any{projectID, metadata.ID, recordID}, true)
	if err != nil {
		return err
	}
	if !authz.CanAccessRow(user, projectID, record.DepartmentID, record.OwnerUserID) {
		return ErrAccessDenied
	}
	if version > 0 && version != record.Version {
		return ErrConflict
	}
	if !baseDataEditableState(record.ApprovalState) {
		return ErrBaseDataRecordNotEditable
	}
	result, err := tx.ExecContext(ctx, `UPDATE base_data_records SET status='DELETED', version=version+1, updated_by=?
		WHERE project_id=? AND model_id=? AND record_id=? AND status='ACTIVE' AND version=?`, user.ID, projectID, metadata.ID, recordID, record.Version)
	if err != nil {
		return fmt.Errorf("delete base-data record: %w", err)
	}
	if err := requireBaseDataRow(result); err != nil {
		return err
	}
	if err := writeBaseDataAudit(ctx, tx, user, event, metadata.Code, recordID, record.Version+1); err != nil {
		return err
	}
	return tx.Commit()
}

// BaseDataApprovalTarget 执行基础数据，并保持调用方约定的输入、输出和错误边界。
func (s *Store) BaseDataApprovalTarget(ctx context.Context, projectID int64, modelCode string, recordID int64, user model.User) (model.BaseDataModel, error) {
	_, metadata, err := s.GetBaseData(ctx, projectID, modelCode, recordID, user)
	if err != nil {
		return model.BaseDataModel{}, err
	}
	if metadata.ApprovalMode != "EXTERNAL" {
		return model.BaseDataModel{}, ErrBaseDataApprovalNotConfigured
	}
	if strings.TrimSpace(metadata.ApprovalDependency) == "" {
		return model.BaseDataModel{}, ErrBaseDataInvalidMetadata
	}
	return metadata, ErrBaseDataApprovalUnavailable
}

// loadBaseDataModel 加载基础数据，并保持调用方约定的输入、输出和错误边界。
func loadBaseDataModel(ctx context.Context, queryer baseDataQueryer, projectID int64, modelCode string) (model.BaseDataModel, error) {
	modelCode = strings.TrimSpace(modelCode)
	if projectID <= 0 || !baseDataCodePattern.MatchString(modelCode) {
		return model.BaseDataModel{}, ErrBaseDataInvalidModelCode
	}
	var metadata model.BaseDataModel
	err := queryer.QueryRowContext(ctx, `SELECT model_id, project_id, model_code, model_name, approval_mode,
		COALESCE(approval_dependency, '') FROM base_data_models
		WHERE project_id=? AND model_code=? AND status='ACTIVE'`, projectID, modelCode).Scan(
		&metadata.ID, &metadata.ProjectID, &metadata.Code, &metadata.Name, &metadata.ApprovalMode, &metadata.ApprovalDependency)
	if errors.Is(err, sql.ErrNoRows) {
		return model.BaseDataModel{}, ErrNotFound
	}
	if err != nil {
		return model.BaseDataModel{}, fmt.Errorf("resolve base-data model: %w", err)
	}
	if !baseDataCodePattern.MatchString(metadata.Code) || strings.TrimSpace(metadata.Name) == "" || (metadata.ApprovalMode != "NONE" && metadata.ApprovalMode != "EXTERNAL") {
		return model.BaseDataModel{}, ErrBaseDataInvalidMetadata
	}
	rows, err := queryer.QueryContext(ctx, `SELECT field_code, field_name, data_type, is_required, is_writable,
		is_list_visible, COALESCE(list_condition_type, ''), COALESCE(dictionary_code, ''), display_order
		FROM base_data_model_fields WHERE project_id=? AND model_id=? ORDER BY display_order, field_id`, projectID, metadata.ID)
	if err != nil {
		return model.BaseDataModel{}, fmt.Errorf("list base-data model fields: %w", err)
	}
	defer rows.Close()
	metadata.Fields = make([]model.BaseDataField, 0)
	for rows.Next() {
		var field model.BaseDataField
		if err := rows.Scan(&field.Code, &field.Name, &field.DataType, &field.Required, &field.Writable, &field.ListVisible, &field.ListConditionType, &field.ListDictionaryCode, &field.DisplayOrder); err != nil {
			return model.BaseDataModel{}, err
		}
		if !validBaseDataField(field) {
			return model.BaseDataModel{}, ErrBaseDataInvalidMetadata
		}
		metadata.Fields = append(metadata.Fields, field)
	}
	if err := rows.Err(); err != nil {
		return model.BaseDataModel{}, err
	}
	return metadata, nil
}

// validBaseDataField 执行基础数据字段，并保持调用方约定的输入、输出和错误边界。
func validBaseDataField(field model.BaseDataField) bool {
	if !baseDataCodePattern.MatchString(field.Code) || strings.TrimSpace(field.Name) == "" {
		return false
	}
	if _, reserved := baseDataReservedFields[strings.ToLower(field.Code)]; reserved {
		return false
	}
	if field.ListConditionType != "" && field.ListConditionType != "1" && field.ListConditionType != "2" && field.ListConditionType != "3" {
		return false
	}
	switch field.DataType {
	case "string", "number", "integer", "boolean", "date", "datetime", "json":
		return true
	default:
		return false
	}
}

// baseDataListWhere 执行基础数据列表筛选条件，并保持调用方约定的输入、输出和错误边界。
func baseDataListWhere(metadata model.BaseDataModel, projectID int64, user model.User, conditions map[string]string) (string, []any, error) {
	where := []string{"r.project_id=?", "r.model_id=?", "r.status='ACTIVE'"}
	args := []any{projectID, metadata.ID}
	if scope, scopeArgs := baseDataScopeClause(user, projectID, "r"); scope != "" {
		where = append(where, scope)
		args = append(args, scopeArgs...)
	}
	conditionFields := make(map[string]model.BaseDataField)
	for _, field := range metadata.Fields {
		if field.ListConditionType != "" {
			conditionFields[field.Code] = field
		}
	}
	keys := make([]string, 0, len(conditions))
	for key := range conditions {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := strings.TrimSpace(conditions[key])
		if value == "" {
			continue
		}
		field, ok := conditionFields[key]
		if !ok {
			return "", nil, ErrBaseDataInvalidConditions
		}
		jsonPath := "$." + field.Code
		switch field.ListConditionType {
		case "1":
			where = append(where, `JSON_UNQUOTE(JSON_EXTRACT(r.data_json, ?)) LIKE ? ESCAPE '\\'`)
			args = append(args, jsonPath, "%"+escapeBaseDataLike(value)+"%")
		case "2":
			where = append(where, "JSON_UNQUOTE(JSON_EXTRACT(r.data_json, ?))=?")
			args = append(args, jsonPath, value)
		case "3":
			rangeValues := strings.Split(value, ",")
			if len(rangeValues) != 2 {
				return "", nil, ErrBaseDataInvalidConditions
			}
			start, startErr := time.Parse("2006-01-02", strings.TrimSpace(rangeValues[0]))
			end, endErr := time.Parse("2006-01-02", strings.TrimSpace(rangeValues[1]))
			if startErr != nil || endErr != nil || start.After(end) {
				return "", nil, ErrBaseDataInvalidConditions
			}
			where = append(where, "DATE(JSON_UNQUOTE(JSON_EXTRACT(r.data_json, ?))) BETWEEN ? AND ?")
			args = append(args, jsonPath, start.Format("2006-01-02"), end.Format("2006-01-02"))
		}
	}
	return strings.Join(where, " AND "), args, nil
}

// baseDataScopeClause 执行基础数据范围，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func baseDataScopeClause(user model.User, projectID int64, alias string) (string, []any) {
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return "", nil
	}
	owner := false
	departments := make(map[int64]struct{})
	for _, grant := range user.ProjectDataScopes[projectID] {
		switch strings.ToUpper(strings.TrimSpace(grant.Scope)) {
		case "ALL":
			return "", nil
		case "SELF":
			owner = true
		case "DEPARTMENT", "DEPARTMENT_TREE", "CUSTOM":
			for _, departmentID := range grant.DepartmentIDs {
				if departmentID > 0 {
					departments[departmentID] = struct{}{}
				}
			}
		}
	}
	clauses := make([]string, 0, 2)
	args := make([]any, 0, len(departments)+1)
	if owner && user.ID > 0 {
		clauses = append(clauses, alias+".owner_user_id=?")
		args = append(args, user.ID)
	}
	if len(departments) > 0 {
		ids := make([]int64, 0, len(departments))
		for departmentID := range departments {
			ids = append(ids, departmentID)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		placeholders := make([]string, len(ids))
		for index, departmentID := range ids {
			placeholders[index] = "?"
			args = append(args, departmentID)
		}
		clauses = append(clauses, alias+".department_id IN ("+strings.Join(placeholders, ",")+")")
	}
	if len(clauses) == 0 {
		return "1=0", nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}

// queryBaseDataRecord 执行查询基础数据记录，并保持调用方约定的输入、输出和错误边界。
func queryBaseDataRecord(ctx context.Context, queryer baseDataQueryer, where string, args []any, forUpdate bool) (model.BaseDataRecord, error) {
	query := `SELECT r.record_id, r.project_id, r.model_id, r.department_id, r.owner_user_id,
		CAST(r.data_json AS CHAR), r.approval_state, r.version,
		DATE_FORMAT(r.create_time, '%Y-%m-%dT%H:%i:%s'), DATE_FORMAT(r.update_time, '%Y-%m-%dT%H:%i:%s')
		FROM base_data_records r WHERE ` + where
	if forUpdate {
		query += " FOR UPDATE"
	}
	record, err := scanBaseDataRecord(queryer.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return model.BaseDataRecord{}, ErrNotFound
	}
	return record, err
}

type baseDataScanner interface {
	Scan(...any) error
}

// scanBaseDataRecord 扫描并转换基础数据记录，并保持调用方约定的输入、输出和错误边界。
func scanBaseDataRecord(scanner baseDataScanner) (model.BaseDataRecord, error) {
	var record model.BaseDataRecord
	var encoded []byte
	var approvalState sql.NullString
	if err := scanner.Scan(&record.ID, &record.ProjectID, &record.ModelID, &record.DepartmentID, &record.OwnerUserID, &encoded, &approvalState, &record.Version, &record.CreatedAt, &record.UpdatedAt); err != nil {
		return model.BaseDataRecord{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&record.Values); err != nil || record.Values == nil {
		return model.BaseDataRecord{}, fmt.Errorf("decode base-data record: %w", ErrBaseDataInvalidMetadata)
	}
	if approvalState.Valid {
		record.ApprovalState = &approvalState.String
	}
	return record, nil
}

// baseDataRecordMap 执行基础数据记录，并保持调用方约定的输入、输出和错误边界。
func baseDataRecordMap(record model.BaseDataRecord, metadata model.BaseDataModel, listOnly bool) map[string]any {
	result := make(map[string]any, len(record.Values)+7)
	for _, field := range metadata.Fields {
		if listOnly && !field.ListVisible {
			continue
		}
		if value, ok := record.Values[field.Code]; ok {
			result[field.Code] = value
		}
	}
	result["ID"] = record.ID
	if record.ApprovalState == nil {
		result["state"] = nil
	} else {
		result["state"] = *record.ApprovalState
	}
	result["version"] = record.Version
	if !listOnly {
		result["modelCode"] = metadata.Code
		result["createdAt"] = record.CreatedAt
		result["updatedAt"] = record.UpdatedAt
	}
	return result
}

// normalizeBaseDataPayload 归一化基础数据，并保持调用方约定的输入、输出和错误边界。
func normalizeBaseDataPayload(metadata model.BaseDataModel, values map[string]any) (map[string]any, error) {
	if values == nil {
		return nil, ErrBaseDataInvalidPayload
	}
	fields := make(map[string]model.BaseDataField, len(metadata.Fields))
	for _, field := range metadata.Fields {
		fields[field.Code] = field
	}
	normalized := make(map[string]any, len(values))
	for key, value := range values {
		field, ok := fields[key]
		if !ok || !field.Writable || !validBaseDataValue(field.DataType, value) {
			return nil, ErrBaseDataInvalidPayload
		}
		normalized[key] = value
	}
	for _, field := range metadata.Fields {
		if !field.Required {
			continue
		}
		value, ok := normalized[field.Code]
		if !ok || value == nil {
			return nil, ErrBaseDataInvalidPayload
		}
		if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
			return nil, ErrBaseDataInvalidPayload
		}
	}
	encoded, err := json.Marshal(normalized)
	if err != nil || len(encoded) > baseDataMaxPayloadBytes {
		return nil, ErrBaseDataInvalidPayload
	}
	return normalized, nil
}

// validBaseDataValue 执行基础数据，并保持调用方约定的输入、输出和错误边界。
func validBaseDataValue(dataType string, value any) bool {
	if value == nil {
		return true
	}
	switch dataType {
	case "string":
		_, ok := value.(string)
		return ok
	case "number":
		return finiteBaseDataNumber(value)
	case "integer":
		return integerBaseDataNumber(value)
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "date":
		text, ok := value.(string)
		if !ok {
			return false
		}
		_, err := time.Parse("2006-01-02", text)
		return err == nil
	case "datetime":
		text, ok := value.(string)
		if !ok {
			return false
		}
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
			if _, err := time.Parse(layout, text); err == nil {
				return true
			}
		}
		return false
	case "json":
		_, err := json.Marshal(value)
		return err == nil
	default:
		return false
	}
}

// finiteBaseDataNumber 执行基础数据，并保持调用方约定的输入、输出和错误边界。
func finiteBaseDataNumber(value any) bool {
	switch number := value.(type) {
	case json.Number:
		parsed, err := number.Float64()
		return err == nil && !math.IsInf(parsed, 0) && !math.IsNaN(parsed)
	case float64:
		return !math.IsInf(number, 0) && !math.IsNaN(number)
	case float32:
		return !math.IsInf(float64(number), 0) && !math.IsNaN(float64(number))
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return true
	default:
		return false
	}
}

// integerBaseDataNumber 执行基础数据，并保持调用方约定的输入、输出和错误边界。
func integerBaseDataNumber(value any) bool {
	switch number := value.(type) {
	case json.Number:
		_, err := number.Int64()
		return err == nil
	case float64:
		return !math.IsInf(number, 0) && !math.IsNaN(number) && number == math.Trunc(number)
	case float32:
		return float64(number) == math.Trunc(float64(number))
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return true
	default:
		return false
	}
}

// escapeBaseDataLike 执行基础数据，并保持调用方约定的输入、输出和错误边界。
func escapeBaseDataLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "%", `\%`)
	return strings.ReplaceAll(value, "_", `\_`)
}

// baseDataEditableState 执行基础数据状态，并保持调用方约定的输入、输出和错误边界。
func baseDataEditableState(state *string) bool {
	return state == nil || *state == "3" || *state == "6"
}

// requireBaseDataRow 校验并取得基础数据，并保持调用方约定的输入、输出和错误边界。
func requireBaseDataRow(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return ErrConflict
	}
	return nil
}

// writeBaseDataAudit 写入基础数据审计，并保持调用方约定的输入、输出和错误边界。
func writeBaseDataAudit(ctx context.Context, executor sqlExecutor, user model.User, event model.BaseDataAuditEvent, modelCode string, recordID, version int64) error {
	if strings.TrimSpace(event.Module) == "" || strings.TrimSpace(event.Action) == "" {
		return errors.New("base-data audit metadata is required")
	}
	detail, err := json.Marshal(map[string]any{
		"message": event.Detail, "modelCode": modelCode, "businessId": recordID, "version": version,
	})
	if err != nil {
		return err
	}
	_, err = executor.ExecContext(ctx, `INSERT INTO audit_logs(user_id, username, module, action, method, path, ip, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Username, event.Module, event.Action, event.Method, event.Path, event.IP, detail)
	return err
}
