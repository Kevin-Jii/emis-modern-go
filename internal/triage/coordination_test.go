// Package triage（分诊）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：coordination_test.go
// 功能说明：验证协同的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triage

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"emis-unified-go/internal/model"
)

type coordinationRepositoryStub struct {
	projectID      int64
	eventID        int64
	coordinationID int64
	version        int64
	input          MassCasualtyCoordinationInput
}

// ListMassCasualtyCoordinations 查询群伤协同，并保持调用方约定的输入、输出和错误边界。
func (r *coordinationRepositoryStub) ListMassCasualtyCoordinations(_ context.Context, projectID, eventID int64, _ model.User) ([]MassCasualtyCoordination, error) {
	r.projectID, r.eventID = projectID, eventID
	return []MassCasualtyCoordination{}, nil
}

// CreateMassCasualtyCoordinationAudited 创建群伤协同；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *coordinationRepositoryStub) CreateMassCasualtyCoordinationAudited(_ context.Context, projectID, eventID int64, _ model.User, input MassCasualtyCoordinationInput, _ AuditEvent) (MassCasualtyCoordination, error) {
	r.projectID, r.eventID, r.input = projectID, eventID, input
	return MassCasualtyCoordination{}, nil
}

// UpdateMassCasualtyCoordinationAudited 更新群伤协同；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *coordinationRepositoryStub) UpdateMassCasualtyCoordinationAudited(_ context.Context, projectID, eventID, coordinationID int64, _ model.User, input MassCasualtyCoordinationInput, _ AuditEvent) (MassCasualtyCoordination, error) {
	r.projectID, r.eventID, r.coordinationID, r.input = projectID, eventID, coordinationID, input
	return MassCasualtyCoordination{}, nil
}

// DeleteMassCasualtyCoordinationAudited 删除群伤协同；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *coordinationRepositoryStub) DeleteMassCasualtyCoordinationAudited(_ context.Context, projectID, eventID, coordinationID, version int64, _ model.User, _ AuditEvent) error {
	r.projectID, r.eventID, r.coordinationID, r.version = projectID, eventID, coordinationID, version
	return nil
}

// TestCoordinationServiceNormalizesParticipantCodes 验证协同服务编码的预期行为、异常边界和回归约束。
func TestCoordinationServiceNormalizesParticipantCodes(t *testing.T) {
	repository := &coordinationRepositoryStub{}
	service := NewCoordinationService(repository)
	_, err := service.Create(context.Background(), 12, 91, model.User{}, MassCasualtyCoordinationInput{
		ParticipantTypeCodes: []string{" NURSE ", "DOCTOR", "NURSE"}, ExistingIssues: " 需要增援 ", Version: 8,
	}, AuditEvent{})
	if err != nil {
		t.Fatal(err)
	}
	if repository.input.Version != 0 || !reflect.DeepEqual(repository.input.ParticipantTypeCodes, []string{"DOCTOR", "NURSE"}) || repository.input.ExistingIssues != "需要增援" {
		t.Fatalf("unexpected normalized input: %#v", repository.input)
	}
}

// TestCoordinationServiceRejectsEmptyAndUnversionedUpdates 验证协同服务更新的预期行为、异常边界和回归约束。
func TestCoordinationServiceRejectsEmptyAndUnversionedUpdates(t *testing.T) {
	service := NewCoordinationService(&coordinationRepositoryStub{})
	if _, err := service.Create(context.Background(), 12, 91, model.User{}, MassCasualtyCoordinationInput{}, AuditEvent{}); !errors.Is(err, ErrInvalidCoordination) {
		t.Fatalf("empty coordination should fail, got %v", err)
	}
	if _, err := service.Update(context.Background(), 12, 91, 7, model.User{}, MassCasualtyCoordinationInput{ExistingIssues: "问题"}, AuditEvent{}); !errors.Is(err, ErrInvalidCoordination) {
		t.Fatalf("unversioned update should fail, got %v", err)
	}
}
