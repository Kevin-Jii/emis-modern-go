// Package triage（分诊）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：member_test.go
// 功能说明：验证成员的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triage

import (
	"context"
	"testing"
	"time"

	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/model"
)

type massCasualtyMemberRepositoryStub struct {
	memberQuery       MassCasualtyMemberQuery
	statisticsQuery   MassCasualtyStatisticsQuery
	principalInput    MassCasualtyMemberPrincipalInput
	draft             MassCasualtyMemberDraft
	auditMetadata     map[string]any
	visibleEventError error
}

// VisibleMassCasualtyEvent 执行可见群伤事件，并保持调用方约定的输入、输出和错误边界。
func (r *massCasualtyMemberRepositoryStub) VisibleMassCasualtyEvent(context.Context, int64, int64, model.User) (MassCasualtyEvent, error) {
	return MassCasualtyEvent{ID: 9, EventTypeCode: "TRAFFIC"}, r.visibleEventError
}

// ListMassCasualtyMembers 查询群伤成员，并保持调用方约定的输入、输出和错误边界。
func (r *massCasualtyMemberRepositoryStub) ListMassCasualtyMembers(_ context.Context, _ int64, _ int64, _ model.User, query MassCasualtyMemberQuery) (MassCasualtyMemberPage, error) {
	r.memberQuery = query
	return MassCasualtyMemberPage{PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// ListMassCasualtyStatistics 查询群伤统计，并保持调用方约定的输入、输出和错误边界。
func (r *massCasualtyMemberRepositoryStub) ListMassCasualtyStatistics(_ context.Context, _ int64, _ model.User, query MassCasualtyStatisticsQuery) (MassCasualtyMemberPage, error) {
	r.statisticsQuery = query
	return MassCasualtyMemberPage{PageNum: query.PageNum, PageSize: query.PageSize}, nil
}

// CreateMassCasualtyMemberAudited 创建群伤成员；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *massCasualtyMemberRepositoryStub) CreateMassCasualtyMemberAudited(_ context.Context, _ int64, _ int64, _ model.User, draft MassCasualtyMemberDraft, _ AuditEvent) (MassCasualtyMember, error) {
	r.draft = draft
	return MassCasualtyMember{ID: 5, ExternalEncounterID: draft.ExternalEncounterID}, nil
}

// UpdateMassCasualtyMemberPrincipalAudited 更新群伤成员主要信息；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *massCasualtyMemberRepositoryStub) UpdateMassCasualtyMemberPrincipalAudited(_ context.Context, _ int64, _ int64, _ int64, _ model.User, input MassCasualtyMemberPrincipalInput, _ AuditEvent) (MassCasualtyMember, error) {
	r.principalInput = input
	return MassCasualtyMember{PrincipalName: input.PrincipalName}, nil
}

// DeleteMassCasualtyMemberAudited 删除群伤成员；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (*massCasualtyMemberRepositoryStub) DeleteMassCasualtyMemberAudited(context.Context, int64, int64, int64, int64, model.User, AuditEvent) error {
	return nil
}

// RecordMassCasualtyMemberAudit 记录群伤成员审计，并保持调用方约定的输入、输出和错误边界。
func (r *massCasualtyMemberRepositoryStub) RecordMassCasualtyMemberAudit(_ context.Context, _ model.User, _ AuditEvent, metadata map[string]any) error {
	r.auditMetadata = metadata
	return nil
}

type massCasualtyMPIStub struct {
	patient integration.PatientSummary
	err     error
}

// SearchPatients 检索患者，并保持调用方约定的输入、输出和错误边界。
func (m massCasualtyMPIStub) SearchPatients(context.Context, integration.PatientSearchQuery) ([]integration.PatientSummary, error) {
	return nil, m.err
}

// GetPatientByCard 读取患者就诊卡，并保持调用方约定的输入、输出和错误边界。
func (m massCasualtyMPIStub) GetPatientByCard(context.Context, string) (integration.PatientSummary, error) {
	return m.patient, m.err
}

type massCasualtyHISStub struct {
	request   integration.EmergencyRegistrationRequest
	encounter integration.Encounter
	err       error
}

// GetEncounter 返回测试预设的就诊信息或错误，用于验证群伤成员外部协同流程。
func (h *massCasualtyHISStub) GetEncounter(context.Context, string) (integration.Encounter, error) {
	return integration.Encounter{}, h.err
}

// ListOrders 查询医嘱，并保持调用方约定的输入、输出和错误边界。
func (h *massCasualtyHISStub) ListOrders(context.Context, string) ([]integration.ClinicalOrder, error) {
	return nil, h.err
}

// ListCharges 返回测试预设的收费错误，用于满足 HIS 测试桩接口。
func (h *massCasualtyHISStub) ListCharges(context.Context, string) ([]integration.Charge, error) {
	return nil, h.err
}

// CreateEmergencyRegistration 创建急诊登记，并保持调用方约定的输入、输出和错误边界。
func (h *massCasualtyHISStub) CreateEmergencyRegistration(_ context.Context, request integration.EmergencyRegistrationRequest) (integration.Encounter, error) {
	h.request = request
	return h.encounter, h.err
}

// ListInfusionLabels 查询输液标签，并保持调用方约定的输入、输出和错误边界。
func (h *massCasualtyHISStub) ListInfusionLabels(context.Context, integration.InfusionLabelQuery) (integration.InfusionLabelPage, error) {
	return integration.InfusionLabelPage{}, h.err
}

// UpdateInfusionLabelSort 更新输液标签排序，并保持调用方约定的输入、输出和错误边界。
func (h *massCasualtyHISStub) UpdateInfusionLabelSort(context.Context, integration.InfusionLabelSortRequest) error {
	return h.err
}

// MarkInfusionLabelsPrinted 标记输液标签，并保持调用方约定的输入、输出和错误边界。
func (h *massCasualtyHISStub) MarkInfusionLabelsPrinted(context.Context, integration.InfusionLabelsPrintedRequest) error {
	return h.err
}

// TestMassCasualtyMemberServiceNormalizesPagesAndVersions 验证群伤成员服务页面版本的预期行为、异常边界和回归约束。
func TestMassCasualtyMemberServiceNormalizesPagesAndVersions(t *testing.T) {
	repository := &massCasualtyMemberRepositoryStub{}
	disabled := integration.NewDisabledAdapters()
	service := NewMassCasualtyMemberService(repository, disabled.MPI, disabled.HIS, MassCasualtyExternalPolicy{})
	page, err := service.List(context.Background(), 12, 9, model.User{}, MassCasualtyMemberQuery{})
	if err != nil || page.PageNum != 1 || page.PageSize != 100 {
		t.Fatalf("unexpected member page: %#v err=%v", page, err)
	}
	_, err = service.UpdatePrincipal(context.Background(), 12, 9, 5, model.User{}, MassCasualtyMemberPrincipalInput{PrincipalName: "护士长"}, AuditEvent{})
	if err != ErrInvalidMassCasualtyMemberVersion {
		t.Fatalf("principal update without version must fail: %v", err)
	}
	_, err = service.UpdatePrincipal(context.Background(), 12, 9, 5, model.User{}, MassCasualtyMemberPrincipalInput{PrincipalName: " 护士长 ", Version: 2}, AuditEvent{})
	if err != nil || repository.principalInput.PrincipalName != "护士长" {
		t.Fatalf("principal input was not normalized: %#v err=%v", repository.principalInput, err)
	}
}

// TestMassCasualtyEmergencyRegistrationUsesTypedExternalWorkflow 验证群伤急诊登记外部系统的预期行为、异常边界和回归约束。
func TestMassCasualtyEmergencyRegistrationUsesTypedExternalWorkflow(t *testing.T) {
	repository := &massCasualtyMemberRepositoryStub{}
	his := &massCasualtyHISStub{encounter: integration.Encounter{
		EncounterID: "E-100", PatientID: "P-1", Department: "急诊外科",
		AdmittedAt: time.Date(2026, 7, 15, 9, 30, 0, 0, time.Local),
	}}
	service := NewMassCasualtyMemberService(repository, massCasualtyMPIStub{patient: integration.PatientSummary{
		PatientID: "P-1", Name: "测试患者", SexCode: "0", VisitCard: "CARD-1", PhoneNumber: "13800000000",
	}}, his, MassCasualtyExternalPolicy{MPITimeout: time.Second, HISTimeout: time.Second})
	member, err := service.RegisterEmergencyMember(context.Background(), 12, 9, model.User{
		ID: 7, EmployeeNo: "N001", RealName: "分诊护士",
	}, validEmergencyInput(), AuditEvent{Module: "MEMBERS", Action: "register"})
	if err != nil {
		t.Fatal(err)
	}
	if member.ExternalEncounterID != "E-100" || his.request.ProjectID != 12 || his.request.OperatorEmployeeNo != "N001" {
		t.Fatalf("unexpected HIS request/member: %#v %#v", his.request, member)
	}
	if repository.draft.PatientName != "测试患者" || repository.draft.PrincipalName != "分诊护士" || repository.draft.TriagedAt != "2026-07-15 09:30:00" {
		t.Fatalf("unexpected local member draft: %#v", repository.draft)
	}
}

// TestMassCasualtyEmergencyRegistrationKeepsDisabledMPIUnavailable 验证群伤急诊登记禁用状态患者主索引不可用状态的预期行为、异常边界和回归约束。
func TestMassCasualtyEmergencyRegistrationKeepsDisabledMPIUnavailable(t *testing.T) {
	repository := &massCasualtyMemberRepositoryStub{}
	disabled := integration.NewDisabledAdapters()
	service := NewMassCasualtyMemberService(repository, disabled.MPI, disabled.HIS, MassCasualtyExternalPolicy{MPITimeout: time.Second, HISTimeout: time.Second})
	_, err := service.RegisterEmergencyMember(context.Background(), 12, 9, model.User{}, validEmergencyInput(), AuditEvent{Module: "MEMBERS", Action: "register"})
	if integration.PublicErrorCode(err) != string(integration.ErrorUnavailable) {
		t.Fatalf("disabled MPI must return structured unavailable: %v", err)
	}
	if repository.auditMetadata["externalSystem"] != "MPI" || repository.auditMetadata["outcome"] != "FAILED" {
		t.Fatalf("failed external call was not audited safely: %#v", repository.auditMetadata)
	}
}

// TestMassCasualtyEmergencyRegistrationRejectsPatientMismatchBeforeHIS 验证群伤急诊登记患者院内系统的预期行为、异常边界和回归约束。
func TestMassCasualtyEmergencyRegistrationRejectsPatientMismatchBeforeHIS(t *testing.T) {
	repository := &massCasualtyMemberRepositoryStub{}
	his := &massCasualtyHISStub{}
	service := NewMassCasualtyMemberService(repository, massCasualtyMPIStub{patient: integration.PatientSummary{
		PatientID: "P-1", Name: "另一位患者", SexCode: "0",
	}}, his, MassCasualtyExternalPolicy{MPITimeout: time.Second, HISTimeout: time.Second})
	_, err := service.RegisterEmergencyMember(context.Background(), 12, 9, model.User{}, validEmergencyInput(), AuditEvent{Module: "MEMBERS", Action: "register"})
	if err != ErrMassCasualtyPatientMismatch {
		t.Fatalf("mismatched visit card identity must fail before HIS: %v", err)
	}
	if his.request.ProjectID != 0 || repository.auditMetadata["outcome"] != "IDENTITY_MISMATCH" {
		t.Fatalf("HIS was called or mismatch was not audited: request=%#v audit=%#v", his.request, repository.auditMetadata)
	}
}

// validEmergencyInput 执行急诊输入，并保持调用方约定的输入、输出和错误边界。
func validEmergencyInput() MassCasualtyEmergencyInput {
	return MassCasualtyEmergencyInput{
		VisitCard: "CARD-1", PatientName: "测试患者", SexCode: "0", AgeValue: "36", AgeUnitCode: "0",
		DepartmentCode: "EMERGENCY_SURGERY", Temperature: "36.8", HeartRate: "80", RespiratoryRate: "18",
	}
}
