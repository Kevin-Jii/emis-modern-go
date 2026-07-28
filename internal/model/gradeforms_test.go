// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：gradeforms_test.go
// 功能说明：验证评分表的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestValidateGradeformInputPreservesLegacyFieldsWithoutCalculatingClinicalValues 验证校验评分表输入旧版兼容字段临床的预期行为、异常边界和回归约束。
func TestValidateGradeformInputPreservesLegacyFieldsWithoutCalculatingClinicalValues(t *testing.T) {
	input := GradeformInput{
		EmgSeq: 1,
		Fields: map[string]any{
			"hlDate":      "2026-07-21 09:30:00",
			"bradenSco":   "",
			"bradenGjCod": "",
		},
	}
	if err := ValidateGradeformInput(GradeformBraden, input, true); err != nil {
		t.Fatalf("legacy Braden fields should be accepted without generated scores: %v", err)
	}
	if input.Fields["bradenSco"] != "" {
		t.Fatal("validation must not generate a clinical score")
	}
}

// TestValidateGradeformInputRequiresVersionAndRejectsControlledFields 验证校验评分表输入版本字段的预期行为、异常边界和回归约束。
func TestValidateGradeformInputRequiresVersionAndRejectsControlledFields(t *testing.T) {
	input := GradeformInput{EmgSeq: 1, Fields: map[string]any{"hlDate": "2026-07-21 09:30:00"}}
	if err := ValidateGradeformInput(GradeformRating, input, false); err == nil {
		t.Fatal("update without version must fail")
	}
	input.Version = 1
	input.Fields["ownerUserId"] = 99
	if err := ValidateGradeformInput(GradeformRating, input, false); err == nil {
		t.Fatal("caller-controlled row ownership must be rejected")
	}
}

// TestValidateGradeformInputRejectsNullTimestamp 验证校验评分表输入的预期行为、异常边界和回归约束。
func TestValidateGradeformInputRejectsNullTimestamp(t *testing.T) {
	input := GradeformInput{EmgSeq: 1, Fields: map[string]any{"crtDat": nil}}
	if err := ValidateGradeformInput(GradeformSysAssess, input, true); err == nil {
		t.Fatal("null clinical record time must not pass validation")
	}
}

// TestValidateGradeformInputAcceptsLegacySysAssessTimeAliases 验证校验评分表输入旧版兼容的预期行为、异常边界和回归约束。
func TestValidateGradeformInputAcceptsLegacySysAssessTimeAliases(t *testing.T) {
	for _, field := range []string{"crtDat", "hlDate", "pgDate", "morsePfsj"} {
		t.Run(field, func(t *testing.T) {
			input := GradeformInput{EmgSeq: 1, Fields: map[string]any{
				field: "2026-07-21 09:30:00", "submittedScore": json.Number("12"),
			}}
			if err := ValidateGradeformInput(GradeformSysAssess, input, true); err != nil {
				t.Fatalf("legacy system-assessment time %s should be accepted: %v", field, err)
			}
		})
	}
}

// TestValidateGradeformInputPreservesStructuredFieldsWithoutComputingScores 验证校验评分表输入字段的预期行为、异常边界和回归约束。
func TestValidateGradeformInputPreservesStructuredFieldsWithoutComputingScores(t *testing.T) {
	input := GradeformInput{EmgSeq: 1, Fields: map[string]any{
		"hlDate": "2026-07-21 09:30:00",
		"sections": map[string]any{
			"Braden": map[string]any{"score": "", "items": []any{"1", "2"}},
		},
	}}
	if err := ValidateGradeformInput(GradeformSysAssess, input, true); err != nil {
		t.Fatalf("structured fields contract should be accepted: %v", err)
	}
	braden := input.Fields["sections"].(map[string]any)["Braden"].(map[string]any)
	if braden["score"] != "" {
		t.Fatal("validation must not calculate a missing clinical score")
	}
}

// TestValidateGradeformInputRejectsUnsafeNestedFieldsAndValues 验证校验评分表输入字段的预期行为、异常边界和回归约束。
func TestValidateGradeformInputRejectsUnsafeNestedFieldsAndValues(t *testing.T) {
	input := GradeformInput{EmgSeq: 1, Fields: map[string]any{
		"crtDat":   "2026-07-21 09:30:00",
		"sections": map[string]any{"bad-key": "value"},
	}}
	if err := ValidateGradeformInput(GradeformSysAssess, input, true); err == nil {
		t.Fatal("unsafe nested field name must be rejected")
	}
	input.Fields["sections"] = map[string]any{"memo": "bad\x00value"}
	if err := ValidateGradeformInput(GradeformSysAssess, input, true); err == nil || !strings.Contains(err.Error(), "空字符") {
		t.Fatalf("NUL-containing text must be rejected, got %v", err)
	}
}

// TestSysAssessDiscriminatorWhitelistCoversEveryLegacyForm 验证旧版兼容表单的预期行为、异常边界和回归约束。
func TestSysAssessDiscriminatorWhitelistCoversEveryLegacyForm(t *testing.T) {
	pairs := map[string]string{
		"daily-system-assessment": "editForm",
		"adl":                     "ADL", "analgesia": "Analgesia", "braden": "Braden",
		"braden-qs": "BradenQS", "braden-qs-copy": "BradenQS-copy", "braden-qs-yw": "BradenQS-yw",
		"caprini": "Caprini", "fall-bed-xh": "FallBed-Xh", "fall-bed-yh": "FallBed-Yh",
		"fall-bed-yw": "FallBed-Yw", "fall-bed-zcdd": "FallBed-Zcdd",
		"fall-bed-children-jy": "FallBed-children-jy", "gcs": "GCS", "gcs-yw": "GCS-YW",
		"nrs": "NRS", "nsars": "NSARS", "padua": "Padua",
		"incontinence-dermatitis": "incontinenceDermatitis", "nutrition": "nutrition", "ts": "ts",
	}
	for assessmentKind, legacyFormKey := range pairs {
		input := GradeformInput{EmgSeq: 1, Fields: map[string]any{
			"hlDate":         "2026-07-21 09:30:00",
			"assessmentKind": assessmentKind, "legacyFormKey": legacyFormKey,
		}}
		if err := ValidateGradeformInput(GradeformSysAssess, input, true); err != nil {
			t.Errorf("legacy form pair %s/%s should validate: %v", assessmentKind, legacyFormKey, err)
		}
	}
}

// TestSysAssessDiscriminatorAllowsHistoricalDailyRecordAndRejectsMismatch 验证每日记录的预期行为、异常边界和回归约束。
func TestSysAssessDiscriminatorAllowsHistoricalDailyRecordAndRejectsMismatch(t *testing.T) {
	historical := GradeformInput{EmgSeq: 1, Fields: map[string]any{"crtDat": "2026-07-21 09:30:00"}}
	if err := ValidateGradeformInput(GradeformSysAssess, historical, true); err != nil {
		t.Fatalf("historical daily assessment without discriminator should remain valid: %v", err)
	}
	mismatch := GradeformInput{EmgSeq: 1, Fields: map[string]any{
		"hlDate": "2026-07-21 09:30:00", "assessmentKind": "adl", "legacyFormKey": "NRS",
	}}
	if err := ValidateGradeformInput(GradeformSysAssess, mismatch, true); err == nil {
		t.Fatal("mismatched assessment kind and legacy form key must be rejected")
	}
	delete(mismatch.Fields, "legacyFormKey")
	if err := ValidateGradeformInput(GradeformSysAssess, mismatch, true); err == nil {
		t.Fatal("partial assessment discriminator must be rejected")
	}
	mismatch.Fields["legacyFormKey"] = "ADL"
	mismatch.Fields["assessmentKind"] = " adl "
	if err := ValidateGradeformInput(GradeformSysAssess, mismatch, true); err == nil {
		t.Fatal("non-canonical assessment discriminator must be rejected")
	}
}

// TestGradeformAPIRecordUsesLegacyPrimaryKeyNames 验证评分表记录旧版兼容的预期行为、异常边界和回归约束。
func TestGradeformAPIRecordUsesLegacyPrimaryKeyNames(t *testing.T) {
	rating := GradeformRecord{RecordID: 8, FormType: GradeformRating, Fields: map[string]any{"pgId": 999}}
	if got := rating.APIRecord()["pgId"]; got != int64(8) {
		t.Fatalf("controlled rating key must override fields, got %#v", got)
	}
	assessment := GradeformRecord{RecordID: 9, FormType: GradeformSysAssess, Fields: map[string]any{}}
	if got := assessment.APIRecord()["xtpgSeq"]; got != int64(9) {
		t.Fatalf("unexpected system-assessment key: %#v", got)
	}
	aliases := map[string]string{
		"Analgesia": "ztId", "BradenQS": "seqno", "BradenQS-copy": "seqno",
		"BradenQS-yw": "seqno", "FallBed-children-jy": "seqno", "NSARS": "seqno",
		"FallBed-Xh": "pgSeq", "GCS": "gcsSeq", "GCS-YW": "gcsSeq",
	}
	for legacyFormKey, alias := range aliases {
		record := GradeformRecord{RecordID: 10, FormType: GradeformSysAssess, Fields: map[string]any{
			"legacyFormKey": legacyFormKey,
		}}
		if got := record.APIRecord()[alias]; got != int64(10) {
			t.Errorf("legacy form %s should expose %s=10, got %#v", legacyFormKey, alias, got)
		}
	}
}
