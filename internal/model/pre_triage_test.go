// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：pre_triage_test.go
// 功能说明：验证预检分诊的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"encoding/json"
	"strings"
	"testing"
)

// validPreTriageInput 构造满足必填项和基础临床范围的预检登记请求。
func validPreTriageInput() PreTriageRegistrationInput {
	nrs := 2
	temperature := 36.8
	return PreTriageRegistrationInput{
		VstCad: "V001", EmgDat: "2026-07-21 10:30:00", CstNam: "测试患者",
		CstSexCod: "0", CstAge: "32", CstAgeCod: "0", ArvChlCod: "1",
		ChiefComplaint: "胸闷", CstDspCod: "5", EmgFkCod: "EMERGENCY",
		AlgHon: "1", ChkLvlCod: "2", EmgAreCod: "2", TmpNbr: &temperature, NrsSco: &nrs,
	}
}

// TestNormalizeAndValidatePreTriageRegistrationInput 验证文本清理、快速分诊去重和基础校验可协同工作。
func TestNormalizeAndValidatePreTriageRegistrationInput(t *testing.T) {
	input := validPreTriageInput()
	input.QuickTriage = []string{" chest ", "chest"}
	if err := input.Normalize(); err != nil {
		t.Fatalf("normalize input: %v", err)
	}
	if err := ValidatePreTriageRegistrationInput(input); err != nil {
		t.Fatalf("validate input: %v", err)
	}
	if len(input.QuickTriage) != 1 || input.QuickTriage[0] != "chest" {
		t.Fatalf("unexpected quick triage normalization: %#v", input.QuickTriage)
	}
}

// TestPreTriageRegistrationInputAcceptsLegacyFormMainFields 验证严格 JSON 解码仍接受 Vue2 FormMain 的旧字段。
func TestPreTriageRegistrationInputAcceptsLegacyFormMainFields(t *testing.T) {
	payload := `{
		"grnChlRsn":"GREEN_REASON","modDes":"二次超时说明","hisYsZd":"医生诊断",
		"ynxtGhid":"GH-100","id":"HOSPITAL-1","remark":"旧版传染筛查备注"
	}`
	var input PreTriageRegistrationInput
	decoder := json.NewDecoder(strings.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		t.Fatalf("decode legacy FormMain fields: %v", err)
	}
	if input.GrnChlRsn != "GREEN_REASON" || input.ModDes != "二次超时说明" ||
		input.HisYsZd != "医生诊断" || input.YnxtGhid != "GH-100" ||
		input.ID != "HOSPITAL-1" || input.Remark != "旧版传染筛查备注" {
		t.Fatalf("legacy fields were not decoded: %#v", input)
	}
}

// TestNormalizePreTriageRegistrationInputCanonicalizesLegacyRemark 验证旧 remark 可归一化为新字段且新字段优先。
func TestNormalizePreTriageRegistrationInputCanonicalizesLegacyRemark(t *testing.T) {
	input := validPreTriageInput()
	input.Remark = " 旧版备注 "
	if err := input.Normalize(); err != nil {
		t.Fatalf("normalize legacy remark: %v", err)
	}
	if input.InfectiousRemark != "旧版备注" || input.Remark != "旧版备注" {
		t.Fatalf("legacy remark was not canonicalized: %#v", input)
	}

	input = validPreTriageInput()
	input.InfectiousRemark = " 新版备注 "
	input.Remark = "旧版备注"
	if err := input.Normalize(); err != nil {
		t.Fatalf("normalize canonical remark: %v", err)
	}
	if input.InfectiousRemark != "新版备注" || input.Remark != "新版备注" {
		t.Fatalf("canonical remark should take precedence: %#v", input)
	}
}

// TestPreTriageLegacyFieldsPreservesFormMainCompatibility 验证旧页面字段及备注别名完整进入历史字段映射。
func TestPreTriageLegacyFieldsPreservesFormMainCompatibility(t *testing.T) {
	input := validPreTriageInput()
	input.GrnChlRsn = "GREEN_REASON"
	input.ModDes = "二次超时说明"
	input.HisYsZd = "医生诊断"
	input.YnxtGhid = "GH-100"
	input.ID = "HOSPITAL-1"
	input.Remark = "传染筛查备注"
	fields := input.LegacyFields(User{})
	want := map[string]any{
		"grnChlRsn": "GREEN_REASON", "modDes": "二次超时说明", "hisYsZd": "医生诊断",
		"ynxtGhid": "GH-100", "id": "HOSPITAL-1", "infectiousRemark": "传染筛查备注",
		"remark": "传染筛查备注",
	}
	for key, value := range want {
		if fields[key] != value {
			t.Errorf("LegacyFields[%q] = %#v, want %#v", key, fields[key], value)
		}
	}
}

// TestValidatePreTriageRegistrationInputRejectsInvalidClinicalValues 验证越界生命体征和缺失疼痛评分会被拒绝。
func TestValidatePreTriageRegistrationInputRejectsInvalidClinicalValues(t *testing.T) {
	input := validPreTriageInput()
	temperature := 49.0
	input.TmpNbr = &temperature
	if err := ValidatePreTriageRegistrationInput(input); err == nil {
		t.Fatal("expected invalid temperature to be rejected")
	}

	input = validPreTriageInput()
	input.NrsSco = nil
	if err := ValidatePreTriageRegistrationInput(input); err == nil {
		t.Fatal("expected missing NRS score to be rejected")
	}
}

// TestValidatePreTriageRegistrationInputRejectsExtendedClinicalValues 验证发热筛查体温和跌倒评分边界。
func TestValidatePreTriageRegistrationInputRejectsExtendedClinicalValues(t *testing.T) {
	tests := []struct {
		name  string
		apply func(*PreTriageRegistrationInput)
	}{
		{
			name: "patient temperature",
			apply: func(input *PreTriageRegistrationInput) {
				value := 45.1
				input.PatientTemp = &value
			},
		},
		{
			name: "fall risk score",
			apply: func(input *PreTriageRegistrationInput) {
				value := 101
				input.ZcddexpfSco = &value
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := validPreTriageInput()
			test.apply(&input)
			if err := ValidatePreTriageRegistrationInput(input); err == nil {
				t.Fatal("expected extended clinical value to be rejected")
			}
		})
	}
}

// TestValidatePreTriageRegistrationInputRequiresPositiveMassCasualtyID 验证群伤事件 ID 为空时兼容、填写时必须为正整数。
func TestValidatePreTriageRegistrationInputRequiresPositiveMassCasualtyID(t *testing.T) {
	for _, qsid := range []string{"0", "-1", "1.5", "invalid"} {
		t.Run(qsid, func(t *testing.T) {
			input := validPreTriageInput()
			input.Qsid = qsid
			if err := ValidatePreTriageRegistrationInput(input); err == nil {
				t.Fatalf("expected qsid %q to be rejected", qsid)
			}
		})
	}
	input := validPreTriageInput()
	input.Qsid = "1"
	if err := ValidatePreTriageRegistrationInput(input); err != nil {
		t.Fatalf("positive qsid should be accepted: %v", err)
	}
}

// TestValidatePreTriageRegistrationInputRejectsOversizedCompatibilityText 验证新增兼容自由文本具有合理长度上限。
func TestValidatePreTriageRegistrationInputRejectsOversizedCompatibilityText(t *testing.T) {
	input := validPreTriageInput()
	input.ModDes = strings.Repeat("说", 1001)
	if err := ValidatePreTriageRegistrationInput(input); err == nil {
		t.Fatal("expected oversized modDes to be rejected")
	}

	input = validPreTriageInput()
	input.InfectiousRemark = strings.Repeat("注", 1001)
	if err := ValidatePreTriageRegistrationInput(input); err == nil {
		t.Fatal("expected oversized infectiousRemark to be rejected")
	}

	input = validPreTriageInput()
	input.Remark = strings.Repeat("旧", 1001)
	if err := ValidatePreTriageRegistrationInput(input); err == nil {
		t.Fatal("expected oversized legacy remark to be rejected")
	}
}
