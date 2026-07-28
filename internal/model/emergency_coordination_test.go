// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：emergency_coordination_test.go
// 功能说明：验证急诊协同的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"strings"
	"testing"
)

// TestEmergencyCoordinationResourcesKeepIndependentPermissionModules 验证急诊协同资源权限模块的预期行为、异常边界和回归约束。
func TestEmergencyCoordinationResourcesKeepIndependentPermissionModules(t *testing.T) {
	expected := map[string]string{
		"patient-flows": EmergencyFlowModule, "triage-queue": EmergencyTriageQueueModule,
		"green-pathways": EmergencyPathwayModule, "critical-values": EmergencyCriticalValueModule,
		"resuscitations": EmergencyResuscitationModule, "dispositions": EmergencyDispositionModule,
	}
	seen := make(map[string]bool)
	for resource, module := range expected {
		kind, ok := EmergencyKindForResource(resource)
		if !ok {
			t.Fatalf("resource %s is not registered", resource)
		}
		actual, ok := EmergencyModuleForKind(kind)
		if !ok || actual != module || seen[actual] {
			t.Fatalf("resource %s permission mismatch: kind=%s module=%s", resource, kind, actual)
		}
		seen[actual] = true
	}
}

// TestEmergencyCoordinationStateMachinesRejectCrossWorkflowJumps 验证急诊协同状态的预期行为、异常边界和回归约束。
func TestEmergencyCoordinationStateMachinesRejectCrossWorkflowJumps(t *testing.T) {
	if !EmergencyStatusTransitionAllowed(EmergencyKindTriageQueue, "WAITING", "CALLED") {
		t.Fatal("triage queue must support calling a waiting patient")
	}
	if EmergencyStatusTransitionAllowed(EmergencyKindTriageQueue, "WAITING", "ADMITTED") {
		t.Fatal("triage queue must not accept a patient-flow terminal state")
	}
	if !EmergencyStatusTransitionAllowed(EmergencyKindCriticalValue, "ACKNOWLEDGED", "RESOLVED") {
		t.Fatal("acknowledged critical values must be resolvable")
	}
	if EmergencyStatusTransitionAllowed(EmergencyKindCriticalValue, "NEW", "COMPLETED") {
		t.Fatal("critical values must use their own terminal state")
	}
	for kind, status := range map[EmergencyCoordinationKind]string{
		EmergencyKindPatientFlow: "ADMITTED", EmergencyKindTriageQueue: "COMPLETED",
		EmergencyKindGreenPathway: "CANCELLED", EmergencyKindCriticalValue: "RESOLVED",
		EmergencyKindResuscitation: "CLOSED", EmergencyKindDisposition: "COMPLETED",
	} {
		if !EmergencyStatusValid(kind, status) {
			t.Fatalf("expected %s to be valid for %s", status, kind)
		}
	}
}

// TestEmergencyCoordinationInputsNormalizeAndRequireVersions 验证急诊协同输入版本的预期行为、异常边界和回归约束。
func TestEmergencyCoordinationInputsNormalizeAndRequireVersions(t *testing.T) {
	input := EmergencyCoordinationRecordInput{
		EmgSeq: 17, Title: "  胸痛绿色通道  ", OccurredAt: "2026-07-28T09:30:00",
	}
	if err := NormalizeEmergencyRecordInput(&input); err != nil {
		t.Fatal(err)
	}
	if input.Title != "胸痛绿色通道" || input.Priority != 3 || input.OccurredAt != "2026-07-28 09:30:00" {
		t.Fatalf("input was not normalized: %+v", input)
	}
	transition := EmergencyCoordinationTransitionInput{TargetStatus: " called ", Version: 1}
	if err := NormalizeEmergencyTransitionInput(EmergencyKindTriageQueue, "WAITING", &transition); err != nil {
		t.Fatal(err)
	}
	if transition.TargetStatus != "CALLED" || transition.EventType != "STATUS_CHANGED" {
		t.Fatalf("transition was not normalized: %+v", transition)
	}
	invalid := EmergencyCoordinationEventInput{EventType: "CALL", Version: 0}
	if err := NormalizeEmergencyEventInput(&invalid); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("event must require an optimistic-lock version: %v", err)
	}
	tooLongCode := EmergencyCoordinationRecordInput{EmgSeq: 17, Title: "test", RecordCode: strings.Repeat("A", 81)}
	if err := NormalizeEmergencyRecordInput(&tooLongCode); err == nil || !strings.Contains(err.Error(), "recordCode") {
		t.Fatalf("record code length must be bounded: %v", err)
	}
}
