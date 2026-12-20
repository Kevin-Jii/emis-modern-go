// Package store（存储）提供的能力包括：数据持久化、项目隔离、事务与审计处理能力。
//
// 文件名称：document_center.go
// 功能说明：负责文档中心相关的数据查询、事务写入、项目隔离和审计落库。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package documentstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

var ErrInvalidDocumentCenter = errors.New("document center input is invalid")

const documentTemplateSelect = `SELECT template_id, project_id, code, name,
 COALESCE(description, ''), COALESCE(template_type, ''), department_id, COALESCE(department_name, ''),
 sort_order, enabled, COALESCE(protected_fields_json, JSON_ARRAY()), version, status, paper_size, orientation,
 COALESCE(margins_json, '{}'), COALESCE(header_html, ''), COALESCE(footer_html, ''), body_html, print_css,
 DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'), DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
 FROM document_templates`

const documentSelect = `SELECT document_id, project_id, template_id, template_version,
	 title, patient_id, patient_name, visit_no, content_html,
	 COALESCE(field_values_json, '{}'), status, signature_status, signed_by, signed_by_name,
	 COALESCE(DATE_FORMAT(signed_at, '%Y-%m-%dT%H:%i:%s'), ''), COALESCE(signature_image, ''),
	 amendment_of, base_version, amendment_reason, superseded_by,
	 COALESCE(template_snapshot_json, 'null'),
	 version, created_by, updated_by,
	 DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'), DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
	 FROM documents`

// 列表不回正文/签名图（占位空串），结构化值与签名状态照常返回供编辑器列表展示。
const documentListSelect = `SELECT document_id, project_id, template_id, template_version,
	 title, patient_id, patient_name, visit_no, '' AS content_html,
	 COALESCE(field_values_json, '{}'), status, signature_status, signed_by, signed_by_name,
	 COALESCE(DATE_FORMAT(signed_at, '%Y-%m-%dT%H:%i:%s'), ''),
	 CASE WHEN signature_image IS NULL OR signature_image='' THEN '' ELSE 'present' END,
	 amendment_of, base_version, amendment_reason, superseded_by,
	 'null' AS template_snapshot_json,
	 version, created_by, updated_by,
	 DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'), DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s')
	 FROM documents`

const renderJobSelect = `SELECT job_id, project_id, document_id, status,
 document_version, template_version, content_hash, page_count, requested_by,
 render_mode, since_version, top_blank_mm, page_range, error_code,
 error_message, content_type, file_name, COALESCE(OCTET_LENGTH(output_blob), 0),
 DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s'), DATE_FORMAT(update_time, '%Y-%m-%dT%H:%i:%s'),
 COALESCE(DATE_FORMAT(completed_at, '%Y-%m-%dT%H:%i:%s'), '')
 FROM document_render_jobs`

// encodeMargins 把页面边距配置编码为 JSON；未提供配置时写入空对象而不是 NULL。
func encodeMargins(margins map[string]any) (string, error) {
	if margins == nil {
		return "{}", nil
	}
	data, err := json.Marshal(margins)
	if err != nil {
		return "", fmt.Errorf("encode margins: %w", err)
	}
	return string(data), nil
}

// decodeMargins 把数据库中的边距 JSON 解码为映射，格式损坏或结果为空时回退为空对象。
func decodeMargins(raw string) map[string]any {
	margins := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &margins); err != nil || margins == nil {
		return map[string]any{}
	}
	return margins
}

// encodeProtectedFields 编码字段，并保持调用方约定的输入、输出和错误边界。
func encodeProtectedFields(fields []model.DocumentTemplateProtectedField) (string, error) {
	if fields == nil {
		fields = make([]model.DocumentTemplateProtectedField, 0)
	}
	data, err := json.Marshal(fields)
	if err != nil {
		return "", fmt.Errorf("encode protected fields: %w", err)
	}
	return string(data), nil
}

// decodeProtectedFields 解码字段，并保持调用方约定的输入、输出和错误边界。
func decodeProtectedFields(raw string) []model.DocumentTemplateProtectedField {
	fields := make([]model.DocumentTemplateProtectedField, 0)
	if err := json.Unmarshal([]byte(raw), &fields); err != nil || fields == nil {
		return make([]model.DocumentTemplateProtectedField, 0)
	}
	return fields
}

// scanTemplate 扫描并转换模板，并保持调用方约定的输入、输出和错误边界。
func scanTemplate(scanner interface{ Scan(...any) error }) (model.DocumentTemplate, error) {
	var item model.DocumentTemplate
	var margins, protectedFields string
	if err := scanner.Scan(&item.ID, &item.ProjectID, &item.Code, &item.Name, &item.Description,
		&item.TemplateType, &item.DepartmentID, &item.DepartmentName, &item.SortOrder, &item.Enabled, &protectedFields,
		&item.Version, &item.Status, &item.PaperSize, &item.Orientation, &margins,
		&item.HeaderHTML, &item.FooterHTML, &item.BodyHTML, &item.PrintCSS, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.DocumentTemplate{}, err
	}
	item.Margins = decodeMargins(margins)
	item.ProtectedFields = decodeProtectedFields(protectedFields)
	return item, nil
}

// scanDocument 扫描并转换文档，并保持调用方约定的输入、输出和错误边界。
func scanDocument(scanner interface{ Scan(...any) error }) (model.Document, error) {
	var item model.Document
	var fieldValues, templateSnapshot string
	if err := scanner.Scan(&item.ID, &item.ProjectID, &item.TemplateID, &item.TemplateVersion,
		&item.Title, &item.PatientID, &item.PatientName, &item.VisitNo, &item.ContentHTML,
		&fieldValues, &item.Status, &item.SignatureStatus, &item.SignedBy, &item.SignedByName,
		&item.SignedAt, &item.SignatureImage,
		&item.AmendmentOf, &item.BaseVersion, &item.AmendmentReason, &item.SupersededBy,
		&templateSnapshot,
		&item.Version, &item.CreatedBy, &item.UpdatedBy, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.Document{}, err
	}
	item.FieldValues = decodeDocumentFieldValues(fieldValues)
	item.TemplateSnapshot = decodeDocumentTemplateSnapshot(templateSnapshot)
	item.SignatureImagePresent = item.SignatureImage != ""
	if item.SignatureImage == "present" {
		// 列表查询的占位标记，不把假图片数据回给前端。
		item.SignatureImage = ""
	}
	if item.SignatureStatus == "" {
		item.SignatureStatus = model.DocumentSignatureUnsigned
	}
	return item, nil
}

func decodeDocumentFieldValues(raw string) map[string]any {
	values := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
		return map[string]any{}
	}
	return values
}

func encodeDocumentFieldValues(values map[string]any) (string, error) {
	if values == nil {
		return "{}", nil
	}
	data, err := json.Marshal(values)
	if err != nil {
		return "", fmt.Errorf("encode field values: %w", err)
	}
	return string(data), nil
}

// scanRenderJob 扫描并转换渲染任务，并保持调用方约定的输入、输出和错误边界。
func scanRenderJob(scanner interface{ Scan(...any) error }) (model.RenderJob, error) {
	var job model.RenderJob
	var contentType, fileName, errorCode, errorMessage sql.NullString
	if err := scanner.Scan(&job.ID, &job.ProjectID, &job.DocumentID, &job.Status,
		&job.DocumentVersion, &job.TemplateVersion, &job.ContentHash, &job.PageCount,
		&job.RequestedBy, &job.Mode, &job.SinceVersion, &job.TopBlankMm, &job.PageRange,
		&errorCode, &errorMessage, &contentType, &fileName, &job.OutputSize,
		&job.CreatedAt, &job.UpdatedAt, &job.CompletedAt); err != nil {
		return model.RenderJob{}, err
	}
	job.ErrorCode = errorCode.String
	job.ErrorMessage = errorMessage.String
	job.ContentType = contentType.String
	job.FileName = fileName.String
	job.HasOutput = job.OutputSize > 0
	return job, nil
}

// ListDocumentTemplates 查询文档模板，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDocumentTemplates(ctx context.Context, projectID int64) ([]model.DocumentTemplate, error) {
	items, _, err := s.listDocumentTemplates(ctx, projectID, model.DocumentTemplateQuery{}, false)
	return items, err
}

// ListDocumentTemplatesPage 查询文档模板页面，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDocumentTemplatesPage(ctx context.Context, projectID int64, query model.DocumentTemplateQuery) (model.DocumentTemplatePage, error) {
	if projectID <= 0 || query.DepartmentID < 0 || query.PageNum < 0 || query.PageSize < 0 || query.PageSize > 100 {
		return model.DocumentTemplatePage{}, ErrInvalidDocumentCenter
	}
	if query.PageNum == 0 {
		query.PageNum = 1
	}
	if query.PageSize == 0 {
		query.PageSize = 20
	}
	items, total, err := s.listDocumentTemplates(ctx, projectID, query, true)
	if err != nil {
		return model.DocumentTemplatePage{}, err
	}
	return model.DocumentTemplatePage{Rows: items, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// listDocumentTemplates 查询文档模板，并保持调用方约定的输入、输出和错误边界。
func (s *Store) listDocumentTemplates(ctx context.Context, projectID int64, query model.DocumentTemplateQuery, paginated bool) ([]model.DocumentTemplate, int, error) {
	where, args := documentTemplateWhere(projectID, query)
	total := 0
	if paginated {
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM document_templates WHERE `+where, args...).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count document templates: %w", err)
		}
		if total == 0 {
			return make([]model.DocumentTemplate, 0), 0, nil
		}
	}
	listArgs := append([]any{}, args...)
	querySQL := documentTemplateSelect + ` WHERE ` + where + ` ORDER BY sort_order, template_id`
	if paginated {
		querySQL += ` LIMIT ? OFFSET ?`
		listArgs = append(listArgs, query.PageSize, (query.PageNum-1)*query.PageSize)
	}
	rows, err := s.db.QueryContext(ctx, querySQL, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list document templates: %w", err)
	}
	items := make([]model.DocumentTemplate, 0)
	for rows.Next() {
		item, scanErr := scanTemplate(rows)
		if scanErr != nil {
			_ = rows.Close()
			return nil, 0, fmt.Errorf("scan document template: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if !paginated {
		total = len(items)
	}
	permissionsByTemplate, err := s.listDocumentTemplatePermissionsByProject(ctx, projectID)
	if err != nil {
		return nil, 0, err
	}
	for index := range items {
		permissions, ok := permissionsByTemplate[items[index].ID]
		if !ok {
			permissions = make([]model.DocumentTemplatePermission, 0)
		}
		items[index].Permissions = permissions
	}
	return items, total, nil
}

// documentTemplateWhere 执行文档模板筛选条件，并保持调用方约定的输入、输出和错误边界。
func documentTemplateWhere(projectID int64, query model.DocumentTemplateQuery) (string, []any) {
	where := []string{"project_id=?"}
	args := []any{projectID}
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		where = append(where, "(code LIKE ? OR name LIKE ? OR description LIKE ?)")
		args = append(args, like, like, like)
	}
	if templateType := strings.TrimSpace(query.TemplateType); templateType != "" {
		where = append(where, "template_type=?")
		args = append(args, templateType)
	}
	if query.DepartmentID > 0 {
		where = append(where, "department_id=?")
		args = append(args, query.DepartmentID)
	}
	if status := strings.TrimSpace(query.Status); status != "" {
		where = append(where, "status=?")
		args = append(args, status)
	}
	if query.Enabled != nil {
		where = append(where, "enabled=?")
		args = append(args, *query.Enabled)
	}
	return strings.Join(where, " AND "), args
}

// documentTemplate 执行文档模板，并保持调用方约定的输入、输出和错误边界。
func (s *Store) documentTemplate(ctx context.Context, projectID, templateID int64) (model.DocumentTemplate, error) {
	item, err := scanTemplate(s.db.QueryRowContext(ctx, documentTemplateSelect+` WHERE project_id=? AND template_id=?`, projectID, templateID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.DocumentTemplate{}, ErrNotFound
	}
	if err != nil {
		return model.DocumentTemplate{}, fmt.Errorf("get document template: %w", err)
	}
	item.Permissions, err = s.ListDocumentTemplatePermissions(ctx, projectID, templateID)
	return item, err
}

// GetDocumentTemplate 读取文档模板，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetDocumentTemplate(ctx context.Context, projectID, templateID int64) (model.DocumentTemplate, error) {
	return s.documentTemplate(ctx, projectID, templateID)
}

// GetDocumentTemplateForRender 读取文档模板渲染，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetDocumentTemplateForRender(ctx context.Context, projectID, templateID int64) (model.DocumentTemplate, error) {
	return s.GetDocumentTemplate(ctx, projectID, templateID)
}

// CreateDocumentTemplate 创建文档模板，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateDocumentTemplate(ctx context.Context, projectID, userID int64, input model.DocumentTemplateInput) (model.DocumentTemplate, error) {
	if !validDocumentTemplateInput(projectID, input, false) {
		return model.DocumentTemplate{}, ErrInvalidDocumentCenter
	}
	margins, err := encodeMargins(input.Margins)
	if err != nil {
		return model.DocumentTemplate{}, ErrInvalidDocumentCenter
	}
	protectedFields := make([]model.DocumentTemplateProtectedField, 0)
	if input.ProtectedFields != nil {
		protectedFields = *input.ProtectedFields
	}
	protectedFieldsJSON, err := encodeProtectedFields(protectedFields)
	if err != nil {
		return model.DocumentTemplate{}, ErrInvalidDocumentCenter
	}
	if _, err := model.ParseDocumentFieldDefinitions(protectedFields); err != nil {
		return model.DocumentTemplate{}, fmt.Errorf("%w: %s", ErrInvalidDocumentCenter, err)
	}
	templateType, departmentID, departmentName, sortOrder, enabled := documentTemplateMaintenanceDefaults(input)
	result, err := s.db.ExecContext(ctx, `INSERT INTO document_templates
	(project_id, code, name, description, template_type, department_id, department_name, sort_order, enabled, protected_fields_json,
	 version, status, paper_size, orientation, margins_json, header_html, footer_html, body_html, print_css, created_by, updated_by)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 'DRAFT', ?, ?, ?, ?, ?, ?, ?, ?, ?)`, projectID, strings.TrimSpace(input.Code), strings.TrimSpace(input.Name), input.Description,
		templateType, departmentID, departmentName, sortOrder, enabled, protectedFieldsJSON,
		input.PaperSize, input.Orientation, margins, input.HeaderHTML, input.FooterHTML, input.BodyHTML, input.PrintCSS, userID, userID)
	if err != nil {
		return model.DocumentTemplate{}, fmt.Errorf("create document template: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return model.DocumentTemplate{}, err
	}
	return s.documentTemplate(ctx, projectID, id)
}

// UpdateDocumentTemplate 更新文档模板，并保持调用方约定的输入、输出和错误边界。
func (s *Store) UpdateDocumentTemplate(ctx context.Context, projectID, userID int64, input model.DocumentTemplateInput) (model.DocumentTemplate, error) {
	if !validDocumentTemplateInput(projectID, input, true) {
		return model.DocumentTemplate{}, ErrInvalidDocumentCenter
	}
	margins, err := encodeMargins(input.Margins)
	if err != nil {
		return model.DocumentTemplate{}, ErrInvalidDocumentCenter
	}
	var protectedFieldsJSON any
	if input.ProtectedFields != nil {
		if _, err := model.ParseDocumentFieldDefinitions(*input.ProtectedFields); err != nil {
			return model.DocumentTemplate{}, fmt.Errorf("%w: %s", ErrInvalidDocumentCenter, err)
		}
		encoded, encodeErr := encodeProtectedFields(*input.ProtectedFields)
		if encodeErr != nil {
			return model.DocumentTemplate{}, ErrInvalidDocumentCenter
		}
		protectedFieldsJSON = encoded
	}
	result, err := s.db.ExecContext(ctx, `UPDATE document_templates SET code=?, name=?, description=?,
	 template_type=COALESCE(?, template_type), department_id=COALESCE(?, department_id), department_name=COALESCE(?, department_name),
	 sort_order=COALESCE(?, sort_order), enabled=COALESCE(?, enabled), protected_fields_json=COALESCE(?, protected_fields_json),
	 paper_size=?, orientation=?, margins_json=?, header_html=?, footer_html=?, body_html=?, print_css=?, version=version+1, updated_by=?
 WHERE template_id=? AND project_id=? AND version=?`, strings.TrimSpace(input.Code), strings.TrimSpace(input.Name), input.Description,
		trimmedOptionalString(input.TemplateType), optionalInt64(input.DepartmentID), trimmedOptionalString(input.DepartmentName), optionalInt(input.SortOrder), optionalBool(input.Enabled), protectedFieldsJSON,
		input.PaperSize, input.Orientation, margins, input.HeaderHTML, input.FooterHTML, input.BodyHTML, input.PrintCSS, userID, input.ID, projectID, input.Version)
	if err != nil {
		return model.DocumentTemplate{}, fmt.Errorf("update document template: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		if _, getErr := s.documentTemplate(ctx, projectID, input.ID); errors.Is(getErr, ErrNotFound) {
			return model.DocumentTemplate{}, ErrNotFound
		}
		return model.DocumentTemplate{}, ErrConflict
	}
	return s.documentTemplate(ctx, projectID, input.ID)
}

// validDocumentTemplateInput 执行文档模板输入，并保持调用方约定的输入、输出和错误边界。
func validDocumentTemplateInput(projectID int64, input model.DocumentTemplateInput, update bool) bool {
	if projectID <= 0 || strings.TrimSpace(input.Code) == "" || strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.BodyHTML) == "" {
		return false
	}
	if update && (input.ID <= 0 || input.Version <= 0) {
		return false
	}
	if input.DepartmentID != nil && *input.DepartmentID < 0 {
		return false
	}
	return input.SortOrder == nil || *input.SortOrder >= 0
}

// documentTemplateMaintenanceDefaults 执行文档模板维护，并保持调用方约定的输入、输出和错误边界。
func documentTemplateMaintenanceDefaults(input model.DocumentTemplateInput) (string, int64, string, int, bool) {
	templateType := ""
	if input.TemplateType != nil {
		templateType = strings.TrimSpace(*input.TemplateType)
	}
	departmentID := int64(0)
	if input.DepartmentID != nil {
		departmentID = *input.DepartmentID
	}
	departmentName := ""
	if input.DepartmentName != nil {
		departmentName = strings.TrimSpace(*input.DepartmentName)
	}
	sortOrder := 0
	if input.SortOrder != nil {
		sortOrder = *input.SortOrder
	}
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	return templateType, departmentID, departmentName, sortOrder, enabled
}

// trimmedOptionalString 把可选文本转换为数据库参数，保留 nil 语义并清理非空值两端空白。
func trimmedOptionalString(value *string) any {
	if value == nil {
		return nil
	}
	return strings.TrimSpace(*value)
}

// optionalInt64 把可选 int64 指针转换为数据库参数，空指针对应 NULL。
func optionalInt64(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

// optionalInt 把可选 int 指针转换为数据库参数，空指针对应 NULL。
func optionalInt(value *int) any {
	if value == nil {
		return nil
	}
	return *value
}

// optionalBool 把可选布尔指针转换为数据库参数，空指针对应 NULL。
func optionalBool(value *bool) any {
	if value == nil {
		return nil
	}
	return *value
}

// PublishDocumentTemplate 执行文档模板，并保持调用方约定的输入、输出和错误边界。
func (s *Store) PublishDocumentTemplate(ctx context.Context, projectID, templateID, userID int64) (model.DocumentTemplate, error) {
	result, err := s.db.ExecContext(ctx, `UPDATE document_templates SET status='PUBLISHED', version=version+1, updated_by=? WHERE template_id=? AND project_id=?`, userID, templateID, projectID)
	if err != nil {
		return model.DocumentTemplate{}, fmt.Errorf("publish document template: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return model.DocumentTemplate{}, ErrNotFound
	}
	return s.documentTemplate(ctx, projectID, templateID)
}

// ListDocumentTemplatePermissions 查询文档模板权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Store) ListDocumentTemplatePermissions(ctx context.Context, projectID, templateID int64) ([]model.DocumentTemplatePermission, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT role_id, permission_mask FROM document_template_permissions WHERE project_id=? AND template_id=? ORDER BY role_id`, projectID, templateID)
	if err != nil {
		return nil, fmt.Errorf("list document template permissions: %w", err)
	}
	defer rows.Close()
	permissions := make([]model.DocumentTemplatePermission, 0)
	for rows.Next() {
		var permission model.DocumentTemplatePermission
		if err := rows.Scan(&permission.RoleID, &permission.PermissionMask); err != nil {
			return nil, err
		}
		permissions = append(permissions, permission)
	}
	return permissions, rows.Err()
}

// listDocumentTemplatePermissionsByProject 查询文档模板权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Store) listDocumentTemplatePermissionsByProject(ctx context.Context, projectID int64) (map[int64][]model.DocumentTemplatePermission, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT template_id, role_id, permission_mask
		FROM document_template_permissions WHERE project_id=? ORDER BY template_id, role_id`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list document template permissions: %w", err)
	}
	defer rows.Close()
	permissions := make(map[int64][]model.DocumentTemplatePermission)
	for rows.Next() {
		var templateID int64
		var permission model.DocumentTemplatePermission
		if err := rows.Scan(&templateID, &permission.RoleID, &permission.PermissionMask); err != nil {
			return nil, err
		}
		permissions[templateID] = append(permissions[templateID], permission)
	}
	return permissions, rows.Err()
}

// ReplaceDocumentTemplatePermissions 执行文档模板权限，严格限定当前项目和用户数据范围，避免跨项目或越权访问。
func (s *Store) ReplaceDocumentTemplatePermissions(ctx context.Context, projectID, templateID int64, permissions []model.DocumentTemplatePermission) ([]model.DocumentTemplatePermission, error) {
	if projectID <= 0 || templateID <= 0 {
		return nil, ErrInvalidDocumentCenter
	}
	if _, err := s.documentTemplate(ctx, projectID, templateID); errors.Is(err, ErrNotFound) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	for _, permission := range permissions {
		if permission.RoleID <= 0 || !authz.IsPermissionMaskCode(permission.PermissionMask) {
			return nil, ErrInvalidDocumentCenter
		}
		// role_id is an external platform identifier; the emergency database does not query roles.
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM document_template_permissions WHERE project_id=? AND template_id=?`, projectID, templateID); err != nil {
		return nil, err
	}
	for _, permission := range permissions {
		if _, err := tx.ExecContext(ctx, `INSERT INTO document_template_permissions(project_id, template_id, role_id, permission_mask) VALUES (?, ?, ?, ?)`, projectID, templateID, permission.RoleID, permission.PermissionMask); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListDocumentTemplatePermissions(ctx, projectID, templateID)
}

// ListDocuments 查询文档，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListDocuments(ctx context.Context, projectID int64, query model.DocumentQuery) (model.DocumentPage, error) {
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 || query.PageSize > 100 {
		query.PageSize = 20
	}
	where := []string{"project_id=?"}
	args := []any{projectID}
	if query.TemplateID > 0 {
		where = append(where, "template_id=?")
		args = append(args, query.TemplateID)
	}
	if query.PatientID > 0 {
		where = append(where, "patient_id=?")
		args = append(args, query.PatientID)
	}
	if query.VisitNo != "" {
		where = append(where, "visit_no=?")
		args = append(args, query.VisitNo)
	}
	if query.Status != "" {
		where = append(where, "status=?")
		args = append(args, query.Status)
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM documents WHERE `+whereSQL, args...).Scan(&total); err != nil {
		return model.DocumentPage{}, err
	}
	args = append(args, query.PageSize, (query.PageNum-1)*query.PageSize)
	rows, err := s.db.QueryContext(ctx, documentListSelect+` WHERE `+whereSQL+` ORDER BY update_time DESC, document_id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return model.DocumentPage{}, err
	}
	defer rows.Close()
	items := make([]model.Document, 0)
	for rows.Next() {
		item, scanErr := scanDocument(rows)
		if scanErr != nil {
			return model.DocumentPage{}, scanErr
		}
		items = append(items, item)
	}
	return model.DocumentPage{Rows: items, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, rows.Err()
}

// GetDocument 读取文档，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetDocument(ctx context.Context, projectID, documentID int64) (model.Document, error) {
	item, err := scanDocument(s.db.QueryRowContext(ctx, documentSelect+` WHERE project_id=? AND document_id=?`, projectID, documentID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Document{}, ErrNotFound
	}
	return item, err
}

// validateDocumentPatient 校验文档患者，并保持调用方约定的输入、输出和错误边界。
func (s *Store) validateDocumentPatient(ctx context.Context, projectID, patientID int64) error {
	if patientID <= 0 {
		return nil
	}
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM patients WHERE patient_id=? AND project_id=? LIMIT 1`, patientID, projectID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidDocumentCenter
	}
	return err
}

// CreateDocument 创建文档：校验结构化字段值、落作者，并同事务写
// 版本 1 快照。contentHtml 为空但给了 fieldValues 时按模板正文组合。
func (s *Store) CreateDocument(ctx context.Context, projectID, userID int64, userName string, input model.DocumentInput) (model.Document, error) {
	if projectID <= 0 || input.TemplateID <= 0 || strings.TrimSpace(input.Title) == "" ||
		(strings.TrimSpace(input.ContentHTML) == "" && len(input.FieldValues) == 0) {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	template, err := s.documentTemplate(ctx, projectID, input.TemplateID)
	if err != nil {
		return model.Document{}, err
	}
	if input.TemplateVersion > 0 && input.TemplateVersion != template.Version {
		return model.Document{}, ErrConflict
	}
	if err := s.validateDocumentPatient(ctx, projectID, input.PatientID); err != nil {
		return model.Document{}, err
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "DRAFT"
	}
	if !validDocumentStatus(status) {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	contentHTML, fieldValuesJSON, err := prepareDocumentContent(template, input, status == "FINAL", nil)
	if err != nil {
		return model.Document{}, err
	}
	templateSnapshotJSON, err := encodeDocumentTemplateSnapshot(model.NewDocumentTemplateSnapshot(template))
	if err != nil {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Document{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `INSERT INTO documents(project_id, template_id, template_version, title, patient_id, patient_name, visit_no, content_html, field_values_json, template_snapshot_json, status, version, created_by, updated_by)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`, projectID, input.TemplateID, template.Version, strings.TrimSpace(input.Title), input.PatientID, strings.TrimSpace(input.PatientName), strings.TrimSpace(input.VisitNo), contentHTML, fieldValuesJSON, templateSnapshotJSON, status, userID, userID)
	if err != nil {
		return model.Document{}, fmt.Errorf("create document: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return model.Document{}, err
	}
	if err := insertDocumentVersionSnapshot(ctx, tx, projectID, id, 1, strings.TrimSpace(input.Title), contentHTML, fieldValuesJSON, status, model.DocumentSignatureUnsigned, model.DocumentChangeCreate, "", userID, userName); err != nil {
		return model.Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Document{}, err
	}
	return s.GetDocument(ctx, projectID, id)
}

// UpdateDocument 更新文档：已签名文书锁定（ErrDocumentSigned），
// 乐观锁 version 不符返回 ErrConflict；同事务写新版本快照。
func (s *Store) UpdateDocument(ctx context.Context, projectID, documentID, userID int64, userName string, input model.DocumentInput) (model.Document, error) {
	if projectID <= 0 || documentID <= 0 || input.TemplateID <= 0 || input.Version <= 0 || strings.TrimSpace(input.Title) == "" ||
		(strings.TrimSpace(input.ContentHTML) == "" && len(input.FieldValues) == 0) {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	current, err := s.GetDocument(ctx, projectID, documentID)
	if err != nil {
		return model.Document{}, err
	}
	if current.SignatureStatus == model.DocumentSignatureSigned {
		return model.Document{}, &ErrDocumentSignedConflict{DocumentID: documentID, LatestVersion: current.Version}
	}
	template, err := s.documentTemplate(ctx, projectID, input.TemplateID)
	if err != nil {
		return model.Document{}, err
	}
	// 同模板编辑以创建时固化的快照为准；换模板才重新固化快照。
	sameTemplate := input.TemplateID == current.TemplateID
	effectiveTemplate := template
	snapshot := model.NewDocumentTemplateSnapshot(template)
	if sameTemplate && current.TemplateSnapshot != nil {
		effectiveTemplate = current.TemplateSnapshot.ApplyTo(template)
		snapshot = current.TemplateSnapshot
	}
	if input.TemplateVersion > 0 && input.TemplateVersion != effectiveTemplate.Version {
		return model.Document{}, &ErrDocumentConflict{LatestVersion: current.Version, DocumentID: documentID}
	}
	if err := s.validateDocumentPatient(ctx, projectID, input.PatientID); err != nil {
		return model.Document{}, err
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "DRAFT"
	}
	if !validDocumentStatus(status) {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	contentHTML, fieldValuesJSON, err := prepareDocumentContent(effectiveTemplate, input, status == "FINAL", current.FieldValues)
	if err != nil {
		return model.Document{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Document{}, err
	}
	defer func() { _ = tx.Rollback() }()
	templateSnapshotJSON, err := encodeDocumentTemplateSnapshot(snapshot)
	if err != nil {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	result, err := tx.ExecContext(ctx, `UPDATE documents SET template_id=?, template_version=?, title=?, patient_id=?, patient_name=?, visit_no=?, content_html=?, field_values_json=?, template_snapshot_json=?, status=?, version=version+1, updated_by=?
 WHERE document_id=? AND project_id=? AND version=? AND signature_status<>'SIGNED'`, input.TemplateID, effectiveTemplate.Version, strings.TrimSpace(input.Title), input.PatientID, strings.TrimSpace(input.PatientName), strings.TrimSpace(input.VisitNo), contentHTML, fieldValuesJSON, templateSnapshotJSON, status, userID, documentID, projectID, input.Version)
	if err != nil {
		return model.Document{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		latest, getErr := s.GetDocument(ctx, projectID, documentID)
		if errors.Is(getErr, ErrNotFound) {
			return model.Document{}, ErrNotFound
		}
		if latest.SignatureStatus == model.DocumentSignatureSigned {
			return model.Document{}, &ErrDocumentSignedConflict{DocumentID: documentID, LatestVersion: latest.Version}
		}
		return model.Document{}, &ErrDocumentConflict{DocumentID: documentID, LatestVersion: latest.Version}
	}
	if err := insertDocumentVersionSnapshot(ctx, tx, projectID, documentID, input.Version+1, strings.TrimSpace(input.Title), contentHTML, fieldValuesJSON, status, current.SignatureStatus, model.DocumentChangeEdit, current.AmendmentReason, userID, userName); err != nil {
		return model.Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Document{}, err
	}
	return s.GetDocument(ctx, projectID, documentID)
}

// CreateRenderJob 创建渲染任务，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CreateRenderJob(ctx context.Context, projectID int64, document model.Document, userID int64, input model.DocumentRenderInput, contentHash string) (model.RenderJob, error) {
	if _, err := s.GetDocument(ctx, projectID, document.ID); err != nil {
		return model.RenderJob{}, err
	}
	mode := input.Mode
	if mode == "" {
		mode = model.DocumentRenderModeFull
	}
	result, err := s.db.ExecContext(ctx, `INSERT INTO document_render_jobs(project_id, document_id, document_version, template_version, content_hash, render_mode, since_version, top_blank_mm, page_range, status, requested_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'QUEUED', ?)`,
		projectID, document.ID, document.Version, document.TemplateVersion, contentHash, mode, input.SinceVersion, input.TopBlankMm, input.PageRange, userID)
	if err != nil {
		return model.RenderJob{}, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return model.RenderJob{}, err
	}
	return s.GetRenderJob(ctx, projectID, id)
}

// CompleteRenderJob 完成渲染任务，并保持调用方约定的输入、输出和错误边界。
func (s *Store) CompleteRenderJob(ctx context.Context, projectID, jobID int64, rendered integration.RenderedDocument) error {
	result, err := s.db.ExecContext(ctx, `UPDATE document_render_jobs SET status='COMPLETED', content_type=?, file_name=?, output_blob=?, page_count=?, error_code=NULL, error_message=NULL, completed_at=CURRENT_TIMESTAMP(6) WHERE job_id=? AND project_id=? AND status='QUEUED'`, rendered.ContentType, rendered.FileName, rendered.Content, model.CountPDFPages(rendered.Content), jobID, projectID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

// FailRenderJob 执行渲染任务，并保持调用方约定的输入、输出和错误边界。
func (s *Store) FailRenderJob(ctx context.Context, projectID, jobID int64, errorCode, message string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE document_render_jobs SET status='FAILED', error_code=?, error_message=?, completed_at=CURRENT_TIMESTAMP(6) WHERE job_id=? AND project_id=? AND status='QUEUED'`, errorCode, message, jobID, projectID)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

// ListRenderJobs 查询渲染任务，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ListRenderJobs(ctx context.Context, projectID int64, query model.RenderJobQuery) (model.RenderJobPage, error) {
	if query.PageNum <= 0 {
		query.PageNum = 1
	}
	if query.PageSize <= 0 || query.PageSize > 100 {
		query.PageSize = 30
	}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM document_render_jobs WHERE project_id=?`, projectID).Scan(&total); err != nil {
		return model.RenderJobPage{}, err
	}
	rows, err := s.db.QueryContext(ctx, renderJobSelect+` WHERE project_id=? ORDER BY create_time DESC, job_id DESC LIMIT ? OFFSET ?`,
		projectID, query.PageSize, (query.PageNum-1)*query.PageSize)
	if err != nil {
		return model.RenderJobPage{}, err
	}
	defer rows.Close()
	items := make([]model.RenderJob, 0)
	for rows.Next() {
		item, scanErr := scanRenderJob(rows)
		if scanErr != nil {
			return model.RenderJobPage{}, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return model.RenderJobPage{}, err
	}
	return model.RenderJobPage{Rows: items, Total: total, PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// GetRenderJob 读取渲染任务，并保持调用方约定的输入、输出和错误边界。
func (s *Store) GetRenderJob(ctx context.Context, projectID, jobID int64) (model.RenderJob, error) {
	job, err := scanRenderJob(s.db.QueryRowContext(ctx, renderJobSelect+` WHERE project_id=? AND job_id=?`, projectID, jobID))
	if errors.Is(err, sql.ErrNoRows) {
		return model.RenderJob{}, ErrNotFound
	}
	if err != nil {
		return model.RenderJob{}, err
	}
	return job, nil
}

// ReadRenderJobOutput 读取渲染任务，并保持调用方约定的输入、输出和错误边界。
func (s *Store) ReadRenderJobOutput(ctx context.Context, projectID, jobID int64) (model.RenderJob, []byte, error) {
	job, err := s.GetRenderJob(ctx, projectID, jobID)
	if err != nil {
		return model.RenderJob{}, nil, err
	}
	var output []byte
	if err := s.db.QueryRowContext(ctx, `SELECT output_blob FROM document_render_jobs WHERE project_id=? AND job_id=?`, projectID, jobID).Scan(&output); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.RenderJob{}, nil, ErrNotFound
		}
		return model.RenderJob{}, nil, err
	}
	return job, output, nil
}

// validDocumentStatus 执行文档状态，并保持调用方约定的输入、输出和错误边界。
func validDocumentStatus(status string) bool {
	switch status {
	case "DRAFT", "FINAL", "VOID":
		return true
	default:
		return false
	}
}
