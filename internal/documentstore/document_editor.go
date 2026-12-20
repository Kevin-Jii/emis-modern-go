package documentstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"emis-unified-go/internal/model"
)

// ErrDocumentSigned 表示文书已签名锁定，不能再编辑/重复签名。
var ErrDocumentSigned = errors.New("document is signed and locked")

// ErrDocumentFieldValuesInvalid 携带字段校验明细（缺失/无效键名），
// API 层据此返回 422 明细，而不是笼统的字段无效。
type ErrDocumentFieldValuesInvalid struct {
	Missing []string
	Invalid []string
}

func (e *ErrDocumentFieldValuesInvalid) Error() string {
	parts := make([]string, 0, 2)
	if len(e.Missing) > 0 {
		parts = append(parts, "缺少必填字段："+strings.Join(e.Missing, "、"))
	}
	if len(e.Invalid) > 0 {
		parts = append(parts, "字段值无效："+strings.Join(e.Invalid, "、"))
	}
	return strings.Join(parts, "；")
}

// prepareDocumentContent 校验结构化字段值并确定落库正文：
// contentHtml 为空时按模板正文 {{field.<key>}} 组合；
// requireComplete（定稿/签名）时必填字段缺失即报错。
func prepareDocumentContent(template model.DocumentTemplate, input model.DocumentInput, requireComplete bool) (string, string, error) {
	definitions, err := model.ParseDocumentFieldDefinitions(template.ProtectedFields)
	if err != nil {
		return "", "", fmt.Errorf("%w: 模板字段定义无效：%s", ErrInvalidDocumentCenter, err)
	}
	missing, invalid := model.ValidateDocumentFieldValues(definitions, input.FieldValues, requireComplete)
	if len(missing) > 0 || len(invalid) > 0 {
		return "", "", &ErrDocumentFieldValuesInvalid{Missing: missing, Invalid: invalid}
	}
	contentHTML := input.ContentHTML
	if strings.TrimSpace(contentHTML) == "" {
		composed, composeMissing := model.ComposeDocumentContent(template.BodyHTML, definitions, input.FieldValues)
		if requireComplete && len(composeMissing) > 0 {
			return "", "", &ErrDocumentFieldValuesInvalid{Missing: composeMissing}
		}
		contentHTML = composed
	}
	if strings.TrimSpace(contentHTML) == "" {
		return "", "", ErrInvalidDocumentCenter
	}
	fieldValuesJSON, err := encodeDocumentFieldValues(input.FieldValues)
	if err != nil {
		return "", "", ErrInvalidDocumentCenter
	}
	return contentHTML, fieldValuesJSON, nil
}

func insertDocumentVersionSnapshot(ctx context.Context, tx *sql.Tx, projectID, documentID, version int64, title, contentHTML, fieldValuesJSON, status, signatureStatus string, userID int64) error {
	if signatureStatus == "" {
		signatureStatus = model.DocumentSignatureUnsigned
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO document_versions
	(project_id, document_id, version, title, content_html, field_values_json, status, signature_status, created_by)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, documentID, version, title, contentHTML, fieldValuesJSON, status, signatureStatus, userID)
	if err != nil {
		return fmt.Errorf("insert document version snapshot: %w", err)
	}
	return nil
}

// SaveDocumentDraft 编辑器草稿自动保存：只允许未签名文书，状态保持
// DRAFT，乐观锁 version，必填字段可暂缺；同事务写版本快照。
func (s *Store) SaveDocumentDraft(ctx context.Context, projectID, documentID, userID int64, input model.DocumentDraftInput) (model.Document, error) {
	if projectID <= 0 || documentID <= 0 || input.Version <= 0 {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	current, err := s.GetDocument(ctx, projectID, documentID)
	if err != nil {
		return model.Document{}, err
	}
	if current.SignatureStatus == model.DocumentSignatureSigned {
		return model.Document{}, ErrDocumentSigned
	}
	if current.Status == "VOID" {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	template, err := s.documentTemplate(ctx, projectID, current.TemplateID)
	if err != nil {
		return model.Document{}, err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = current.Title
	}
	contentHTML, fieldValuesJSON, err := prepareDocumentContent(template, model.DocumentInput{
		ContentHTML: input.ContentHTML, FieldValues: input.FieldValues,
	}, false)
	if err != nil {
		return model.Document{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Document{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `UPDATE documents SET title=?, content_html=?, field_values_json=?, status='DRAFT', version=version+1, updated_by=?
 WHERE document_id=? AND project_id=? AND version=? AND signature_status<>'SIGNED'`,
		title, contentHTML, fieldValuesJSON, userID, documentID, projectID, input.Version)
	if err != nil {
		return model.Document{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		latest, getErr := s.GetDocument(ctx, projectID, documentID)
		if errors.Is(getErr, ErrNotFound) {
			return model.Document{}, ErrNotFound
		}
		if latest.SignatureStatus == model.DocumentSignatureSigned {
			return model.Document{}, ErrDocumentSigned
		}
		return model.Document{}, ErrConflict
	}
	if err := insertDocumentVersionSnapshot(ctx, tx, projectID, documentID, input.Version+1, title, contentHTML, fieldValuesJSON, "DRAFT", current.SignatureStatus, userID); err != nil {
		return model.Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Document{}, err
	}
	return s.GetDocument(ctx, projectID, documentID)
}

var documentSignatureDataURI = regexp.MustCompile(`(?i)^data:image/(png|jpeg|jpg|gif|svg\+xml);base64,[A-Za-z0-9+/=\s]+$`)

// SignDocument 签名定稿：必填字段完整才可签；签名后状态 FINAL +
// SIGNED 并锁定编辑。signatureImage 可空（仅姓名/时间署名，不造假
// 签名图）；非空必须是图片 data URI。重复签名返回 ErrDocumentSigned。
func (s *Store) SignDocument(ctx context.Context, projectID, documentID, userID int64, userName string, input model.DocumentSignInput) (model.Document, error) {
	if projectID <= 0 || documentID <= 0 || input.Version <= 0 || userID <= 0 {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	signatureImage := strings.TrimSpace(input.SignatureImage)
	if signatureImage != "" && !documentSignatureDataURI.MatchString(signatureImage) {
		return model.Document{}, fmt.Errorf("%w: signatureImage 必须是图片 data URI", ErrInvalidDocumentCenter)
	}
	current, err := s.GetDocument(ctx, projectID, documentID)
	if err != nil {
		return model.Document{}, err
	}
	if current.SignatureStatus == model.DocumentSignatureSigned {
		return model.Document{}, ErrDocumentSigned
	}
	if current.Status == "VOID" {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	template, err := s.documentTemplate(ctx, projectID, current.TemplateID)
	if err != nil {
		return model.Document{}, err
	}
	definitions, err := model.ParseDocumentFieldDefinitions(template.ProtectedFields)
	if err != nil {
		return model.Document{}, fmt.Errorf("%w: 模板字段定义无效：%s", ErrInvalidDocumentCenter, err)
	}
	missing, invalid := model.ValidateDocumentFieldValues(definitions, current.FieldValues, true)
	if len(missing) > 0 || len(invalid) > 0 {
		return model.Document{}, &ErrDocumentFieldValuesInvalid{Missing: missing, Invalid: invalid}
	}
	fieldValuesJSON, err := encodeDocumentFieldValues(current.FieldValues)
	if err != nil {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Document{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var signatureArg any
	if signatureImage != "" {
		signatureArg = signatureImage
	}
	result, err := tx.ExecContext(ctx, `UPDATE documents SET status='FINAL', signature_status='SIGNED',
	 signed_by=?, signed_by_name=?, signed_at=CURRENT_TIMESTAMP(6), signature_image=?,
	 version=version+1, updated_by=?
 WHERE document_id=? AND project_id=? AND version=? AND signature_status<>'SIGNED'`,
		userID, strings.TrimSpace(userName), signatureArg, userID, documentID, projectID, input.Version)
	if err != nil {
		return model.Document{}, err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		latest, getErr := s.GetDocument(ctx, projectID, documentID)
		if errors.Is(getErr, ErrNotFound) {
			return model.Document{}, ErrNotFound
		}
		if latest.SignatureStatus == model.DocumentSignatureSigned {
			return model.Document{}, ErrDocumentSigned
		}
		return model.Document{}, ErrConflict
	}
	if err := insertDocumentVersionSnapshot(ctx, tx, projectID, documentID, input.Version+1, current.Title, current.ContentHTML, fieldValuesJSON, "FINAL", model.DocumentSignatureSigned, userID); err != nil {
		return model.Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Document{}, err
	}
	return s.GetDocument(ctx, projectID, documentID)
}

const documentVersionSelect = `SELECT document_id, version, title, __CONTENT_HTML__,
 COALESCE(field_values_json, '{}'), status, signature_status, created_by,
 DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s') FROM document_versions`

func scanDocumentVersion(scanner interface{ Scan(...any) error }) (model.DocumentVersionSnapshot, error) {
	var item model.DocumentVersionSnapshot
	var fieldValues string
	if err := scanner.Scan(&item.DocumentID, &item.Version, &item.Title, &item.ContentHTML,
		&fieldValues, &item.Status, &item.SignatureStatus, &item.CreatedBy, &item.CreatedAt); err != nil {
		return model.DocumentVersionSnapshot{}, err
	}
	item.FieldValues = decodeDocumentFieldValues(fieldValues)
	return item, nil
}

// ListDocumentVersions 返回版本历史（不带正文），新版本在前。
func (s *Store) ListDocumentVersions(ctx context.Context, projectID, documentID int64) ([]model.DocumentVersionSnapshot, error) {
	if _, err := s.GetDocument(ctx, projectID, documentID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		strings.Replace(documentVersionSelect, "__CONTENT_HTML__", "'' AS content_html", 1)+
			` WHERE project_id=? AND document_id=? ORDER BY version DESC`, projectID, documentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]model.DocumentVersionSnapshot, 0)
	for rows.Next() {
		item, scanErr := scanDocumentVersion(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// GetDocumentVersion 返回指定版本快照（含正文与结构化值）。
func (s *Store) GetDocumentVersion(ctx context.Context, projectID, documentID, version int64) (model.DocumentVersionSnapshot, error) {
	item, err := scanDocumentVersion(s.db.QueryRowContext(ctx,
		strings.Replace(documentVersionSelect, "__CONTENT_HTML__", "content_html", 1)+
			` WHERE project_id=? AND document_id=? AND version=?`, projectID, documentID, version))
	if errors.Is(err, sql.ErrNoRows) {
		return model.DocumentVersionSnapshot{}, ErrNotFound
	}
	return item, err
}
