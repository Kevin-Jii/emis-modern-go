package documentapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/documentstore"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

type documentEditorStoreStub struct {
	template    model.DocumentTemplate
	document    model.Document
	draftErr    error
	signErr     error
	versions    []model.DocumentVersionSnapshot
	draftSeen   model.DocumentDraftInput
	signSeen    model.DocumentSignInput
	reviseSeen  model.DocumentReviseInput
	reviseErr   error
	renderInput model.DocumentRenderInput
	renderHash  string
	rendered    integration.RenderedDocument
}

func (stub *documentEditorStoreStub) ListDocumentTemplates(context.Context, int64) ([]model.DocumentTemplate, error) {
	return nil, nil
}
func (stub *documentEditorStoreStub) ListDocumentTemplatesPage(context.Context, int64, model.DocumentTemplateQuery) (model.DocumentTemplatePage, error) {
	return model.DocumentTemplatePage{}, nil
}
func (stub *documentEditorStoreStub) GetDocumentTemplate(_ context.Context, _, templateID int64) (model.DocumentTemplate, error) {
	if stub.template.ID != templateID {
		return model.DocumentTemplate{}, documentstore.ErrNotFound
	}
	return stub.template, nil
}
func (stub *documentEditorStoreStub) GetDocumentTemplateByCode(_ context.Context, _ int64, code string) (model.DocumentTemplate, error) {
	if stub.template.Code != code {
		return model.DocumentTemplate{}, documentstore.ErrNotFound
	}
	return stub.template, nil
}
func (stub *documentEditorStoreStub) CreateDocumentTemplate(context.Context, int64, int64, model.DocumentTemplateInput) (model.DocumentTemplate, error) {
	return model.DocumentTemplate{}, nil
}
func (stub *documentEditorStoreStub) UpdateDocumentTemplate(context.Context, int64, int64, model.DocumentTemplateInput) (model.DocumentTemplate, error) {
	return model.DocumentTemplate{}, nil
}
func (stub *documentEditorStoreStub) PublishDocumentTemplate(context.Context, int64, int64, int64) (model.DocumentTemplate, error) {
	return model.DocumentTemplate{}, nil
}
func (stub *documentEditorStoreStub) ReplaceDocumentTemplatePermissions(context.Context, int64, int64, []model.DocumentTemplatePermission) ([]model.DocumentTemplatePermission, error) {
	return nil, nil
}
func (stub *documentEditorStoreStub) ListDocuments(context.Context, int64, model.DocumentQuery) (model.DocumentPage, error) {
	return model.DocumentPage{}, nil
}
func (stub *documentEditorStoreStub) GetDocument(_ context.Context, _, documentID int64) (model.Document, error) {
	if stub.document.ID != documentID {
		return model.Document{}, documentstore.ErrNotFound
	}
	return stub.document, nil
}
func (stub *documentEditorStoreStub) CreateDocument(context.Context, int64, int64, string, model.DocumentInput) (model.Document, error) {
	return model.Document{}, nil
}
func (stub *documentEditorStoreStub) UpdateDocument(context.Context, int64, int64, int64, string, model.DocumentInput) (model.Document, error) {
	return model.Document{}, nil
}
func (stub *documentEditorStoreStub) GetDocumentTemplateForRender(ctx context.Context, projectID, templateID int64) (model.DocumentTemplate, error) {
	return stub.GetDocumentTemplate(ctx, projectID, templateID)
}
func (stub *documentEditorStoreStub) SaveDocumentDraft(_ context.Context, _, _, _ int64, _ string, input model.DocumentDraftInput) (model.Document, error) {
	stub.draftSeen = input
	if stub.draftErr != nil {
		return model.Document{}, stub.draftErr
	}
	document := stub.document
	document.Version = input.Version + 1
	document.FieldValues = input.FieldValues
	return document, nil
}
func (stub *documentEditorStoreStub) SignDocument(_ context.Context, _, _, _ int64, _ string, input model.DocumentSignInput) (model.Document, error) {
	stub.signSeen = input
	if stub.signErr != nil {
		return model.Document{}, stub.signErr
	}
	document := stub.document
	document.Status = "FINAL"
	document.SignatureStatus = model.DocumentSignatureSigned
	document.Version = input.Version + 1
	return document, nil
}
func (stub *documentEditorStoreStub) ListDocumentVersions(context.Context, int64, int64) ([]model.DocumentVersionSnapshot, error) {
	return stub.versions, nil
}
func (stub *documentEditorStoreStub) GetDocumentVersion(_ context.Context, _, _, version int64) (model.DocumentVersionSnapshot, error) {
	for _, item := range stub.versions {
		if item.Version == version {
			return item, nil
		}
	}
	return model.DocumentVersionSnapshot{}, documentstore.ErrNotFound
}
func (stub *documentEditorStoreStub) CreateRenderJob(_ context.Context, _ int64, document model.Document, userID int64, input model.DocumentRenderInput, contentHash string) (model.RenderJob, error) {
	stub.renderInput = input
	stub.renderHash = contentHash
	return model.RenderJob{ID: 99, DocumentID: document.ID, Status: "QUEUED",
		DocumentVersion: document.Version, TemplateVersion: document.TemplateVersion,
		ContentHash: contentHash, RequestedBy: userID, Mode: input.Mode,
		SinceVersion: input.SinceVersion, TopBlankMm: input.TopBlankMm, PageRange: input.PageRange}, nil
}
func (stub *documentEditorStoreStub) CompleteRenderJob(_ context.Context, _, _ int64, rendered integration.RenderedDocument) error {
	stub.rendered = rendered
	return nil
}
func (stub *documentEditorStoreStub) FailRenderJob(context.Context, int64, int64, string, string) error {
	return nil
}
func (stub *documentEditorStoreStub) GetRenderJob(context.Context, int64, int64) (model.RenderJob, error) {
	if stub.rendered.Content == nil {
		return model.RenderJob{}, nil
	}
	return model.RenderJob{ID: 99, Status: "COMPLETED", HasOutput: true,
		ContentType: stub.rendered.ContentType, FileName: stub.rendered.FileName,
		OutputSize: int64(len(stub.rendered.Content)),
		PageCount:  model.CountPDFPages(stub.rendered.Content),
		Mode:       stub.renderInput.Mode, SinceVersion: stub.renderInput.SinceVersion,
		TopBlankMm: stub.renderInput.TopBlankMm, PageRange: stub.renderInput.PageRange,
		ContentHash: stub.renderHash}, nil
}
func (stub *documentEditorStoreStub) ReviseDocument(_ context.Context, _, documentID, _ int64, _ string, input model.DocumentReviseInput) (model.Document, error) {
	stub.reviseSeen = input
	if stub.reviseErr != nil {
		return model.Document{}, stub.reviseErr
	}
	return model.Document{ID: 72, TemplateID: stub.document.TemplateID, Title: stub.document.Title,
		Status: "DRAFT", SignatureStatus: model.DocumentSignatureUnsigned, Version: 1,
		AmendmentOf: documentID, BaseVersion: stub.document.Version, AmendmentReason: input.Reason}, nil
}
func (stub *documentEditorStoreStub) ListRenderJobs(context.Context, int64, model.RenderJobQuery) (model.RenderJobPage, error) {
	return model.RenderJobPage{}, nil
}
func (stub *documentEditorStoreStub) ReadRenderJobOutput(context.Context, int64, int64) (model.RenderJob, []byte, error) {
	return model.RenderJob{}, nil, nil
}
func (stub *documentEditorStoreStub) ListGradeforms(context.Context, int64, model.User, model.GradeformQuery) (model.GradeformPage, error) {
	return model.GradeformPage{}, nil
}
func (stub *documentEditorStoreStub) GetGradeform(context.Context, int64, string, int64, model.User) (model.GradeformRecord, error) {
	return model.GradeformRecord{}, nil
}
func (stub *documentEditorStoreStub) CreateGradeformAudited(context.Context, int64, string, model.User, model.GradeformInput, model.GradeformAuditEvent) (model.GradeformRecord, error) {
	return model.GradeformRecord{}, nil
}
func (stub *documentEditorStoreStub) UpdateGradeformAudited(context.Context, int64, string, int64, model.User, model.GradeformInput, model.GradeformAuditEvent) (model.GradeformRecord, error) {
	return model.GradeformRecord{}, nil
}
func (stub *documentEditorStoreStub) DeleteGradeformAudited(context.Context, int64, string, int64, int64, model.User, model.GradeformAuditEvent) error {
	return nil
}

func documentEditorTestHandler(stub *documentEditorStoreStub) http.Handler {
	user := model.User{
		ID: 7, RealName: "王医生",
		ProjectPermissions: map[int64][]string{12: {
			authz.BusinessCode(12, model.DocumentCenterModuleCode,
				authz.PermissionMaskCode(authz.PermQuery|authz.PermCreate|authz.PermUpdate)),
		}},
	}
	server := New(stub, integration.Adapters{}, func(*http.Request) (model.User, bool) { return user, true }, nil)
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	return router
}

func documentEditorFixture() *documentEditorStoreStub {
	return &documentEditorStoreStub{
		template: model.DocumentTemplate{
			ID: 41, ProjectID: 12, Code: "ER-NOTE", Name: "急诊病历", Enabled: true,
			Version: 2, Status: "PUBLISHED", BodyHTML: `<p>{{field.chiefComplaint}}</p>`,
			ProtectedFields: []model.DocumentTemplateProtectedField{
				{"key": "chiefComplaint", "label": "主诉", "type": "textarea", "section": "病史", "required": true},
				{"key": "sex", "label": "性别", "type": "select", "dictionaryType": "SEX"},
				{"key": "allergy", "label": "过敏史", "type": "select", "options": []any{
					map[string]any{"label": "无", "value": "none"},
				}},
			},
		},
		document: model.Document{
			ID: 71, ProjectID: 12, TemplateID: 41, Title: "急诊病历-张三",
			Status: "DRAFT", SignatureStatus: model.DocumentSignatureUnsigned, Version: 3,
			FieldValues: map[string]any{"chiefComplaint": "腹痛"},
		},
		versions: []model.DocumentVersionSnapshot{
			{DocumentID: 71, Version: 3, Title: "急诊病历-张三", Status: "DRAFT", SignatureStatus: "UNSIGNED", CreatedBy: 7},
		},
	}
}

func TestDocumentEditorBootstrapReturnsFieldsAndOptionSources(t *testing.T) {
	handler := documentEditorTestHandler(documentEditorFixture())
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet,
		"/api/v1/projects/12/document-center/editor/bootstrap?documentId=71", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Data model.DocumentEditorBootstrap `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	bootstrap := response.Data
	if len(bootstrap.Fields) != 3 || len(bootstrap.Sections) != 1 || bootstrap.Sections[0] != "病史" ||
		!bootstrap.Editable || bootstrap.Document == nil || bootstrap.Document.ID != 71 {
		t.Fatalf("unexpected bootstrap: %+v", bootstrap)
	}
	if len(bootstrap.OptionSources) != 2 ||
		bootstrap.OptionSources[0].SourceType != "dictionary" || bootstrap.OptionSources[0].DictionaryType != "SEX" ||
		bootstrap.OptionSources[1].SourceType != "static" {
		t.Fatalf("option sources wrong: %+v", bootstrap.OptionSources)
	}
	if !strings.Contains(bootstrap.Print.RenderPath, "/documents/{documentId}/render") {
		t.Fatalf("print path missing: %+v", bootstrap.Print)
	}
}

func TestDocumentEditorDraftSignAndVersionFlow(t *testing.T) {
	stub := documentEditorFixture()
	handler := documentEditorTestHandler(stub)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut,
		"/api/v1/projects/12/document-center/documents/71/draft",
		strings.NewReader(`{"version":3,"fieldValues":{"chiefComplaint":"腹痛加重"}}`)))
	if recorder.Code != http.StatusOK || stub.draftSeen.FieldValues["chiefComplaint"] != "腹痛加重" {
		t.Fatalf("draft failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/12/document-center/documents/71/sign",
		strings.NewReader(`{"version":4}`)))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"signatureStatus":"SIGNED"`) {
		t.Fatalf("sign failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet,
		"/api/v1/projects/12/document-center/documents/71/versions/3", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("version detail failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestDocumentEditorSignedAndIncompleteErrors(t *testing.T) {
	stub := documentEditorFixture()
	stub.draftErr = documentstore.ErrDocumentSigned
	stub.signErr = &documentstore.ErrDocumentFieldValuesInvalid{Missing: []string{"chiefComplaint"}}
	handler := documentEditorTestHandler(stub)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut,
		"/api/v1/projects/12/document-center/documents/71/draft",
		strings.NewReader(`{"version":3,"fieldValues":{}}`)))
	if recorder.Code != http.StatusConflict || !strings.Contains(recorder.Body.String(), "DOCUMENT_SIGNED") {
		t.Fatalf("signed draft must conflict: status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/12/document-center/documents/71/sign",
		strings.NewReader(`{"version":3}`)))
	if recorder.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(recorder.Body.String(), "DOCUMENT_FIELDS_INCOMPLETE") ||
		!strings.Contains(recorder.Body.String(), "chiefComplaint") {
		t.Fatalf("incomplete sign must be explicit: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

type documentPrintStub struct {
	lastRequest integration.PrintRequest
	pdf         []byte
}

func (stub *documentPrintStub) Render(_ context.Context, request integration.PrintRequest) (integration.RenderedDocument, error) {
	stub.lastRequest = request
	return integration.RenderedDocument{
		ContentType: "application/pdf", FileName: "doc.pdf", Content: stub.pdf,
	}, nil
}
func (stub *documentPrintStub) Submit(context.Context, integration.PrintRequest) (integration.PrintJob, error) {
	return integration.PrintJob{}, nil
}

func documentEditorRenderHandler(stub *documentEditorStoreStub, printStub *documentPrintStub) http.Handler {
	user := model.User{
		ID: 7, RealName: "王医生",
		ProjectPermissions: map[int64][]string{12: {
			authz.BusinessCode(12, model.DocumentCenterModuleCode,
				authz.PermissionMaskCode(authz.PermQuery|authz.PermCreate|authz.PermUpdate)),
			authz.BusinessCode(12, model.DocumentCenterModuleCode, "RENDER"),
		}},
	}
	server := New(stub, integration.Adapters{Print: printStub},
		func(*http.Request) (model.User, bool) { return user, true }, nil)
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	return router
}

func TestDocumentReviseForkAndConflictLatestVersion(t *testing.T) {
	stub := documentEditorFixture()
	stub.document.SignatureStatus = model.DocumentSignatureSigned
	handler := documentEditorTestHandler(stub)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/12/document-center/documents/71/revise",
		strings.NewReader(`{"version":3,"reason":"主诉记录有误"}`)))
	if recorder.Code != http.StatusCreated ||
		!strings.Contains(recorder.Body.String(), `"amendmentOf":71`) ||
		!strings.Contains(recorder.Body.String(), `"baseVersion":3`) ||
		stub.reviseSeen.Reason != "主诉记录有误" {
		t.Fatalf("revise fork failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/12/document-center/documents/71/revise",
		strings.NewReader(`{"version":3}`)))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("revise without reason must be 400: status=%d", recorder.Code)
	}

	// 409 必须带最新 version。
	stub.draftErr = &documentstore.ErrDocumentConflict{DocumentID: 71, LatestVersion: 9}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut,
		"/api/v1/projects/12/document-center/documents/71/draft",
		strings.NewReader(`{"version":3,"fieldValues":{}}`)))
	if recorder.Code != http.StatusConflict ||
		!strings.Contains(recorder.Body.String(), `"latestVersion":9`) {
		t.Fatalf("conflict must carry latestVersion: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestDocumentRenderContinuationAndSignatureInjection(t *testing.T) {
	stub := documentEditorFixture()
	stub.document.Version = 5
	stub.document.ContentHTML = `<p>第一段</p><p>新增段：<span data-field-key="chiefComplaint">旧文本</span></p>`
	stub.document.FieldValues = map[string]any{"chiefComplaint": "腹痛加重"}
	stub.document.SignatureStatus = model.DocumentSignatureSigned
	stub.document.SignedByName = "王医生"
	stub.document.SignedAt = "2026-12-21T10:00:00"
	stub.versions = []model.DocumentVersionSnapshot{
		{DocumentID: 71, Version: 3, ContentHTML: `<p>第一段</p>`,
			FieldValues: map[string]any{"chiefComplaint": "腹痛"}},
	}
	printStub := &documentPrintStub{pdf: []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Size 2 >>\n%%EOF\n")}
	handler := documentEditorRenderHandler(stub, printStub)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/12/document-center/documents/71/render",
		strings.NewReader(`{"mode":"continuation","sinceVersion":3,"topBlankMm":40}`)))
	if recorder.Code != http.StatusOK {
		t.Fatalf("continuation render failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	body := printStub.lastRequest.Parameters["bodyHtml"]
	if strings.Contains(body, "<p>第一段</p>") || !strings.Contains(body, "新增段") ||
		!strings.Contains(body, "腹痛加重") || strings.Contains(body, "旧文本") ||
		!strings.Contains(body, "height:40mm") || !strings.Contains(body, "王医生") {
		t.Fatalf("continuation body wrong: %s", body)
	}
	if printStub.lastRequest.Parameters["headerHtml"] != "" ||
		printStub.lastRequest.Parameters["signedByName"] != "王医生" {
		t.Fatalf("continuation must suppress header and inject signature: %+v", printStub.lastRequest.Parameters)
	}
	if stub.renderInput.Mode != "continuation" || stub.renderHash == "" ||
		!strings.Contains(recorder.Body.String(), `"mode":"continuation"`) ||
		!strings.Contains(recorder.Body.String(), `"sinceVersion":3`) {
		t.Fatalf("render job trace missing: input=%+v body=%s", stub.renderInput, recorder.Body.String())
	}

	// sinceVersion 等于当前版本：422 无新增。
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/12/document-center/documents/71/render",
		strings.NewReader(`{"mode":"continuation","sinceVersion":5}`)))
	if recorder.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(recorder.Body.String(), "CONTINUATION_NO_NEW_CONTENT") {
		t.Fatalf("continuation without new content must be 422: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}
