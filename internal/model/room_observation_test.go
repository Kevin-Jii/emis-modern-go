// Package model（业务模块）提供的能力包括：自动化测试与边界验证能力。
//
// 文件名称：room_observation_test.go
// 功能说明：验证抢救留观的业务行为、异常边界和兼容约束。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package model

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestRoomObservationBedJSONFlattensPersistedPatient 验证抢救留观床位JSON患者的预期行为、异常边界和回归约束。
func TestRoomObservationBedJSONFlattensPersistedPatient(t *testing.T) {
	encoded, err := json.Marshal(RoomObservationBed{
		Patient:        &Patient{EmgSeq: 91, CstNam: "真实患者", VstCad: "V-1", Version: 8},
		PatientVersion: 8,
		BedID:          7, ProjectID: 12, BedNum: "L-01", Type: RoomObservationBedTypeObservation, Version: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(encoded)
	for _, required := range []string{`"bedid":7`, `"emgSeq":91`, `"cstNam":"真实患者"`, `"bedNum":"L-01"`, `"patientVersion":8`, `"version":3`} {
		if !strings.Contains(text, required) {
			t.Fatalf("flattened bed response is missing %s: %s", required, text)
		}
	}
}

// TestRoomObservationMutationValidationRequiresVersions 验证抢救留观变更版本的预期行为、异常边界和回归约束。
func TestRoomObservationMutationValidationRequiresVersions(t *testing.T) {
	valid := RoomObservationMoveInput{OldBedID: 1, NewBedID: 2, EmgSeq: 9, OldVersion: 3, NewVersion: 4}
	if err := ValidateRoomObservationMove(valid); err != nil {
		t.Fatal(err)
	}
	valid.NewVersion = 0
	if err := ValidateRoomObservationMove(valid); err == nil {
		t.Fatal("move without both optimistic versions must be rejected")
	}
	if err := ValidateRoomObservationClear(RoomObservationClearInput{BedID: 1, EmgSeq: 9}); err == nil {
		t.Fatal("clear without an optimistic version must be rejected")
	}
}

// TestRoomObservationBedTypeMapsToPersistedPatientColumn 验证抢救留观床位患者的预期行为、异常边界和回归约束。
func TestRoomObservationBedTypeMapsToPersistedPatientColumn(t *testing.T) {
	for bedType, expected := range map[string]string{
		RoomObservationBedTypeObservation:   "lg_bed_nam",
		RoomObservationBedTypeRescue:        "lq_bed_nam",
		RoomObservationBedTypeResuscitation: "fss_bed_nam",
		RoomObservationBedTypeFever:         "frlg_bed_nam",
	} {
		column, ok := RoomObservationPatientBedColumn(bedType)
		if !ok || column != expected {
			t.Fatalf("bed type %s mapped to %q, ok=%v", bedType, column, ok)
		}
	}
}

// TestRoomObservationBedInventoryInputNormalizesAndValidates 验证抢救留观床位库存输入校验的预期行为、异常边界和回归约束。
func TestRoomObservationBedInventoryInputNormalizesAndValidates(t *testing.T) {
	input := RoomObservationBedInput{BedNum: " L-01 ", BedPlace: " 留观室 ", Type: " 290 ", OrderNum: 1}
	input.Normalize()
	if input.BedNum != "L-01" || input.BedPlace != "留观室" || input.Type != RoomObservationBedTypeObservation {
		t.Fatalf("inventory input was not normalized: %+v", input)
	}
	if err := ValidateRoomObservationBedInput(input, false); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRoomObservationBedInput(input, true); err == nil {
		t.Fatal("update without a version must be rejected")
	}
	input.Version = 1
	if err := ValidateRoomObservationBedInput(input, true); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []RoomObservationBedInput{
		{Type: "290"},
		{BedNum: "L-01", Type: "999"},
		{BedNum: "L-01", Type: "290", OrderNum: -1},
	} {
		if err := ValidateRoomObservationBedInput(invalid, false); err == nil {
			t.Fatalf("invalid inventory input was accepted: %+v", invalid)
		}
	}
}
