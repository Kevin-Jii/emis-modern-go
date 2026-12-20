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
	template  model.DocumentTemplate
	document  model.Document
	draftErr  error
	signErr   error
	versions  []model.DocumentVersionSnapshot
	draftSeen model.DocumentDraftInput
	signSeen  model.DocumentSignInput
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
func (stub *documentEditorStoreStub) CreateDocument(context.Context, int64, int64, model.DocumentInput) (model.Document, error) {
	return model.Document{}, nil
}
func (stub *documentEditorStoreStub) UpdateDocument(context.Context, int64, int64, int64, model.DocumentInput) (model.Document, error) {
	return model.Document{}, nil
}
func (stub *documentEditorStoreStub) GetDocumentTemplateForRender(ctx context.Context, projectID, templateID int64) (model.DocumentTemplate, error) {
	return stub.GetDocumentTemplate(ctx, projectID, templateID)
}
func (stub *documentEditorStoreStub) SaveDocumentDraft(_ context.Context, _, _, _ int64, input model.DocumentDraftInput) (model.Document, error) {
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
func (stub *documentEditorStoreStub) CreateRenderJob(context.Context, int64, int64, int64) (model.RenderJob, error) {
	return model.RenderJob{}, nil
}
func (stub *documentEditorStoreStub) CompleteRenderJob(context.Context, int64, int64, integration.RenderedDocument) error {
	return nil
}
func (stub *documentEditorStoreStub) FailRenderJob(context.Context, int64, int64, string, string) error {
	return nil
}
func (stub *documentEditorStoreStub) GetRenderJob(context.Context, int64, int64) (model.RenderJob, error) {
	return model.RenderJob{}, nil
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
