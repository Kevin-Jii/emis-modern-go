package documentstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"emis-unified-go/internal/model"
)

// ErrDocumentSigned 表示文书已签名锁定，不能再编辑/重复签名。
var ErrDocumentSigned = errors.New("document is signed and locked")

// ErrDocumentConflict 携带乐观锁冲突时的最新版本，API 层 409 响应
// 带 latestVersion，前端可直接提示刷新到该版本。
type ErrDocumentConflict struct {
	DocumentID    int64
	LatestVersion int64
}

func (e *ErrDocumentConflict) Error() string {
	return fmt.Sprintf("document %d was modified concurrently; latest version is %d", e.DocumentID, e.LatestVersion)
}

func (e *ErrDocumentConflict) Is(target error) bool { return target == ErrConflict }

// ErrDocumentSignedConflict 携带已签名文书的最新版本（409 带版本）。
type ErrDocumentSignedConflict struct {
	DocumentID    int64
	LatestVersion int64
}

func (e *ErrDocumentSignedConflict) Error() string {
	return fmt.Sprintf("document %d is signed and locked at version %d", e.DocumentID, e.LatestVersion)
}

func (e *ErrDocumentSignedConflict) Is(target error) bool { return target == ErrDocumentSigned }

// ErrDocumentSuperseded 表示文书已被修订件取代，不能再发起修订。
var ErrDocumentSuperseded = errors.New("document has been superseded by an amendment")

// ErrDocumentNotSigned 表示对未签名文书发起修订。
var ErrDocumentNotSigned = errors.New("only a signed document can be revised")

func encodeDocumentTemplateSnapshot(snapshot *model.DocumentTemplateSnapshot) (string, error) {
	if snapshot == nil {
		return "null", nil
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return "", fmt.Errorf("encode template snapshot: %w", err)
	}
	return string(data), nil
}

func decodeDocumentTemplateSnapshot(raw string) *model.DocumentTemplateSnapshot {
	if strings.TrimSpace(raw) == "" || strings.TrimSpace(raw) == "null" {
		return nil
	}
	var snapshot model.DocumentTemplateSnapshot
	if err := json.Unmarshal([]byte(raw), &snapshot); err != nil {
		return nil
	}
	return &snapshot
}

// effectiveDocumentTemplate 返回文书生效模板：有创建快照用快照，
// 历史文书无快照回退当前模板。
func effectiveDocumentTemplate(document model.Document, template model.DocumentTemplate) model.DocumentTemplate {
	if document.TemplateSnapshot != nil {
		return document.TemplateSnapshot.ApplyTo(template)
	}
	return template
}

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
func prepareDocumentContent(template model.DocumentTemplate, input model.DocumentInput, requireComplete bool, previousValues map[string]any) (string, string, error) {
	definitions, err := model.ParseDocumentFieldDefinitions(template.ProtectedFields)
	if err != nil {
		return "", "", fmt.Errorf("%w: 模板字段定义无效：%s", ErrInvalidDocumentCenter, err)
	}
	missing, invalid := model.ValidateDocumentFieldValues(definitions, input.FieldValues, requireComplete)
	contentHTML := input.ContentHTML
	if strings.TrimSpace(contentHTML) == "" {
		composed, composeMissing := model.ComposeDocumentContent(template.BodyHTML, definitions, input.FieldValues)
		if requireComplete {
			missing = append(missing, composeMissing...)
		}
		contentHTML = composed
	}
	// 内嵌字段节点对账：未知/重复/必填缺节点/只读改值拦截，节点
	// 显示文本以 fieldValues 重新生成（签印一致）。
	synced, nodeMissing, nodeInvalid := model.SyncDocumentFieldNodes(
		contentHTML, definitions, input.FieldValues, previousValues, requireComplete)
	missing = append(missing, nodeMissing...)
	invalid = append(invalid, nodeInvalid...)
	if len(missing) > 0 || len(invalid) > 0 {
		return "", "", &ErrDocumentFieldValuesInvalid{
			Missing: uniqueDocumentFieldNames(missing), Invalid: uniqueDocumentFieldNames(invalid),
		}
	}
	contentHTML = synced
	if strings.TrimSpace(contentHTML) == "" {
		return "", "", ErrInvalidDocumentCenter
	}
	fieldValuesJSON, err := encodeDocumentFieldValues(input.FieldValues)
	if err != nil {
		return "", "", ErrInvalidDocumentCenter
	}
	return contentHTML, fieldValuesJSON, nil
}

func uniqueDocumentFieldNames(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}

func insertDocumentVersionSnapshot(ctx context.Context, tx *sql.Tx, projectID, documentID, version int64, title, contentHTML, fieldValuesJSON, status, signatureStatus, changeType, changeReason string, userID int64, userName string) error {
	if signatureStatus == "" {
		signatureStatus = model.DocumentSignatureUnsigned
	}
	if changeType == "" {
		changeType = model.DocumentChangeEdit
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO document_versions
	(project_id, document_id, version, title, content_html, field_values_json, status, signature_status, change_type, change_reason, created_by, created_by_name)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectID, documentID, version, title, contentHTML, fieldValuesJSON, status, signatureStatus, changeType, strings.TrimSpace(changeReason), userID, strings.TrimSpace(userName))
	if err != nil {
		return fmt.Errorf("insert document version snapshot: %w", err)
	}
	return nil
}

// SaveDocumentDraft 编辑器草稿自动保存：只允许未签名文书，状态保持
// DRAFT，乐观锁 version，必填字段可暂缺；同事务写版本快照。
func (s *Store) SaveDocumentDraft(ctx context.Context, projectID, documentID, userID int64, userName string, input model.DocumentDraftInput) (model.Document, error) {
	if projectID <= 0 || documentID <= 0 || input.Version <= 0 {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	current, err := s.GetDocument(ctx, projectID, documentID)
	if err != nil {
		return model.Document{}, err
	}
	if current.SignatureStatus == model.DocumentSignatureSigned {
		return model.Document{}, &ErrDocumentSignedConflict{DocumentID: documentID, LatestVersion: current.Version}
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
	contentHTML, fieldValuesJSON, err := prepareDocumentContent(
		effectiveDocumentTemplate(current, template), model.DocumentInput{
			ContentHTML: input.ContentHTML, FieldValues: input.FieldValues,
		}, false, current.FieldValues)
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
			return model.Document{}, &ErrDocumentSignedConflict{DocumentID: documentID, LatestVersion: latest.Version}
		}
		return model.Document{}, &ErrDocumentConflict{DocumentID: documentID, LatestVersion: latest.Version}
	}
	if err := insertDocumentVersionSnapshot(ctx, tx, projectID, documentID, input.Version+1, title, contentHTML, fieldValuesJSON, "DRAFT", current.SignatureStatus, model.DocumentChangeDraft, current.AmendmentReason, userID, userName); err != nil {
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
		return model.Document{}, &ErrDocumentSignedConflict{DocumentID: documentID, LatestVersion: current.Version}
	}
	if current.Status == "VOID" {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	template, err := s.documentTemplate(ctx, projectID, current.TemplateID)
	if err != nil {
		return model.Document{}, err
	}
	definitions, err := model.ParseDocumentFieldDefinitions(
		effectiveDocumentTemplate(current, template).ProtectedFields)
	if err != nil {
		return model.Document{}, fmt.Errorf("%w: 模板字段定义无效：%s", ErrInvalidDocumentCenter, err)
	}
	missing, invalid := model.ValidateDocumentFieldValues(definitions, current.FieldValues, true)
	// 签名时内嵌节点对账并同步显示文本，签名落库正文与打印一致。
	syncedContent, nodeMissing, nodeInvalid := model.SyncDocumentFieldNodes(
		current.ContentHTML, definitions, current.FieldValues, current.FieldValues, true)
	missing = append(missing, nodeMissing...)
	invalid = append(invalid, nodeInvalid...)
	if len(missing) > 0 || len(invalid) > 0 {
		return model.Document{}, &ErrDocumentFieldValuesInvalid{
			Missing: uniqueDocumentFieldNames(missing), Invalid: uniqueDocumentFieldNames(invalid),
		}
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
	result, err := tx.ExecContext(ctx, `UPDATE documents SET status='FINAL', signature_status='SIGNED', content_html=?,
	 signed_by=?, signed_by_name=?, signed_at=CURRENT_TIMESTAMP(6), signature_image=?,
	 version=version+1, updated_by=?
 WHERE document_id=? AND project_id=? AND version=? AND signature_status<>'SIGNED'`,
		syncedContent, userID, strings.TrimSpace(userName), signatureArg, userID, documentID, projectID, input.Version)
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
	changeType := model.DocumentChangeSign
	if current.AmendmentOf > 0 {
		changeType = model.DocumentChangeReviseSign
	}
	if err := insertDocumentVersionSnapshot(ctx, tx, projectID, documentID, input.Version+1, current.Title, syncedContent, fieldValuesJSON, "FINAL", model.DocumentSignatureSigned, changeType, current.AmendmentReason, userID, userName); err != nil {
		return model.Document{}, err
	}
	if current.AmendmentOf > 0 {
		if err := s.supersedeAmendmentOrigin(ctx, tx, projectID, current, userID, userName); err != nil {
			return model.Document{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return model.Document{}, err
	}
	return s.GetDocument(ctx, projectID, documentID)
}

const documentVersionSelect = `SELECT document_id, version, title, __CONTENT_HTML__,
 COALESCE(field_values_json, '{}'), status, signature_status, change_type, change_reason,
 created_by, created_by_name,
 DATE_FORMAT(create_time, '%Y-%m-%dT%H:%i:%s') FROM document_versions`

func scanDocumentVersion(scanner interface{ Scan(...any) error }) (model.DocumentVersionSnapshot, error) {
	var item model.DocumentVersionSnapshot
	var fieldValues string
	if err := scanner.Scan(&item.DocumentID, &item.Version, &item.Title, &item.ContentHTML,
		&fieldValues, &item.Status, &item.SignatureStatus, &item.ChangeType, &item.ChangeReason,
		&item.CreatedBy, &item.CreatedByName, &item.CreatedAt); err != nil {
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

// ReviseDocument 已签文书修订：fork 一份修订草稿（复制正文/字段
// 值/模板快照/患者信息，带 amendmentOf/baseVersion/reason），原
// 签名件不动；修订草稿重新签名时原原件被 supersede。同一原件已
// 有未签名的修订草稿时直接返回该草稿（幂等，避免并行多份修订）。
func (s *Store) ReviseDocument(ctx context.Context, projectID, documentID, userID int64, userName string, input model.DocumentReviseInput) (model.Document, error) {
	reason := strings.TrimSpace(input.Reason)
	if projectID <= 0 || documentID <= 0 || userID <= 0 || reason == "" {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	if len([]rune(reason)) > 500 {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	current, err := s.GetDocument(ctx, projectID, documentID)
	if err != nil {
		return model.Document{}, err
	}
	if current.Status == "VOID" {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	if current.SignatureStatus != model.DocumentSignatureSigned {
		return model.Document{}, ErrDocumentNotSigned
	}
	if current.SupersededBy > 0 {
		return model.Document{}, ErrDocumentSuperseded
	}
	if input.Version > 0 && input.Version != current.Version {
		return model.Document{}, &ErrDocumentConflict{DocumentID: documentID, LatestVersion: current.Version}
	}
	// 已有打开的修订草稿则返回它。
	var openID int64
	err = s.db.QueryRowContext(ctx, `SELECT document_id FROM documents
	 WHERE project_id=? AND amendment_of=? AND signature_status<>'SIGNED' AND status<>'VOID'
	 ORDER BY document_id DESC LIMIT 1`, projectID, documentID).Scan(&openID)
	if err == nil && openID > 0 {
		return s.GetDocument(ctx, projectID, openID)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return model.Document{}, err
	}
	fieldValuesJSON, err := encodeDocumentFieldValues(current.FieldValues)
	if err != nil {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	templateSnapshotJSON, err := encodeDocumentTemplateSnapshot(current.TemplateSnapshot)
	if err != nil {
		return model.Document{}, ErrInvalidDocumentCenter
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Document{}, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `INSERT INTO documents(project_id, template_id, template_version, title, patient_id, patient_name, visit_no, content_html, field_values_json, template_snapshot_json, status, signature_status, amendment_of, base_version, amendment_reason, version, created_by, updated_by)
 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'DRAFT', 'UNSIGNED', ?, ?, ?, 1, ?, ?)`,
		projectID, current.TemplateID, current.TemplateVersion, current.Title,
		current.PatientID, current.PatientName, current.VisitNo, current.ContentHTML,
		fieldValuesJSON, templateSnapshotJSON, documentID, current.Version, reason, userID, userID)
	if err != nil {
		return model.Document{}, fmt.Errorf("fork document revision: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return model.Document{}, err
	}
	if err := insertDocumentVersionSnapshot(ctx, tx, projectID, id, 1, current.Title,
		current.ContentHTML, fieldValuesJSON, "DRAFT", model.DocumentSignatureUnsigned,
		model.DocumentChangeReviseFork, reason, userID, userName); err != nil {
		return model.Document{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Document{}, err
	}
	return s.GetDocument(ctx, projectID, id)
}

// supersedeAmendmentOrigin 修订件签名后在同一事务内把原签名件标记
// 为已被取代，并给原件补一条 SUPERSEDED 版本快照（原件正文与
// 签名信息原样保留，仅 superseded_by 与 version 推进）。
func (s *Store) supersedeAmendmentOrigin(ctx context.Context, tx *sql.Tx, projectID int64, amendment model.Document, userID int64, userName string) error {
	origin, err := scanDocument(tx.QueryRowContext(ctx,
		documentSelect+` WHERE project_id=? AND document_id=?`, projectID, amendment.AmendmentOf))
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if origin.SupersededBy > 0 && origin.SupersededBy != amendment.ID {
		return &ErrDocumentConflict{DocumentID: origin.ID, LatestVersion: origin.Version}
	}
	if origin.SupersededBy == amendment.ID {
		return nil
	}
	result, err := tx.ExecContext(ctx, `UPDATE documents SET superseded_by=?, version=version+1, updated_by=?
	 WHERE document_id=? AND project_id=? AND version=? AND superseded_by=0`,
		amendment.ID, userID, origin.ID, projectID, origin.Version)
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return &ErrDocumentConflict{DocumentID: origin.ID, LatestVersion: origin.Version}
	}
	fieldValuesJSON, err := encodeDocumentFieldValues(origin.FieldValues)
	if err != nil {
		return ErrInvalidDocumentCenter
	}
	return insertDocumentVersionSnapshot(ctx, tx, projectID, origin.ID, origin.Version+1,
		origin.Title, origin.ContentHTML, fieldValuesJSON, origin.Status,
		origin.SignatureStatus, model.DocumentChangeSuperseded,
		amendment.AmendmentReason, userID, userName)
}
