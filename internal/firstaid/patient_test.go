package firstaid

import "testing"

func TestValidateFirstAidPatientCreateNormalizesInput(t *testing.T) {
	input := FirstAidPatientCreateInput{
		PatientName: " 张三 ", CenterType: "STROKE", ArrivedAt: "2026-07-29T10:30",
		BirthDate: "1980-02-03", VisitNo: " V-1 ",
	}
	if err := ValidateFirstAidPatientCreate(&input); err != nil {
		t.Fatal(err)
	}
	if input.PatientName != "张三" || input.CenterType != FirstAidCenterStroke || input.ArrivedAt != "2026-07-29 10:30:00" || input.VisitNo != "V-1" {
		t.Fatalf("unexpected normalized input: %#v", input)
	}
}

func TestValidateFirstAidPatientCreateRejectsInvalidCenter(t *testing.T) {
	input := FirstAidPatientCreateInput{PatientName: "张三", CenterType: "burn", ArrivedAt: "2026-07-29 10:30:00"}
	if err := ValidateFirstAidPatientCreate(&input); err == nil {
		t.Fatal("invalid center type must be rejected")
	}
}

func TestValidateFirstAidEncounterTransition(t *testing.T) {
	input := FirstAidEncounterTransitionInput{TargetStatus: FirstAidEncounterInTreatment, Version: 1}
	if err := ValidateFirstAidEncounterTransition(FirstAidEncounterRegistered, &input); err != nil {
		t.Fatal(err)
	}
	input.TargetStatus = FirstAidEncounterArchived
	if err := ValidateFirstAidEncounterTransition(FirstAidEncounterRegistered, &input); err == nil {
		t.Fatal("registered encounter must not be archived directly")
	}
	input.TargetStatus = FirstAidEncounterInTreatment
	if err := ValidateFirstAidEncounterTransition(FirstAidEncounterArchived, &input); err == nil {
		t.Fatal("archived encounter must be terminal")
	}
}
