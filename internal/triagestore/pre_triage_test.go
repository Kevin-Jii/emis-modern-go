// Package store（存储）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：pre_triage_test.go
// 功能说明：验证预检分诊的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package triagestore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"emis-unified-go/internal/model"
)

// TestPreTriageFormParameterMigrationKeepsConfigurationReal 校验表单规则表具备项目隔离且不写入模拟规则。
func TestPreTriageFormParameterMigrationKeepsConfigurationReal(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "migrations", "053_pre_triage_form_parameters.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sqlText := string(content)
	for _, required := range []string{
		"CREATE TABLE IF NOT EXISTS pre_triage_form_parameters",
		"project_id BIGINT NOT NULL",
		"is_required TINYINT(1)",
		"is_show TINYINT(1)",
		"is_alert TINYINT(1)",
		"UNIQUE KEY uk_pre_triage_form_parameter",
	} {
		if !strings.Contains(sqlText, required) {
			t.Fatalf("pre-triage form parameter migration is missing %q", required)
		}
	}
	if strings.Contains(strings.ToUpper(sqlText), "INSERT INTO PRE_TRIAGE_FORM_PARAMETERS") {
		t.Fatal("pre-triage form parameter migration must not seed simulated business rules")
	}
}

// TestPreTriageSelectedBedMapsDestinationToFormalBedType 验证预检分诊床位的预期行为、异常边界和回归约束。
func TestPreTriageSelectedBedMapsDestinationToFormalBedType(t *testing.T) {
	tests := []struct {
		name    string
		input   model.PreTriageRegistrationInput
		bedType string
		bedID   string
	}{
		{"observation", model.PreTriageRegistrationInput{CstDspCod: "11", BedLgs: "101"}, model.RoomObservationBedTypeObservation, "101"},
		{"rescue", model.PreTriageRegistrationInput{CstDspCod: "6", EmgBed: "102"}, model.RoomObservationBedTypeRescue, "102"},
		{"resuscitation", model.PreTriageRegistrationInput{CstDspCod: "1", FssBed: "103"}, model.RoomObservationBedTypeResuscitation, "103"},
		{"fever", model.PreTriageRegistrationInput{CstDspCod: "19", FrlgBed: "104"}, model.RoomObservationBedTypeFever, "104"},
		{"unmanaged destination", model.PreTriageRegistrationInput{CstDspCod: "5", BedLgs: "105"}, "", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			bedType, bedID := preTriageSelectedBed(test.input)
			if bedType != test.bedType || bedID != test.bedID {
				t.Fatalf("pre-triage bed mapping mismatch: got (%q, %q), want (%q, %q)", bedType, bedID, test.bedType, test.bedID)
			}
		})
	}
}

// TestPreTriagePatientBedNamesPersistBedNumberInsteadOfInventoryID 验证预检分诊患者床位库存标识的预期行为、异常边界和回归约束。
func TestPreTriagePatientBedNamesPersistBedNumberInsteadOfInventoryID(t *testing.T) {
	bed := &roomObservationBedRecord{BedType: model.RoomObservationBedTypeObservation, BedNum: "LG-08"}
	bedLgs, emgBed, fssBed, frlgBed := preTriagePatientBedNames(bed)
	if bedLgs != "LG-08" || emgBed != "" || fssBed != "" || frlgBed != "" {
		t.Fatalf("unexpected patient bed projection: %#v", []string{bedLgs, emgBed, fssBed, frlgBed})
	}
}

// TestCreatePreTriageRegistrationAssignsSelectedBedInsideTransaction 验证新增预检分诊登记床位事务的预期行为、异常边界和回归约束。
func TestCreatePreTriageRegistrationAssignsSelectedBedInsideTransaction(t *testing.T) {
	content, err := os.ReadFile("pre_triage.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)
	lockIndex := strings.Index(source, "lockPreTriageRoomObservationBed(ctx, tx")
	assignIndex := strings.Index(source, "updateRoomObservationBedAssignment(ctx, tx")
	commitIndex := strings.Index(source, "tx.Commit()")
	if lockIndex < 0 || assignIndex < 0 || commitIndex < 0 || !(lockIndex < assignIndex && assignIndex < commitIndex) {
		t.Fatalf("selected bed must be locked and assigned before pre-triage commit: lock=%d assign=%d commit=%d", lockIndex, assignIndex, commitIndex)
	}
}
