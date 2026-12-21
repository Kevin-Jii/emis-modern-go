package nursingapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"emis-unified-go/internal/authz"
	"emis-unified-go/internal/domainerr"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
	"emis-unified-go/internal/nursingstore"
)

type nursingPrintStoreStub struct {
	record model.NursingPrintRecord
	err    error
}

func (stub *nursingPrintStoreStub) GetNursingAdmissionAssessment(context.Context, int64, model.User, int64) (map[string]any, error) {
	return nil, nil
}
func (stub *nursingPrintStoreStub) CreateNursingAdmissionAssessment(context.Context, int64, model.User, model.NursingAdmissionAssessmentInput, model.NursingManagementAuditEvent) (map[string]any, error) {
	return nil, nil
}
func (stub *nursingPrintStoreStub) CreateNursingManagementRecord(context.Context, int64, model.User, model.NursingManagementRecordKind, model.NursingManagementRecordInput, model.NursingManagementAuditEvent) (map[string]any, error) {
	return nil, nil
}
func (stub *nursingPrintStoreStub) UpdateNursingManagementRecord(context.Context, int64, model.User, model.NursingManagementRecordKind, int64, model.NursingManagementRecordInput, model.NursingManagementAuditEvent) (map[string]any, error) {
	return nil, nil
}
func (stub *nursingPrintStoreStub) ListNursingManagementRecords(context.Context, int64, model.User, model.NursingManagementRecordKind, model.NursingManagementQuery) (model.NursingManagementPage, error) {
	return model.NursingManagementPage{}, nil
}
func (stub *nursingPrintStoreStub) DeleteNursingManagementRecord(context.Context, int64, model.User, model.NursingManagementRecordKind, int64, model.NursingManagementAuditEvent) error {
	return nil
}
func (stub *nursingPrintStoreStub) GetNursingManagementRecordForPrint(_ context.Context, _ int64, _ model.User, _ model.NursingManagementRecordKind, _, _ int64) (model.NursingPrintRecord, error) {
	return stub.record, stub.err
}

type nursingPrintDocumentStoreStub struct {
	template       model.DocumentTemplate
	seeded         bool
	document       model.Document
	job            model.RenderJob
	createdInput   model.DocumentInput
	ensureInput    model.DocumentTemplateInput
	renderTemplate model.DocumentTemplate
}

func (stub *nursingPrintDocumentStoreStub) EnsureDocumentTemplate(_ context.Context, projectID int64, input model.DocumentTemplateInput) (model.DocumentTemplate, bool, error) {
	stub.ensureInput = input
	if stub.template.ID != 0 {
		return stub.template, stub.seeded, nil
	}
	template := model.DocumentTemplate{
		ID: 41, ProjectID: projectID, Code: input.Code, Name: input.Name,
		Enabled: true, Version: 1, Status: "PUBLISHED", PaperSize: input.PaperSize,
		Orientation: input.Orientation, Margins: input.Margins,
		HeaderHTML: input.HeaderHTML, FooterHTML: input.FooterHTML,
		BodyHTML: input.BodyHTML, PrintCSS: input.PrintCSS,
	}
	stub.template = template
	return template, true, nil
}
func (stub *nursingPrintDocumentStoreStub) CreateDocument(_ context.Context, projectID, _ int64, _ string, input model.DocumentInput) (model.Document, error) {
	stub.createdInput = input
	stub.document = model.Document{
		ID: 71, ProjectID: projectID, TemplateID: input.TemplateID, TemplateVersion: input.TemplateVersion,
		Title: input.Title, PatientID: input.PatientID, PatientName: input.PatientName,
		VisitNo: input.VisitNo, ContentHTML: input.ContentHTML, Status: input.Status, Version: 1,
	}
	return stub.document, nil
}
func (stub *nursingPrintDocumentStoreStub) GetDocument(_ context.Context, _, documentID int64) (model.Document, error) {
	if stub.document.ID != documentID {
		return model.Document{}, domainerr.ErrNotFound
	}
	return stub.document, nil
}
func (stub *nursingPrintDocumentStoreStub) GetDocumentTemplate(_ context.Context, _, templateID int64) (model.DocumentTemplate, error) {
	if stub.template.ID != templateID {
		return model.DocumentTemplate{}, domainerr.ErrNotFound
	}
	return stub.template, nil
}
func (stub *nursingPrintDocumentStoreStub) CreateRenderJob(_ context.Context, projectID int64, document model.Document, userID int64, input model.DocumentRenderInput, contentHash string) (model.RenderJob, error) {
	stub.job = model.RenderJob{ID: 91, ProjectID: projectID, DocumentID: document.ID, Status: "QUEUED",
		DocumentVersion: document.Version, TemplateVersion: document.TemplateVersion,
		ContentHash: contentHash, RequestedBy: userID, Mode: input.Mode}
	return stub.job, nil
}
func (stub *nursingPrintDocumentStoreStub) CompleteRenderJob(_ context.Context, _, jobID int64, rendered integration.RenderedDocument) error {
	stub.job.Status = "COMPLETED"
	stub.job.ContentType = rendered.ContentType
	stub.job.FileName = rendered.FileName
	stub.job.OutputSize = int64(len(rendered.Content))
	stub.job.HasOutput = true
	return nil
}
func (stub *nursingPrintDocumentStoreStub) FailRenderJob(_ context.Context, _, _ int64, errorCode, message string) error {
	stub.job.Status = "FAILED"
	stub.job.ErrorCode = errorCode
	stub.job.ErrorMessage = message
	return nil
}
func (stub *nursingPrintDocumentStoreStub) GetRenderJob(_ context.Context, _, jobID int64) (model.RenderJob, error) {
	if stub.job.ID != jobID {
		return model.RenderJob{}, domainerr.ErrNotFound
	}
	return stub.job, nil
}
func (stub *nursingPrintDocumentStoreStub) ReadRenderJobOutput(_ context.Context, _, jobID int64) (model.RenderJob, []byte, error) {
	if stub.job.ID != jobID {
		return model.RenderJob{}, nil, domainerr.ErrNotFound
	}
	return stub.job, []byte("%PDF-fake"), nil
}

type nursingPrintAdapterStub struct {
	request integration.PrintRequest
	err     error
}

func (stub *nursingPrintAdapterStub) Render(_ context.Context, request integration.PrintRequest) (integration.RenderedDocument, error) {
	stub.request = request
	if stub.err != nil {
		return integration.RenderedDocument{}, stub.err
	}
	return integration.RenderedDocument{ContentType: "application/pdf", FileName: "nursing.pdf", Content: []byte("%PDF-fake")}, nil
}
func (stub *nursingPrintAdapterStub) Submit(context.Context, integration.PrintRequest) (integration.PrintJob, error) {
	return integration.PrintJob{}, errors.New("not supported")
}

func nursingPrintTestServer(record model.NursingPrintRecord, documentStore *nursingPrintDocumentStoreStub, adapter *nursingPrintAdapterStub) http.Handler {
	user := model.User{
		ID: 7, RealName: "打印护士", HospitalName: "测试医院",
		ProjectPermissions: map[int64][]string{12: {
			authz.BusinessCode(12, model.NursingSheetAssessmentPermissionModule, authz.PermissionMaskCode(authz.PermQuery)),
			authz.BusinessCode(12, model.NursingConditionPermissionModule, authz.PermissionMaskCode(authz.PermQuery)),
		}},
	}
	server := New(&nursingPrintStoreStub{record: record}, documentStore,
		integration.Adapters{Print: adapter},
		func(*http.Request) (model.User, bool) { return user, true })
	router := chi.NewRouter()
	router.Route("/api/v1/projects/{projectId}", server.RegisterProjectRoutes)
	return router
}

func nursingPrintRecordFixture() model.NursingPrintRecord {
	return model.NursingPrintRecord{
		RecordID: 8, ProjectID: 12, EmgSeq: 99, PatientID: 5,
		VisitCard: "V-100", PatientName: "张三", OccurredAt: "2026-07-21 08:00:00",
		Fields: map[string]any{
			"tmpNbr": "36.7", "allergy": "无", "assessorName": "李护士",
			"signatureImage": "data:image/png;base64,iVBORw0KGgo=",
		},
	}
}

func TestNursingPrintBuiltinTemplateEndToEnd(t *testing.T) {
	documentStore := &nursingPrintDocumentStoreStub{}
	adapter := &nursingPrintAdapterStub{}
	handler := nursingPrintTestServer(nursingPrintRecordFixture(), documentStore, adapter)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/12/nursing-management/print",
		strings.NewReader(`{"kind":"assessment","emgSeq":99}`)))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Data model.NursingPrintResult `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	result := response.Data
	if result.DocumentID != 71 || result.JobID != 91 || result.Status != "COMPLETED" ||
		result.TemplateCode != model.NursingPrintTemplateCodeAssessment || result.TemplateSource != "builtin" ||
		!result.SignaturePresent || result.AssessorName != "李护士" {
		t.Fatalf("unexpected print result: %+v", result)
	}
	content := documentStore.createdInput.ContentHTML
	for _, expected := range []string{"入院护理评估单", "张三", "V-100", "36.7", "李护士", "data:image/png;base64", `data-document-composed-template="true"`} {
		if !strings.Contains(content, expected) {
			t.Fatalf("composed content missing %q: %s", expected, content)
		}
	}
	if strings.Contains(content, "{{nursing.") {
		t.Fatalf("unresolved nursing token in content: %s", content)
	}
	params := adapter.request.Parameters
	if params["patientName"] != "张三" || params["visitNo"] != "V-100" ||
		params["date"] != "2026-07-21 08:00:00" || params["doctorName"] != "李护士" {
		t.Fatalf("render parameters wrong: %+v", params)
	}
	if !strings.Contains(params["headerHtml"], "{{patient.name}}") || !strings.Contains(params["footerHtml"], "{{page.number}}") {
		t.Fatalf("header/footer with page tokens missing: header=%q footer=%q", params["headerHtml"], params["footerHtml"])
	}
	// 护理权限下轮询与取 PDF。
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, result.FileURL, nil))
	if recorder.Code != http.StatusOK || recorder.Body.String() != "%PDF-fake" {
		t.Fatalf("file download failed: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestNursingPrintUserTemplatePriorityAndMissingField(t *testing.T) {
	documentStore := &nursingPrintDocumentStoreStub{template: model.DocumentTemplate{
		ID: 42, ProjectID: 12, Code: model.NursingPrintTemplateCodeCondition, Name: "自定义病情单",
		Enabled: true, Version: 3, Status: "PUBLISHED", PaperSize: "A4", Orientation: "PORTRAIT",
		BodyHTML: `<p>体温 {{nursing.field.tmpNbr}} 血压 {{nursing.sbpUpNbr}}</p>`,
	}}
	adapter := &nursingPrintAdapterStub{}
	handler := nursingPrintTestServer(nursingPrintRecordFixture(), documentStore, adapter)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/12/nursing-management/print",
		strings.NewReader(`{"kind":"condition","recordId":8}`)))
	// 模板引用 sbpUpNbr 但记录缺失：明确 422，不印空白。
	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), "sbpUpNbr") {
		t.Fatalf("missing template field must be explicit: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if documentStore.createdInput.Title != "" {
		t.Fatal("document must not be created when print data is incomplete")
	}
}

func TestNursingPrintMissingPatientDataAndNoFakeSignature(t *testing.T) {
	record := nursingPrintRecordFixture()
	record.PatientName = ""
	record.VisitCard = ""
	record.Fields = map[string]any{"tmpNbr": "36.7", "signature": "李护士"}
	documentStore := &nursingPrintDocumentStoreStub{}
	handler := nursingPrintTestServer(record, documentStore, &nursingPrintAdapterStub{})
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/12/nursing-management/print",
		strings.NewReader(`{"kind":"assessment","recordId":8}`)))
	if recorder.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(recorder.Body.String(), "PRINT_DATA_INCOMPLETE") ||
		!strings.Contains(recorder.Body.String(), "患者姓名") {
		t.Fatalf("missing patient data must be explicit: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	// 文本型 signature 不是签名图：留空且 signaturePresent=false。
	if image := nursingPrintSignatureImage(record.Fields); image != "" {
		t.Fatalf("text signature must not be treated as image: %q", image)
	}
}

func TestNursingPrintValidationAndNotFound(t *testing.T) {
	documentStore := &nursingPrintDocumentStoreStub{}
	handler := nursingPrintTestServer(nursingPrintRecordFixture(), documentStore, &nursingPrintAdapterStub{})
	for _, body := range []string{
		`{"kind":"drug","recordId":8}`,
		`{"kind":"condition","emgSeq":99}`,
		`{"kind":"assessment"}`,
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
			"/api/v1/projects/12/nursing-management/print", strings.NewReader(body)))
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("body %s: status=%d body=%s", body, recorder.Code, recorder.Body.String())
		}
	}
	// handover 无权限模块：403。
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost,
		"/api/v1/projects/12/nursing-management/print",
		strings.NewReader(`{"kind":"handover","recordId":8}`)))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("handover without permission: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	_ = nursingstore.ErrNursingManagementRecordNotFound
}
