package model

import "testing"

func TestValidatePatientSignatureInputRequiresSelectedProjectUser(t *testing.T) {
	input := PatientSignatureInput{Version: 1, SignerEmployeeNo: " D001 "}
	if err := ValidatePatientSignatureInput(input); err != nil {
		t.Fatalf("valid signer was rejected: %v", err)
	}
	input.SignerEmployeeNo = ""
	if err := ValidatePatientSignatureInput(input); err == nil {
		t.Fatal("signature must require signerEmployeeNo")
	}
}

func TestValidatePatientGreenChannelInputRequiresVersion(t *testing.T) {
	if err := ValidatePatientGreenChannelInput(PatientGreenChannelInput{Version: 1, Enabled: true}); err != nil {
		t.Fatalf("valid green-channel input was rejected: %v", err)
	}
	if err := ValidatePatientGreenChannelInput(PatientGreenChannelInput{}); err == nil {
		t.Fatal("green-channel input must require version")
	}
}

func TestValidatePatientOutcomeCreateInputKeepsLegacyConditionalFields(t *testing.T) {
	valid := PatientOutcomeCreateInput{Version: 1, OutcomeAt: "2026-07-23 10:30:00", StatusCode: "13", TransferredHospital: "市人民医院"}
	if err := ValidatePatientOutcomeCreateInput(valid); err != nil {
		t.Fatalf("valid transfer outcome was rejected: %v", err)
	}
	valid.TransferredHospital = ""
	if err := ValidatePatientOutcomeCreateInput(valid); err == nil {
		t.Fatal("transfer outcome must require a destination hospital")
	}
	valid.StatusCode = "2"
	if err := ValidatePatientOutcomeCreateInput(valid); err == nil {
		t.Fatal("inpatient outcome must require a department")
	}
}

func TestValidatePatientOutcomeCreateInputKeepsClinicalOutcomeFields(t *testing.T) {
	input := PatientOutcomeCreateInput{
		Version: 1, OutcomeAt: "2026-07-23 10:30:00", StatusCode: "2", DepartmentCode: "ER",
		DisposalFlag: 1, DisposalDetails: "吸氧", ROSC: "1", TrachealIntubation: "2",
	}
	if err := ValidatePatientOutcomeCreateInput(input); err != nil {
		t.Fatalf("valid clinical outcome fields were rejected: %v", err)
	}
	input.ROSC = "unknown"
	if err := ValidatePatientOutcomeCreateInput(input); err == nil {
		t.Fatal("unknown ROSC value must be rejected")
	}
}

func TestValidatePatientHealthEducationInputRequiresLegacyFields(t *testing.T) {
	input := PatientHealthEducationInput{
		EducationAt: "2026-07-23 11:00:00", EducationContent: "用药指导",
		EducationObject: "患者", EducationTiming: "治疗前", EducationMethod: "口头讲解", EducationResult: "理解",
	}
	if err := ValidatePatientHealthEducationInput(input); err != nil {
		t.Fatalf("valid education input was rejected: %v", err)
	}
	input.EducationMethod = ""
	if err := ValidatePatientHealthEducationInput(input); err == nil {
		t.Fatal("education method must be required")
	}
}

func TestNormalizePatientPrintTypeRejectsUnknownTemplate(t *testing.T) {
	if value, err := NormalizePatientPrintType("wristband"); err != nil || value != PatientPrintTypeWristband {
		t.Fatalf("wristband type was not normalized: %q %v", value, err)
	}
	if _, err := NormalizePatientPrintType("unknown"); err == nil {
		t.Fatal("unknown print type must be rejected")
	}
}
