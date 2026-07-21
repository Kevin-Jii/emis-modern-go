package model

import "testing"

func TestNursingManagementPermissionsRemainIndependentFromNurseWorkstation(t *testing.T) {
	modules := []string{
		NursingConditionPermissionModule,
		NursingHandoverPermissionModule,
		NursingDrugRegistrationPermissionModule,
		NursingSheetAssessmentPermissionModule,
		NursingSystemAssessmentPermissionModule,
		NursingExternalLinkPermissionModule,
	}
	seen := make(map[string]bool, len(modules))
	for _, module := range modules {
		if module == "" || module == NurseWorkstationModuleCode {
			t.Fatalf("nursing management permission must be non-empty and independent: %q", module)
		}
		if seen[module] {
			t.Fatalf("duplicate nursing management permission module: %s", module)
		}
		seen[module] = true
	}
}

func TestNursingExternalUnavailableNamesMissingDependency(t *testing.T) {
	status := NursingExternalUnavailable(12)
	if status.ProjectID != 12 || status.Status != "UNAVAILABLE" {
		t.Fatalf("unexpected external dependency status: %+v", status)
	}
	if status.ErrorCode != "EXTERNAL_DEPENDENCY_UNAVAILABLE" || status.Dependency == "" || status.Message == "" {
		t.Fatalf("external dependency failure must be explicit: %+v", status)
	}
}
