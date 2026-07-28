// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：registration_edit_test.go
// 功能说明：验证登记编辑的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestValidateRegistrationEditInputRequiresVersionAndLegacyRequiredFields 验证校验登记编辑输入版本旧版兼容字段的预期行为、异常边界和回归约束。
func TestValidateRegistrationEditInputRequiresVersionAndLegacyRequiredFields(t *testing.T) {
	input := RegistrationEditInput{EmgSeq: 41, Version: 3, Fields: map[string]any{
		"cstNam": "张三", "emgDat": "2026-07-21 09:30:00", "cstAge": "35",
		"cmpPsnCod": "1", "arvChlCod": "2", "cstDspCod": "5", "emgFkCod": "E01",
		"nrsSco": json.Number("0"), "chkLvlCod": "2", "emgAreCod": "2",
	}}
	if err := ValidateRegistrationEditInput(input); err != nil {
		t.Fatal(err)
	}
	input.Version = 0
	if err := ValidateRegistrationEditInput(input); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("expected version validation error, got %v", err)
	}
	input.Version = 3
	delete(input.Fields, "emgFkCod")
	if err := ValidateRegistrationEditInput(input); err == nil || !strings.Contains(err.Error(), "emgFkCod") {
		t.Fatalf("expected required legacy field error, got %v", err)
	}
}

// TestValidateRegistrationEditInputRejectsOwnershipEnvelope 验证校验登记编辑输入的预期行为、异常边界和回归约束。
func TestValidateRegistrationEditInputRejectsOwnershipEnvelope(t *testing.T) {
	input := RegistrationEditInput{EmgSeq: 41, Version: 1, Fields: map[string]any{
		"cstNam": "张三", "emgDat": "2026-07-21 09:30:00", "cstAge": "35",
		"cmpPsnCod": "1", "arvChlCod": "2", "cstDspCod": "5", "emgFkCod": "E01",
		"nrsSco": 0, "chkLvlCod": "2", "emgAreCod": "2", "ownerUserId": 99,
	}}
	if err := ValidateRegistrationEditInput(input); err == nil || !strings.Contains(err.Error(), "ownerUserId") {
		t.Fatalf("expected immutable ownership rejection, got %v", err)
	}
}

// TestRegistrationEditDetailAPIDataKeepsLegacyGroupsAndVersion 验证登记编辑详情数据旧版兼容版本的预期行为、异常边界和回归约束。
func TestRegistrationEditDetailAPIDataKeepsLegacyGroupsAndVersion(t *testing.T) {
	detail := RegistrationEditDetail{
		PatientID: 4, ProjectID: 12, EmgSeq: 41, Version: 6,
		Fields: map[string]any{"cstNam": "张三", "mewsSco": json.Number("2"), "sqlDat": "2026-07-21 10:00:00"},
	}
	data := detail.APIData()
	if data["version"] != int64(6) || data["emgSeq"] != int64(41) {
		t.Fatalf("aggregate envelope lost identifiers: %#v", data)
	}
	if _, leaked := data["fields"].(map[string]any)["version"]; leaked {
		t.Fatalf("read-only envelope leaked into editable fields: %#v", data["fields"])
	}
	if data["MEWS"].(map[string]any)["mewsSco"] == nil || data["SQL"].(map[string]any)["sqlDat"] == nil {
		t.Fatalf("legacy score/outcome groups were not derived from persisted fields: %#v", data)
	}
}

// TestValidateRegistrationEditOutcomeInput 验证校验登记编辑去向输入的预期行为、异常边界和回归约束。
func TestValidateRegistrationEditOutcomeInput(t *testing.T) {
	input := RegistrationEditOutcomeInput{SQLSeq: 9, EmgSeq: 41, SQLDat: "2026-07-21T10:30:00+08:00", Version: 2}
	if err := ValidateRegistrationEditOutcomeInput(input); err != nil {
		t.Fatal(err)
	}
	input.Version = 0
	if err := ValidateRegistrationEditOutcomeInput(input); err == nil {
		t.Fatal("outcome update without version must be rejected")
	}
}
