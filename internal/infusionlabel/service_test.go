package infusionlabel

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

type repositoryStub struct {
	metadata []map[string]any
	err      error
}

func (r *repositoryStub) RecordInfusionLabelAudit(_ context.Context, _ model.User, _ AuditEvent, metadata map[string]any) error {
	copyMetadata := make(map[string]any, len(metadata))
	for key, value := range metadata {
		copyMetadata[key] = value
	}
	r.metadata = append(r.metadata, copyMetadata)
	return r.err
}

type hisStub struct {
	page       integration.InfusionLabelPage
	listErrs   []error
	listCalls  int
	sortCalls  int
	markCalls  int
	lastQuery  integration.InfusionLabelQuery
	lastSort   integration.InfusionLabelSortRequest
	lastMarked integration.InfusionLabelsPrintedRequest
	sortErr    error
	markErr    error
}

func (h *hisStub) GetEncounter(context.Context, string) (integration.Encounter, error) {
	return integration.Encounter{}, nil
}

func (h *hisStub) ListOrders(context.Context, string) ([]integration.ClinicalOrder, error) {
	return nil, nil
}

func (h *hisStub) ListCharges(context.Context, string) ([]integration.Charge, error) {
	return nil, nil
}

func (h *hisStub) CreateEmergencyRegistration(context.Context, integration.EmergencyRegistrationRequest) (integration.Encounter, error) {
	return integration.Encounter{}, nil
}

func (h *hisStub) ListInfusionLabels(_ context.Context, query integration.InfusionLabelQuery) (integration.InfusionLabelPage, error) {
	h.lastQuery = query
	call := h.listCalls
	h.listCalls++
	if call < len(h.listErrs) && h.listErrs[call] != nil {
		return integration.InfusionLabelPage{}, h.listErrs[call]
	}
	return h.page, nil
}

func (h *hisStub) UpdateInfusionLabelSort(_ context.Context, request integration.InfusionLabelSortRequest) error {
	h.sortCalls++
	h.lastSort = request
	return h.sortErr
}

func (h *hisStub) MarkInfusionLabelsPrinted(_ context.Context, request integration.InfusionLabelsPrintedRequest) error {
	h.markCalls++
	h.lastMarked = request
	return h.markErr
}

type printStub struct {
	rendered    integration.RenderedDocument
	job         integration.PrintJob
	renderCalls int
	submitCalls int
	lastRequest integration.PrintRequest
	err         error
}

func (p *printStub) Render(_ context.Context, request integration.PrintRequest) (integration.RenderedDocument, error) {
	p.renderCalls++
	p.lastRequest = request
	return p.rendered, p.err
}

func (p *printStub) Submit(_ context.Context, request integration.PrintRequest) (integration.PrintJob, error) {
	p.submitCalls++
	p.lastRequest = request
	return p.job, p.err
}

func TestListRetriesHISReadAndRejectsWiderUpstreamRows(t *testing.T) {
	repository := &repositoryStub{}
	his := &hisStub{
		listErrs: []error{errors.New("temporary upstream failure")},
		page: integration.InfusionLabelPage{Total: 2, Rows: []integration.InfusionLabel{
			validExternalLabel("RX-1", 7, 20), validExternalLabel("RX-2", 9, 21),
		}},
	}
	service := NewService(repository, his, &printStub{}, ExternalPolicy{HISMaxRetries: 1, RetryDelay: time.Nanosecond})
	page, err := service.List(context.Background(), 12, scopedUser(), Query{ExecutionDate: "2026-07-21"}, AuditEvent{})
	if err != nil {
		t.Fatal(err)
	}
	if his.listCalls != 2 || len(page.Rows) != 1 || page.Rows[0].PrescriptionNumber != "RX-1" || page.Total != 1 {
		t.Fatalf("unexpected scoped page or retry count: page=%#v calls=%d", page, his.listCalls)
	}
	if !reflect.DeepEqual(his.lastQuery.Scope.AllowedDepartmentIDs, []int64{7}) || his.lastQuery.ProjectID != 12 {
		t.Fatalf("query did not carry project row scope: %#v", his.lastQuery)
	}
	if len(repository.metadata) < 2 || repository.metadata[0]["outcome"] != "ATTEMPTED" {
		t.Fatalf("list audit was not recorded: %#v", repository.metadata)
	}
}

func TestUpdateSortChecksRowScopeAndNeverRetriesMutation(t *testing.T) {
	his := &hisStub{page: integration.InfusionLabelPage{Rows: []integration.InfusionLabel{validExternalLabel("RX-1", 7, 20)}}}
	service := NewService(&repositoryStub{}, his, &printStub{}, ExternalPolicy{HISMaxRetries: 5})
	err := service.UpdateSort(context.Background(), 12, "RX-1", scopedUser(), SortInput{SortOrder: 3}, AuditEvent{})
	if err != nil {
		t.Fatal(err)
	}
	if his.sortCalls != 1 || his.lastSort.SortOrder != 3 || his.lastSort.OperatorEmployeeNo != "N001" {
		t.Fatalf("unexpected HIS sort mutation: calls=%d request=%#v", his.sortCalls, his.lastSort)
	}

	his.sortErr = errors.New("mutation failed")
	err = service.UpdateSort(context.Background(), 12, "RX-1", scopedUser(), SortInput{SortOrder: 4}, AuditEvent{})
	if err == nil || his.sortCalls != 2 {
		t.Fatalf("failed mutation must run once per request: calls=%d err=%v", his.sortCalls, err)
	}

	his.page.Rows = []integration.InfusionLabel{validExternalLabel("RX-1", 9, 20)}
	err = service.UpdateSort(context.Background(), 12, "RX-1", scopedUser(), SortInput{SortOrder: 5}, AuditEvent{})
	if !errors.Is(err, ErrDataScopeDenied) || his.sortCalls != 2 {
		t.Fatalf("out-of-scope mutation reached HIS: calls=%d err=%v", his.sortCalls, err)
	}
}

func TestPreviewUsesServerTemplateAndReturnsBase64Content(t *testing.T) {
	his := &hisStub{page: integration.InfusionLabelPage{Rows: []integration.InfusionLabel{validExternalLabel("RX-1", 7, 20)}}}
	printer := &printStub{rendered: integration.RenderedDocument{ContentType: "application/pdf", FileName: "labels.pdf", Content: []byte("pdf-bytes")}}
	service := NewService(&repositoryStub{}, his, printer, ExternalPolicy{})
	result, err := service.CreatePrintJob(context.Background(), 12, scopedUser(), PrintInput{
		PrescriptionNumbers: []string{"RX-1"}, Mode: PrintModePreview,
	}, AuditEvent{})
	if err != nil {
		t.Fatal(err)
	}
	if result.PreviewContent != base64.StdEncoding.EncodeToString([]byte("pdf-bytes")) || printer.renderCalls != 1 || printer.submitCalls != 0 {
		t.Fatalf("unexpected preview result: %#v", result)
	}
	if printer.lastRequest.TemplateCode != PrintTemplateCode || printer.lastRequest.Parameters["prescriptionNumbers"] != "RX-1" {
		t.Fatalf("preview did not use the server print contract: %#v", printer.lastRequest)
	}
	encodedRequest := strings.Join([]string{printer.lastRequest.DocumentID, printer.lastRequest.Parameters["prescriptionNumbers"]}, " ")
	if strings.Contains(encodedRequest, "测试患者") || strings.Contains(encodedRequest, "CARD") {
		t.Fatalf("print request leaked patient identity: %s", encodedRequest)
	}
}

func TestPrintSubmitsOnceThenMarksHISPrintedOnce(t *testing.T) {
	his := &hisStub{page: integration.InfusionLabelPage{Rows: []integration.InfusionLabel{validExternalLabel("RX-1", 7, 20)}}}
	printer := &printStub{job: integration.PrintJob{JobID: "JOB-1", Status: "QUEUED"}}
	service := NewService(&repositoryStub{}, his, printer, ExternalPolicy{HISMaxRetries: 8})
	printedAt := time.Date(2026, 7, 21, 9, 30, 0, 0, time.Local)
	service.now = func() time.Time { return printedAt }
	result, err := service.CreatePrintJob(context.Background(), 12, scopedUser(), PrintInput{
		PrescriptionNumbers: []string{"RX-1", "RX-1"}, Mode: PrintModePrint,
	}, AuditEvent{})
	if err != nil {
		t.Fatal(err)
	}
	if printer.submitCalls != 1 || his.markCalls != 1 || result.JobID != "JOB-1" || result.LabelCount != 1 {
		t.Fatalf("unexpected print workflow: result=%#v submit=%d mark=%d", result, printer.submitCalls, his.markCalls)
	}
	if !his.lastMarked.PrintedAt.Equal(printedAt) || !reflect.DeepEqual(his.lastMarked.PrescriptionNumbers, []string{"RX-1"}) {
		t.Fatalf("unexpected HIS printed request: %#v", his.lastMarked)
	}
}

func TestDisabledHISReturnsStructuredUnavailableWithoutSyntheticLabels(t *testing.T) {
	disabled := integration.NewDisabledAdapters()
	service := NewService(&repositoryStub{}, disabled.HIS, disabled.Print, ExternalPolicy{})
	_, err := service.List(context.Background(), 12, model.User{ProjectAdmins: map[int64]bool{12: true}}, Query{}, AuditEvent{})
	if err == nil || integration.HTTPStatus(err) != http.StatusServiceUnavailable || integration.PublicErrorCode(err) != string(integration.ErrorUnavailable) {
		t.Fatalf("disabled HIS must return structured 503: %v", err)
	}
}

func scopedUser() model.User {
	return model.User{
		ID: 20, EmployeeNo: "N001",
		ProjectDataScopes: map[int64][]model.DataScopeGrant{12: {{Scope: "DEPARTMENT", DepartmentIDs: []int64{7}}}},
	}
}

func validExternalLabel(prescriptionNumber string, departmentID, ownerUserID int64) integration.InfusionLabel {
	return integration.InfusionLabel{
		PrescriptionNumber: prescriptionNumber, EncounterSequence: 88,
		PatientName: "测试患者", PatientID: "P-1", MedicalRecordNumber: "MR-1", BedNumber: "A01",
		DepartmentID: departmentID, OwnerUserID: ownerUserID, PrintStatus: PrintStatusUnprinted,
		Medications: []integration.InfusionMedication{{OrderName: "氯化钠注射液", Dosage: "100ml"}},
	}
}
