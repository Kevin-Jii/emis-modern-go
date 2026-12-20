package documentstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"emis-unified-go/internal/model"
)

// GetDocumentTemplateByCode 按项目内唯一 code 读取文书模板，不存在
// 返回 ErrNotFound。
func (s *Store) GetDocumentTemplateByCode(ctx context.Context, projectID int64, code string) (model.DocumentTemplate, error) {
	code = strings.TrimSpace(code)
	if projectID <= 0 || code == "" {
		return model.DocumentTemplate{}, ErrInvalidDocumentCenter
	}
	item, err := scanTemplate(s.db.QueryRowContext(ctx,
		documentTemplateSelect+` WHERE project_id=? AND code=?`, projectID, code))
	if errors.Is(err, sql.ErrNoRows) {
		return model.DocumentTemplate{}, ErrNotFound
	}
	if err != nil {
		return model.DocumentTemplate{}, fmt.Errorf("get document template by code: %w", err)
	}
	item.Permissions, err = s.ListDocumentTemplatePermissions(ctx, projectID, item.ID)
	return item, err
}

// EnsureDocumentTemplate 保证项目内存在指定 code 的模板：已存在（含
// 用户自建/改过的模板）原样返回、绝不覆盖，created=false；不存在时
// 按 input 种子落库为已发布（PUBLISHED）模板，created=true。靠
// uk_document_templates_project_code + INSERT IGNORE 保证并发打印时
// 只种子一份。
func (s *Store) EnsureDocumentTemplate(ctx context.Context, projectID int64, input model.DocumentTemplateInput) (model.DocumentTemplate, bool, error) {
	if !validDocumentTemplateInput(projectID, input, false) {
		return model.DocumentTemplate{}, false, ErrInvalidDocumentCenter
	}
	if existing, err := s.GetDocumentTemplateByCode(ctx, projectID, input.Code); err == nil {
		return existing, false, nil
	} else if !errors.Is(err, ErrNotFound) {
		return model.DocumentTemplate{}, false, err
	}
	margins, err := encodeMargins(input.Margins)
	if err != nil {
		return model.DocumentTemplate{}, false, ErrInvalidDocumentCenter
	}
	protectedFields := make([]model.DocumentTemplateProtectedField, 0)
	if input.ProtectedFields != nil {
		protectedFields = *input.ProtectedFields
	}
	protectedFieldsJSON, err := encodeProtectedFields(protectedFields)
	if err != nil {
		return model.DocumentTemplate{}, false, ErrInvalidDocumentCenter
	}
	templateType, departmentID, departmentName, sortOrder, enabled := documentTemplateMaintenanceDefaults(input)
	result, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO document_templates
	(project_id, code, name, description, template_type, department_id, department_name, sort_order, enabled, protected_fields_json,
	 version, status, paper_size, orientation, margins_json, header_html, footer_html, body_html, print_css, created_by, updated_by)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 'PUBLISHED', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, strings.TrimSpace(input.Code), strings.TrimSpace(input.Name), input.Description,
		templateType, departmentID, departmentName, sortOrder, enabled, protectedFieldsJSON,
		input.PaperSize, input.Orientation, margins, input.HeaderHTML, input.FooterHTML, input.BodyHTML, input.PrintCSS, 0, 0)
	if err != nil {
		return model.DocumentTemplate{}, false, fmt.Errorf("ensure document template: %w", err)
	}
	affected, _ := result.RowsAffected()
	item, err := s.GetDocumentTemplateByCode(ctx, projectID, input.Code)
	if err != nil {
		return model.DocumentTemplate{}, false, err
	}
	return item, affected == 1, nil
}
