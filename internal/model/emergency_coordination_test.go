package model

import (
	"strings"
	"testing"
)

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
