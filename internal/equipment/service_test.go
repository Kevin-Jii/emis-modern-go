package equipment

import (
	"context"
	"errors"
	"testing"
	"time"

	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

type repositoryStub struct {
	deviceQuery   DeviceQuery
	deviceInput   DeviceInput
	loanInput     LoanInput
	returnInput   LoanReturnInput
	repairInput   RepairInput
	completeInput RepairCompleteInput
	auditMetadata map[string]any
	auditErr      error
}

func (r *repositoryStub) ListEquipmentDevices(_ context.Context, _ int64, _ model.User, query DeviceQuery) (DevicePage, error) {
	r.deviceQuery = query
	return DevicePage{PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

func (r *repositoryStub) CreateEquipmentDeviceAudited(_ context.Context, _ int64, _ model.User, input DeviceInput, _ AuditEvent) (Device, error) {
	r.deviceInput = input
	return Device{}, nil
}

func (r *repositoryStub) UpdateEquipmentDeviceAudited(_ context.Context, _ int64, _ int64, _ model.User, input DeviceInput, _ AuditEvent) (Device, error) {
	r.deviceInput = input
	return Device{}, nil
}

func (*repositoryStub) DeleteEquipmentDeviceAudited(context.Context, int64, int64, int64, model.User, AuditEvent) error {
	return nil
}

func (*repositoryStub) ListEquipmentLoans(_ context.Context, _ int64, _ model.User, query LoanQuery) (LoanPage, error) {
	return LoanPage{PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

func (r *repositoryStub) CreateEquipmentLoanAudited(_ context.Context, _ int64, _ int64, _ model.User, input LoanInput, _ AuditEvent) (Loan, error) {
	r.loanInput = input
	return Loan{}, nil
}

func (r *repositoryStub) ReturnEquipmentLoanAudited(_ context.Context, _ int64, _ int64, _ int64, _ model.User, input LoanReturnInput, _ AuditEvent) (Loan, error) {
	r.returnInput = input
	return Loan{}, nil
}

func (*repositoryStub) ListEquipmentRepairs(_ context.Context, _ int64, _ model.User, query RepairQuery) (RepairPage, error) {
	return RepairPage{PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

func (r *repositoryStub) CreateEquipmentRepairAudited(_ context.Context, _ int64, _ int64, _ model.User, input RepairInput, _ AuditEvent) (Repair, error) {
	r.repairInput = input
	return Repair{}, nil
}

func (r *repositoryStub) CompleteEquipmentRepairAudited(_ context.Context, _ int64, _ int64, _ int64, _ model.User, input RepairCompleteInput, _ AuditEvent) (Repair, error) {
	r.completeInput = input
	return Repair{}, nil
}

func (r *repositoryStub) RecordEquipmentAudit(_ context.Context, _ model.User, _ AuditEvent, metadata map[string]any) error {
	r.auditMetadata = metadata
	return r.auditErr
}

type mpiStub struct {
	patient integration.PatientSummary
	err     error
}

func (m mpiStub) SearchPatients(context.Context, integration.PatientSearchQuery) ([]integration.PatientSummary, error) {
	return nil, m.err
}

func (m mpiStub) GetPatientByCard(context.Context, string) (integration.PatientSummary, error) {
	return m.patient, m.err
}

func TestDeviceServiceNormalizesPageAndCreateVersion(t *testing.T) {
	repository := &repositoryStub{}
	service := NewService(repository, integration.NewDisabledAdapters().MPI, ExternalPolicy{})
	page, err := service.ListDevices(context.Background(), 12, model.User{}, DeviceQuery{DeviceTypeCode: "  monitor ", DeviceState: " available "})
	if err != nil {
		t.Fatal(err)
	}
	if repository.deviceQuery.DeviceTypeCode != "monitor" || repository.deviceQuery.DeviceState != DeviceStateAvailable || page.PageNum != 1 || page.PageSize != 20 {
		t.Fatalf("unexpected normalized device query: %#v %#v", repository.deviceQuery, page)
	}
	_, err = service.CreateDevice(context.Background(), 12, model.User{}, DeviceInput{DeviceTypeCode: "MONITOR", DeviceNumber: "A-1", OrderNumber: 1, Version: 9}, AuditEvent{})
	if err != nil || repository.deviceInput.Version != 0 {
		t.Fatalf("create must ignore client version: input=%#v err=%v", repository.deviceInput, err)
	}
}

func TestEquipmentLifecycleRequiresIndependentVersions(t *testing.T) {
	service := NewService(&repositoryStub{}, integration.NewDisabledAdapters().MPI, ExternalPolicy{})
	_, err := service.CreateLoan(context.Background(), 12, 7, model.User{}, LoanInput{
		BorrowerName: "患者", LentAt: "2026-07-14 10:00:00", LenderEmployeeNo: "N001",
	}, AuditEvent{})
	if !errors.Is(err, ErrInvalidLoan) {
		t.Fatalf("loan without device version must fail: %v", err)
	}
	_, err = service.ReturnLoan(context.Background(), 12, 7, 8, model.User{}, LoanReturnInput{
		ReturnedAt: "2026-07-14 11:00:00", ReceiverEmployeeNo: "N002", Version: 1,
	}, AuditEvent{})
	if !errors.Is(err, ErrInvalidLoan) {
		t.Fatalf("return without device version must fail: %v", err)
	}
	_, err = service.CompleteRepair(context.Background(), 12, 7, 9, model.User{}, RepairCompleteInput{
		CompletedAt: "2026-07-14 12:00:00", DeviceVersion: 2,
	}, AuditEvent{})
	if !errors.Is(err, ErrInvalidRepair) {
		t.Fatalf("repair completion without record version must fail: %v", err)
	}
}

func TestBorrowerLookupUsesTypedMPIAndAuditsWithoutCard(t *testing.T) {
	repository := &repositoryStub{}
	service := NewService(repository, mpiStub{patient: integration.PatientSummary{
		PatientID: "P-1", Name: "测试患者", PhoneNumber: "13800000000", VisitCard: "CARD-1",
	}}, ExternalPolicy{Timeout: time.Second})
	borrower, err := service.LookupBorrower(context.Background(), model.User{ID: 5}, "CARD-1", AuditEvent{Module: "LOOKUP", Action: "query"})
	if err != nil {
		t.Fatal(err)
	}
	if borrower.Name != "测试患者" || borrower.PhoneNumber != "13800000000" {
		t.Fatalf("unexpected borrower: %#v", borrower)
	}
	if repository.auditMetadata["outcome"] != "SUCCESS" {
		t.Fatalf("lookup outcome was not audited: %#v", repository.auditMetadata)
	}
	if _, leaked := repository.auditMetadata["visitCard"]; leaked {
		t.Fatal("audit metadata must not contain the visit card")
	}
}

func TestBorrowerLookupKeepsDisabledMPIUnavailable(t *testing.T) {
	repository := &repositoryStub{}
	service := NewService(repository, integration.NewDisabledAdapters().MPI, ExternalPolicy{Timeout: time.Second})
	_, err := service.LookupBorrower(context.Background(), model.User{}, "CARD-1", AuditEvent{Module: "LOOKUP", Action: "query"})
	if integration.PublicErrorCode(err) != string(integration.ErrorUnavailable) {
		t.Fatalf("disabled MPI must remain a structured unavailable error: %v", err)
	}
	if repository.auditMetadata["outcome"] != "FAILED" {
		t.Fatalf("failed lookup outcome was not audited: %#v", repository.auditMetadata)
	}
}

func TestBorrowerLookupMapsGenericAndEmptyUpstreamFailures(t *testing.T) {
	for _, adapter := range []mpiStub{
		{err: errors.New("upstream failed")},
		{patient: integration.PatientSummary{PatientID: "P-1"}},
	} {
		repository := &repositoryStub{}
		service := NewService(repository, adapter, ExternalPolicy{Timeout: time.Second})
		_, err := service.LookupBorrower(context.Background(), model.User{}, "CARD-1", AuditEvent{Module: "LOOKUP", Action: "query"})
		if integration.PublicErrorCode(err) != string(integration.ErrorUpstream) {
			t.Fatalf("invalid MPI result must map to upstream error: %v", err)
		}
		if repository.auditMetadata["outcome"] == nil {
			t.Fatal("invalid MPI result must record an audit outcome")
		}
	}
}
