// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：patient_operations_test.go
// 功能说明：验证患者操作的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import "testing"

// TestValidatePatientSignatureInputRequiresSelectedProjectUser 验证校验患者签名输入用户的预期行为、异常边界和回归约束。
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

// TestValidatePatientGreenChannelInputRequiresVersion 验证校验患者绿色通道输入版本的预期行为、异常边界和回归约束。
func TestValidatePatientGreenChannelInputRequiresVersion(t *testing.T) {
	if err := ValidatePatientGreenChannelInput(PatientGreenChannelInput{Version: 1, Enabled: true}); err != nil {
		t.Fatalf("valid green-channel input was rejected: %v", err)
	}
	if err := ValidatePatientGreenChannelInput(PatientGreenChannelInput{}); err == nil {
		t.Fatal("green-channel input must require version")
	}
}

// TestValidatePatientOutcomeCreateInputKeepsLegacyConditionalFields 验证校验患者去向新增输入旧版兼容字段的预期行为、异常边界和回归约束。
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

// TestValidatePatientOutcomeCreateInputKeepsClinicalOutcomeFields 验证校验患者去向新增输入临床去向字段的预期行为、异常边界和回归约束。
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

// TestValidatePatientOutcomeCreateInputRequiresMatchingBedDestination 验证校验患者去向新增输入床位的预期行为、异常边界和回归约束。
func TestValidatePatientOutcomeCreateInputRequiresMatchingBedDestination(t *testing.T) {
	for status, bedType := range map[string]string{
		"1":  RoomObservationBedTypeResuscitation,
		"6":  RoomObservationBedTypeRescue,
		"11": RoomObservationBedTypeObservation,
		"19": RoomObservationBedTypeFever,
	} {
		input := PatientOutcomeCreateInput{
			Version: 1, OutcomeAt: "2026-07-23 10:30:00", StatusCode: status,
			BedID: 8, BedVersion: 2,
		}
		if err := ValidatePatientOutcomeCreateInput(input); err != nil {
			t.Fatalf("bed outcome %s was rejected: %v", status, err)
		}
		if actual, ok := PatientOutcomeBedType(status); !ok || actual != bedType {
			t.Fatalf("outcome %s mapped to %q, ok=%v", status, actual, ok)
		}
		input.BedID, input.BedVersion = 0, 0
		if err := ValidatePatientOutcomeCreateInput(input); err == nil {
			t.Fatalf("bed outcome %s accepted without a bed", status)
		}
	}

	input := PatientOutcomeCreateInput{
		Version: 1, OutcomeAt: "2026-07-23 10:30:00", StatusCode: "5",
		BedID: 8, BedVersion: 2,
	}
	if err := ValidatePatientOutcomeCreateInput(input); err == nil {
		t.Fatal("non-bed outcome accepted a room-observation bed")
	}
}

// TestValidatePatientHealthEducationInputRequiresLegacyFields 验证校验患者健康宣教输入旧版兼容字段的预期行为、异常边界和回归约束。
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

// TestNormalizePatientPrintTypeRejectsUnknownTemplate 验证患者打印模板的预期行为、异常边界和回归约束。
func TestNormalizePatientPrintTypeRejectsUnknownTemplate(t *testing.T) {
	if value, err := NormalizePatientPrintType("wristband"); err != nil || value != PatientPrintTypeWristband {
		t.Fatalf("wristband type was not normalized: %q %v", value, err)
	}
	if _, err := NormalizePatientPrintType("unknown"); err == nil {
		t.Fatal("unknown print type must be rejected")
	}
}
