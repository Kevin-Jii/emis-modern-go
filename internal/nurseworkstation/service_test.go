// Package nurseworkstation（护士工作站）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：service_test.go
// 功能说明：验证服务的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package nurseworkstation

import (
	"context"
	"testing"

	"emis-unified-go/internal/model"
)

type fakeRepository struct {
	createdState     string
	transitionState  string
	transitionSource []string
}

// ListNurseRecords 查询护士记录，并保持调用方约定的输入、输出和错误边界。
func (f *fakeRepository) ListNurseRecords(context.Context, int64, model.User, model.NurseRecordQuery) (model.NurseRecordPage, error) {
	return model.NurseRecordPage{}, nil
}

// GetNurseRecord 读取护士记录，并保持调用方约定的输入、输出和错误边界。
func (f *fakeRepository) GetNurseRecord(context.Context, int64, string, int64, model.User) (model.NurseRecord, error) {
	return model.NurseRecord{}, nil
}

// CreateNurseRecordAudited 创建护士记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (f *fakeRepository) CreateNurseRecordAudited(_ context.Context, _ int64, resource string, _ model.User, input model.NurseRecordInput, state string, _ AuditEvent) (model.NurseRecord, error) {
	f.createdState = state
	return model.NurseRecord{Resource: resource, Fields: input.Fields, State: state}, nil
}

// UpdateNurseRecordAudited 更新护士记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (f *fakeRepository) UpdateNurseRecordAudited(context.Context, int64, string, int64, model.User, model.NurseRecordInput, AuditEvent) (model.NurseRecord, error) {
	return model.NurseRecord{}, nil
}

// DeleteNurseRecordAudited 删除护士记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (f *fakeRepository) DeleteNurseRecordAudited(context.Context, int64, string, int64, int64, model.User, AuditEvent) error {
	return nil
}

// TransitionNurseRecordAudited 流转护士记录；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (f *fakeRepository) TransitionNurseRecordAudited(_ context.Context, _ int64, _ string, _ int64, _ int64, _ model.User, state string, from []string, _ map[string]any, _ AuditEvent) (model.NurseRecord, error) {
	f.transitionState = state
	f.transitionSource = from
	return model.NurseRecord{State: state}, nil
}

// ListNurseDepartmentStatistics 查询护士部门统计，并保持调用方约定的输入、输出和错误边界。
func (f *fakeRepository) ListNurseDepartmentStatistics(context.Context, int64, model.User, string, string) ([]model.NurseDepartmentStatistic, error) {
	return nil, nil
}

// TestCreateShiftValidatesLegacyRequiredFields 验证新增班次校验旧版兼容字段的预期行为、异常边界和回归约束。
func TestCreateShiftValidatesLegacyRequiredFields(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	input := model.NurseRecordInput{
		EmgSeq: 12,
		Fields: map[string]any{
			"handoverPerson": "护士甲", "receiver": "护士乙", "liablePerson": "护士丙", "handOverTime": "2026-07-17 08:00:00",
		},
	}
	created, err := service.Create(context.Background(), 9, model.NurseResourceShifts, model.User{}, input, AuditEvent{})
	if err != nil || created.State != "ACTIVE" || repository.createdState != "ACTIVE" {
		t.Fatalf("valid legacy shift was not created: record=%+v err=%v", created, err)
	}
	delete(input.Fields, "receiver")
	if _, err := service.Create(context.Background(), 9, model.NurseResourceShifts, model.User{}, input, AuditEvent{}); err == nil {
		t.Fatal("shift without receiver must be rejected")
	}
}

// TestChargeRejectsUnknownLegacyFieldAndInvalidQuantity 验证旧版兼容字段的预期行为、异常边界和回归约束。
func TestChargeRejectsUnknownLegacyFieldAndInvalidQuantity(t *testing.T) {
	service := NewService(&fakeRepository{})
	base := model.NurseRecordInput{EmgSeq: 1, Fields: map[string]any{"fymc": "护理费", "sl": float64(1)}}
	if _, err := service.Create(context.Background(), 9, model.NurseResourceCharges, model.User{}, base, AuditEvent{}); err != nil {
		t.Fatalf("known charge fields should pass: %v", err)
	}
	base.Fields["serverOwned"] = true
	if _, err := service.Create(context.Background(), 9, model.NurseResourceCharges, model.User{}, base, AuditEvent{}); err == nil {
		t.Fatal("unknown charge field must be rejected")
	}
	delete(base.Fields, "serverOwned")
	base.Fields["sl"] = float64(0)
	if _, err := service.Create(context.Background(), 9, model.NurseResourceCharges, model.User{}, base, AuditEvent{}); err == nil {
		t.Fatal("non-positive charge quantity must be rejected")
	}
}

// TestOrderTransitionUsesVersionedStateMachine 验证医嘱状态的预期行为、异常边界和回归约束。
func TestOrderTransitionUsesVersionedStateMachine(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	updated, err := service.Transition(context.Background(), 9, model.NurseResourceOrders, 4, "execute", model.User{}, model.NurseTransitionInput{Version: 3, Fields: map[string]any{"bzxx": "已核对"}}, AuditEvent{})
	if err != nil || updated.State != "EXECUTED" || repository.transitionState != "EXECUTED" {
		t.Fatalf("execute transition failed: record=%+v err=%v", updated, err)
	}
	if len(repository.transitionSource) == 0 {
		t.Fatal("transition must constrain the source state")
	}
	if _, err := service.Transition(context.Background(), 9, model.NurseResourceInspections, 4, "execute", model.User{}, model.NurseTransitionInput{Version: 3, Fields: map[string]any{}}, AuditEvent{}); err == nil {
		t.Fatal("inspection must not accept order actions")
	}
}

// TestDoctorCanStopPendingOrder 验证医生医嘱的预期行为、异常边界和回归约束。
func TestDoctorCanStopPendingOrder(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	updated, err := service.Transition(context.Background(), 9, model.NurseResourceOrders, 4, "stop", model.User{}, model.NurseTransitionInput{
		Version: 3,
		Fields:  map[string]any{"stopTime": "2026-07-17 10:30:00", "stopReason": "病情调整"},
	}, AuditEvent{})
	if err != nil || updated.State != "STOPPED" || repository.transitionState != "STOPPED" {
		t.Fatalf("stop transition failed: record=%+v err=%v", updated, err)
	}
	if len(repository.transitionSource) != 3 {
		t.Fatalf("stop transition must only accept editable order states: %+v", repository.transitionSource)
	}
}

// TestDoctorCanConfirmDraftOrder 验证医生医嘱的预期行为、异常边界和回归约束。
func TestDoctorCanConfirmDraftOrder(t *testing.T) {
	repository := &fakeRepository{}
	service := NewService(repository)
	updated, err := service.Transition(context.Background(), 9, model.NurseResourceOrders, 4, "confirm", model.User{}, model.NurseTransitionInput{
		Version: 2,
		Fields:  map[string]any{"confirmedAt": "2026-07-27 10:30:00", "confirmedBy": "医生甲"},
	}, AuditEvent{})
	if err != nil || updated.State != "ACTIVE" || repository.transitionState != "ACTIVE" {
		t.Fatalf("confirm transition failed: record=%+v err=%v", updated, err)
	}
	if len(repository.transitionSource) != 1 || repository.transitionSource[0] != "PENDING" {
		t.Fatalf("confirm must only accept draft orders: %+v", repository.transitionSource)
	}
}
