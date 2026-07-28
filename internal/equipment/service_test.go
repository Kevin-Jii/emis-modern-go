// Package equipment（设备）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：service_test.go
// 功能说明：验证服务的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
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

// ListEquipmentDevices 查询设备，并保持调用方约定的输入、输出和错误边界。
func (r *repositoryStub) ListEquipmentDevices(_ context.Context, _ int64, _ model.User, query DeviceQuery) (DevicePage, error) {
	r.deviceQuery = query
	return DevicePage{PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// CreateEquipmentDeviceAudited 创建设备；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *repositoryStub) CreateEquipmentDeviceAudited(_ context.Context, _ int64, _ model.User, input DeviceInput, _ AuditEvent) (Device, error) {
	r.deviceInput = input
	return Device{}, nil
}

// UpdateEquipmentDeviceAudited 更新设备；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *repositoryStub) UpdateEquipmentDeviceAudited(_ context.Context, _ int64, _ int64, _ model.User, input DeviceInput, _ AuditEvent) (Device, error) {
	r.deviceInput = input
	return Device{}, nil
}

// DeleteEquipmentDeviceAudited 删除设备；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (*repositoryStub) DeleteEquipmentDeviceAudited(context.Context, int64, int64, int64, model.User, AuditEvent) error {
	return nil
}

// ListEquipmentLoans 查询设备借用，并保持调用方约定的输入、输出和错误边界。
func (*repositoryStub) ListEquipmentLoans(_ context.Context, _ int64, _ model.User, query LoanQuery) (LoanPage, error) {
	return LoanPage{PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// CreateEquipmentLoanAudited 创建设备借用；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *repositoryStub) CreateEquipmentLoanAudited(_ context.Context, _ int64, _ int64, _ model.User, input LoanInput, _ AuditEvent) (Loan, error) {
	r.loanInput = input
	return Loan{}, nil
}

// ReturnEquipmentLoanAudited 归还设备借用；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *repositoryStub) ReturnEquipmentLoanAudited(_ context.Context, _ int64, _ int64, _ int64, _ model.User, input LoanReturnInput, _ AuditEvent) (Loan, error) {
	r.returnInput = input
	return Loan{}, nil
}

// ListEquipmentRepairs 查询设备维修，并保持调用方约定的输入、输出和错误边界。
func (*repositoryStub) ListEquipmentRepairs(_ context.Context, _ int64, _ model.User, query RepairQuery) (RepairPage, error) {
	return RepairPage{PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// CreateEquipmentRepairAudited 创建设备维修；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *repositoryStub) CreateEquipmentRepairAudited(_ context.Context, _ int64, _ int64, _ model.User, input RepairInput, _ AuditEvent) (Repair, error) {
	r.repairInput = input
	return Repair{}, nil
}

// CompleteEquipmentRepairAudited 完成设备维修；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *repositoryStub) CompleteEquipmentRepairAudited(_ context.Context, _ int64, _ int64, _ int64, _ model.User, input RepairCompleteInput, _ AuditEvent) (Repair, error) {
	r.completeInput = input
	return Repair{}, nil
}

// RecordEquipmentAudit 记录设备审计，并保持调用方约定的输入、输出和错误边界。
func (r *repositoryStub) RecordEquipmentAudit(_ context.Context, _ model.User, _ AuditEvent, metadata map[string]any) error {
	r.auditMetadata = metadata
	return r.auditErr
}

type mpiStub struct {
	patient integration.PatientSummary
	err     error
}

// SearchPatients 检索患者，并保持调用方约定的输入、输出和错误边界。
func (m mpiStub) SearchPatients(context.Context, integration.PatientSearchQuery) ([]integration.PatientSummary, error) {
	return nil, m.err
}

// GetPatientByCard 读取患者就诊卡，并保持调用方约定的输入、输出和错误边界。
func (m mpiStub) GetPatientByCard(context.Context, string) (integration.PatientSummary, error) {
	return m.patient, m.err
}

// TestDeviceServiceNormalizesPageAndCreateVersion 验证设备服务页面新增版本的预期行为、异常边界和回归约束。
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

// TestEquipmentLifecycleRequiresIndependentVersions 验证设备版本的预期行为、异常边界和回归约束。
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

// TestBorrowerLookupUsesTypedMPIAndAuditsWithoutCard 验证借用人患者主索引审计就诊卡的预期行为、异常边界和回归约束。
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

// TestBorrowerLookupKeepsDisabledMPIUnavailable 验证借用人禁用状态患者主索引不可用状态的预期行为、异常边界和回归约束。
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

// TestBorrowerLookupMapsGenericAndEmptyUpstreamFailures 验证借用人的预期行为、异常边界和回归约束。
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
