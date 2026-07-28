// Package triage（分诊）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：service_test.go
// 功能说明：验证服务的业务行为、异常边界和兼容约束。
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

type repositoryStub struct {
	projectID int64
	inputs    []TimeoutRuleInput
	user      model.User
	event     AuditEvent
	result    []TimeoutRule
	err       error
}

// ListTriageTimeoutRules 查询分诊超时规则，并保持调用方约定的输入、输出和错误边界。
func (r *repositoryStub) ListTriageTimeoutRules(_ context.Context, projectID int64) ([]TimeoutRule, error) {
	r.projectID = projectID
	return r.result, r.err
}

// PutTriageTimeoutRulesAudited 保存分诊超时规则；业务写入与审计记录在同一事务中提交，任一步失败都会整体回滚。
func (r *repositoryStub) PutTriageTimeoutRulesAudited(_ context.Context, projectID int64, user model.User, inputs []TimeoutRuleInput, event AuditEvent) ([]TimeoutRule, error) {
	r.projectID = projectID
	r.user = user
	r.inputs = append([]TimeoutRuleInput(nil), inputs...)
	r.event = event
	return r.result, r.err
}

// intPointer 为测试输入创建独立的整数指针，便于覆盖可选字段分支。
func intPointer(value int) *int {
	return &value
}

// TestServicePutNormalizesAndForwardsAuditedBatch 验证服务批量的预期行为、异常边界和回归约束。
func TestServicePutNormalizesAndForwardsAuditedBatch(t *testing.T) {
	repository := &repositoryStub{result: []TimeoutRule{{ProjectID: 12, TriageLevelCode: "0", Version: 2}}}
	service := NewService(repository)
	user := model.User{ID: 7, Username: "head-nurse"}
	event := AuditEvent{Module: "PRE_TRIAGE_REMINDER", Action: "update"}
	result, err := service.Put(context.Background(), 12, user, []TimeoutRuleInput{
		{TriageLevelCode: "3", TimeoutMinutes: intPointer(30), Version: 4},
		{TriageLevelCode: "0", TimeoutMinutes: intPointer(5), Version: 1},
	}, event)
	if err != nil {
		t.Fatal(err)
	}
	if repository.projectID != 12 || repository.user.ID != 7 || repository.event.Module != event.Module {
		t.Fatalf("service lost project, user, or audit context: %#v", repository)
	}
	want := []string{"0", "3"}
	got := []string{repository.inputs[0].TriageLevelCode, repository.inputs[1].TriageLevelCode}
	if !reflect.DeepEqual(got, want) || len(result) != 1 {
		t.Fatalf("unexpected normalized batch or result: got=%v result=%#v", got, result)
	}
}

// TestServicePutRejectsInvalidOrEmptyTimeouts 验证服务超时的预期行为、异常边界和回归约束。
func TestServicePutRejectsInvalidOrEmptyTimeouts(t *testing.T) {
	service := NewService(&repositoryStub{})
	tests := [][]TimeoutRuleInput{
		{},
		{{TriageLevelCode: "9", TimeoutMinutes: intPointer(5), Version: 1}},
		{{TriageLevelCode: "0", TimeoutMinutes: nil, Version: 1}},
		{{TriageLevelCode: "0", TimeoutMinutes: intPointer(0), Version: 1}},
		{{TriageLevelCode: "0", TimeoutMinutes: intPointer(5), Version: -1}},
		{{TriageLevelCode: "0", TimeoutMinutes: intPointer(5)}, {TriageLevelCode: "0", TimeoutMinutes: intPointer(6)}},
	}
	for index, inputs := range tests {
		if _, err := service.Put(context.Background(), 12, model.User{}, inputs, AuditEvent{}); !errors.Is(err, ErrInvalidTimeoutRules) {
			t.Fatalf("case %d should reject invalid rules, got %v", index, err)
		}
	}
}

// TestLevelNameUsesCanonicalLegacyLabels 验证旧版兼容标签的预期行为、异常边界和回归约束。
func TestLevelNameUsesCanonicalLegacyLabels(t *testing.T) {
	if name, ok := LevelName("4"); !ok || name != "四级b" {
		t.Fatalf("unexpected level name: %q %v", name, ok)
	}
	if _, ok := LevelName("5"); ok {
		t.Fatal("unsupported level must not receive a generated name")
	}
}
