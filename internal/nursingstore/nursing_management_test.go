// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：nursing_management_test.go
// 功能说明：验证护理管理的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package nursingstore

import (
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestNursingManagementWhereAppliesProjectEncounterAndDataScope 验证护理管理筛选条件数据范围的预期行为、异常边界和回归约束。
func TestNursingManagementWhereAppliesProjectEncounterAndDataScope(t *testing.T) {
	user := model.User{ID: 7, ProjectDataScopes: map[int64][]model.DataScopeGrant{
		12: {{Scope: "SELF"}, {Scope: "CUSTOM", DepartmentIDs: []int64{20, 21}}},
	}}
	where, args, err := nursingManagementWhere(12, user, model.NursingKindCondition, model.NursingManagementQuery{EmgSeq: 99}, 0)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(where, " AND ")
	for _, required := range []string{"r.project_id=?", "r.status='ACTIVE'", "r.emg_seq=?", "r.owner_user_id=?", "r.department_id IN (?,?)"} {
		if !strings.Contains(joined, required) {
			t.Fatalf("missing scoped condition %q in %s", required, joined)
		}
	}
	if args[0] != int64(12) || args[len(args)-1] != int64(99) {
		t.Fatalf("project and encounter arguments must remain scoped: %#v", args)
	}
}

// TestNursingManagementReusesOnlyExplicitlyMarkedWorkstationData 验证护理管理工作站数据的预期行为、异常边界和回归约束。
func TestNursingManagementReusesOnlyExplicitlyMarkedWorkstationData(t *testing.T) {
	predicate, args, err := nursingManagementResourcePredicate(model.NursingKindDrugRegistration)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(predicate, "nursingManagementType") || !strings.Contains(predicate, "legacyContract") {
		t.Fatalf("shared execution rows require an explicit nursing marker: %s", predicate)
	}
	if args[1] != model.NurseResourceExecutions || args[2] != string(model.NursingKindDrugRegistration) {
		t.Fatalf("unexpected shared resource predicate arguments: %#v", args)
	}

	handoverPredicate, handoverArgs, err := nursingManagementResourcePredicate(model.NursingKindHandover)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(handoverPredicate, "r.record_type=?") || handoverArgs[1] != model.NurseResourceHandovers {
		t.Fatalf("verified handover resource should be reused: %s %#v", handoverPredicate, handoverArgs)
	}
}

// TestNursingManagementResponseUsesStoredClinicalValues 验证护理管理响应临床的预期行为、异常边界和回归约束。
func TestNursingManagementResponseUsesStoredClinicalValues(t *testing.T) {
	record := nursingManagementRecord{
		RecordID: 8, ProjectID: 12, EmgSeq: 99, OccurredAt: "2026-07-21 08:00:00",
		Fields: map[string]any{
			"nursingManagementType": "condition-record",
			"tmpNbr":                "36.7",
			"sbpUpNbr":              "120",
		},
	}
	result := nursingManagementResponse(model.NursingKindCondition, record)
	if result["tmpNbr"] != "36.7" || result["sbpupNbr"] != "120" || result["bqhiSeq"] != int64(8) {
		t.Fatalf("stored values or real record metadata were lost: %#v", result)
	}
	if _, exists := result["nursingManagementType"]; exists {
		t.Fatal("internal compatibility marker must not leak to the frontend")
	}
	if _, exists := result["hrtRte"]; exists {
		t.Fatal("missing clinical values must not be fabricated")
	}
}

// TestNursingManagementDeleteAcceptsLegacyContractKeys 验证护理管理旧版兼容契约的预期行为、异常边界和回归约束。
func TestNursingManagementDeleteAcceptsLegacyContractKeys(t *testing.T) {
	tests := []struct {
		kind model.NursingManagementRecordKind
		key  string
	}{
		{model.NursingKindCondition, "bqhiSeq"},
		{model.NursingKindHandover, "seqno"},
		{model.NursingKindDrugRegistration, "drugId"},
		{model.NursingKindSystemAssessment, "xtpgSeq"},
	}
	for _, test := range tests {
		predicate, args := nursingManagementIDPredicate(test.kind, 81)
		if !strings.Contains(predicate, "r.record_id=?") || !strings.Contains(predicate, "$."+test.key) {
			t.Fatalf("%s delete predicate lost canonical or legacy ID: %s", test.kind, predicate)
		}
		if args[0] != int64(81) || args[1] != "81" {
			t.Fatalf("%s delete arguments are not normalized: %#v", test.kind, args)
		}
	}
}

// TestAdmissionAssessmentReturnsPersistedFieldsAndRecordMetadata 验证入院评估字段记录元数据的预期行为、异常边界和回归约束。
func TestAdmissionAssessmentReturnsPersistedFieldsAndRecordMetadata(t *testing.T) {
	result := nursingManagementResponse(model.NursingKindAdmissionAssessment, nursingManagementRecord{
		RecordID: 8, ProjectID: 12, EmgSeq: 99, OccurredAt: "2026-07-21 08:00:00", Version: 2,
		Fields: map[string]any{"nursingManagementType": "admission-assessment", "allergy": "已核验"},
	})
	if result["allergy"] != "已核验" || result["recordId"] != int64(8) || result["assessmentTime"] != "2026-07-21 08:00:00" || result["version"] != int64(2) {
		t.Fatalf("admission assessment fields or record metadata were lost: %#v", result)
	}
	if _, exists := result["nursingManagementType"]; exists {
		t.Fatal("internal compatibility marker must not leak to the frontend")
	}
}

// TestNursingManagementCreateRequiresExistingClinicalFields 验证护理记录创建必须带上页面已展示的业务字段。
func TestNursingManagementCreateRequiresExistingClinicalFields(t *testing.T) {
	if err := validateNursingManagementCreateFields(model.NursingKindCondition, map[string]any{}); err == nil {
		t.Fatal("empty condition record must be rejected")
	}
	if err := validateNursingManagementCreateFields(model.NursingKindCondition, map[string]any{"tmpNbr": "36.7"}); err != nil {
		t.Fatalf("condition record with temperature should be accepted: %v", err)
	}
	if err := validateNursingManagementCreateFields(model.NursingKindDrugRegistration, map[string]any{"ypgg": "1ml"}); err == nil {
		t.Fatal("drug registration without medicine name must be rejected")
	}
	if err := validateNursingManagementCreateFields(model.NursingKindDrugRegistration, map[string]any{"ypmc": "吗啡"}); err != nil {
		t.Fatalf("drug registration with medicine name should be accepted: %v", err)
	}
	if err := validateNursingManagementCreateFields(model.NursingKindHandover, map[string]any{"tempname": "住院交接单"}); err != nil {
		t.Fatalf("handover with form name should be accepted: %v", err)
	}
	if err := validateNursingManagementCreateFields(model.NursingKindSystemAssessment, map[string]any{"xtpgHs": "李护士"}); err == nil {
		t.Fatal("system assessment without summary must be rejected")
	}
	if got := firstNursingOccurredAt("", map[string]any{"fillDate": "2026-12-21 09:00:00"}, model.NursingKindDrugRegistration); got != "2026-12-21 09:00:00" {
		t.Fatalf("drug registration should use fillDate, got %q", got)
	}
}

// TestNursingManagementUpdateRequiresExistingClinicalFields 验证护理记录更新沿用创建时的业务字段校验。
func TestNursingManagementUpdateRequiresExistingClinicalFields(t *testing.T) {
	if err := validateNursingManagementCreateFields(model.NursingKindCondition, map[string]any{"bqgc": "神志清"}); err != nil {
		t.Fatalf("condition update with observation should be accepted: %v", err)
	}
	if err := validateNursingManagementCreateFields(model.NursingKindHandover, map[string]any{}); err == nil {
		t.Fatal("empty handover update must be rejected")
	}
	merged, err := mergeNursingManagementFields([]byte(`{"tmpNbr":"36.6","hsUsrname":"李护士"}`), map[string]any{"bqgc": "神志清"}, model.NursingKindCondition)
	if err != nil {
		t.Fatal(err)
	}
	if merged["tmpNbr"] != "36.6" || merged["hsUsrname"] != "李护士" || merged["bqgc"] != "神志清" {
		t.Fatalf("update must keep existing clinical fields: %#v", merged)
	}
	if merged["nursingManagementType"] != string(model.NursingKindCondition) {
		t.Fatalf("update must keep the nursing management marker: %#v", merged)
	}
}

// TestNormalizeNursingAssessmentTime 验证护理评估的预期行为、异常边界和回归约束。
func TestNormalizeNursingAssessmentTime(t *testing.T) {
	value, err := normalizeNursingAssessmentTime("2026-07-21 08:30")
	if err != nil || value != "2026-07-21 08:30:00" {
		t.Fatalf("assessment time was not normalized: value=%q err=%v", value, err)
	}
	if _, err := normalizeNursingAssessmentTime("21/07/2026"); err == nil {
		t.Fatal("invalid assessment time must be rejected")
	}
}
